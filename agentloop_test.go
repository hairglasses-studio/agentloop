package agentloop

import "testing"

func TestControllerHappyPath(t *testing.T) {
	c := NewController(100.0)

	var phases []string
	c.OnPhaseChange(func(phase string) { phases = append(phases, phase) })

	if err := c.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got := c.State(); got != StatePlanning {
		t.Fatalf("after Start, state = %s, want planning", got)
	}

	for _, want := range []LoopState{StateExecuting, StateEvaluating, StateImproving, StatePlanning} {
		if err := c.Advance(); err != nil {
			t.Fatalf("Advance to %s: %v", want, err)
		}
		if got := c.State(); got != want {
			t.Fatalf("state = %s, want %s", got, want)
		}
	}

	wantPhases := []string{"planning", "executing", "evaluating", "improving", "planning"}
	if len(phases) != len(wantPhases) {
		t.Fatalf("phases = %v, want %v", phases, wantPhases)
	}
	for i, p := range wantPhases {
		if phases[i] != p {
			t.Fatalf("phases[%d] = %s, want %s", i, phases[i], p)
		}
	}
}

func TestControllerEvaluateImproveCallbacks(t *testing.T) {
	c := NewController(100.0)

	var evalCalled, improveCalled bool
	c.OnEnterEvaluate(func() error { evalCalled = true; return nil })
	c.OnEnterImprove(func() error { improveCalled = true; return nil })

	_ = c.Start()   // Idle -> Planning
	_ = c.Advance() // Planning -> Executing
	_ = c.Advance() // Executing -> Evaluating
	if !evalCalled {
		t.Fatal("OnEnterEvaluate callback did not fire")
	}
	_ = c.Advance() // Evaluating -> Improving
	if !improveCalled {
		t.Fatal("OnEnterImprove callback did not fire")
	}
}

func TestControllerBudgetForcesCooldown(t *testing.T) {
	c := NewController(10.0)
	_ = c.Start() // Idle -> Planning

	c.RecordSpend(9.5) // 95% -> escalate, still >= cooldown threshold

	if got := c.State(); got != StateCooldown {
		t.Fatalf("state after overspend = %s, want cooldown", got)
	}
}

func TestControllerCancelReachesExit(t *testing.T) {
	c := NewController(0) // unlimited budget
	_ = c.Start()

	c.Cancel()
	if got := c.State(); got != StateExit {
		t.Fatalf("state after Cancel = %s, want exit", got)
	}

	// Cancel is idempotent once in Exit.
	c.Cancel()
	if got := c.State(); got != StateExit {
		t.Fatalf("state after second Cancel = %s, want exit", got)
	}
}

func TestBudgetEnforcerThresholds(t *testing.T) {
	be := NewBudgetEnforcer(100.0)

	cases := []struct {
		spend float64
		want  BudgetAction
	}{
		{0, ActionContinue},
		{79, ActionContinue},
		{80, ActionWarn},
		{90, ActionCooldown},
		{95, ActionEscalate},
		{100, ActionStop},
	}
	for _, tc := range cases {
		be2 := NewBudgetEnforcer(100.0)
		be2.Record(tc.spend)
		if got := be2.Check(); got != tc.want {
			t.Errorf("spend=%.0f: Check() = %s, want %s", tc.spend, got, tc.want)
		}
	}

	be.Record(30)
	be.Record(20)
	if got := be.Remaining(); got != 50 {
		t.Fatalf("Remaining() = %.2f, want 50", got)
	}

	be.Rebalance(10)
	if got := be.Remaining(); got != 60 {
		t.Fatalf("Remaining() after Rebalance = %.2f, want 60", got)
	}
}

func TestStateMachineInvalidTransition(t *testing.T) {
	sm := NewStateMachine()
	if err := sm.Transition(StateComplete); err == nil {
		t.Fatal("expected error transitioning Idle -> Complete directly")
	}
}
