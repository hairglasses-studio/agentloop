package agentloop

import "fmt"

// ProgressSnapshot captures the loop's current state for external consumers (TUI, API).
type ProgressSnapshot struct {
	State       string  `json:"state"`
	SpentUSD    float64 `json:"spent_usd"`
	BudgetUSD   float64 `json:"budget_usd"`
	Transitions int     `json:"transitions"`
}

// Controller ties the state machine to budget enforcement, providing
// a high-level API for driving an autonomous agent loop.
//
// Per-state callbacks (OnEnter*) let external code hook handlers into the
// FSM without the FSM needing to import the caller's package. The callbacks
// fire AFTER the transition completes; their errors are reported via the
// optional OnError hook but do not roll back the transition.
type Controller struct {
	sm              *StateMachine
	budget          *BudgetEnforcer
	onEnterEvaluate func() error       // invoked on every transition into StateEvaluating
	onEnterImprove  func() error       // invoked on every transition into StateImproving
	onPhaseChange   func(phase string) // optional; defaults to a no-op
	onError         func(state LoopState, err error)
}

// NewController creates a controller with a fresh state machine and budget enforcer.
func NewController(budget float64) *Controller {
	c := &Controller{
		sm:     NewStateMachine(),
		budget: NewBudgetEnforcer(budget),
	}
	c.sm.OnChange(c.handleStateChange)
	return c
}

// OnEnterEvaluate registers a callback that runs after every transition into
// StateEvaluating. The callback's error is reported via OnError but does not
// roll back the transition.
func (c *Controller) OnEnterEvaluate(fn func() error) {
	c.onEnterEvaluate = fn
}

// OnEnterImprove registers a callback that runs after every transition into
// StateImproving.
func (c *Controller) OnEnterImprove(fn func() error) {
	c.onEnterImprove = fn
}

// OnPhaseChange registers a callback that runs after every transition with
// the new state's phase name. Defaults to a no-op; wire it to your own
// phase-persistence hook in production.
func (c *Controller) OnPhaseChange(fn func(phase string)) {
	c.onPhaseChange = fn
}

// OnError registers an error sink for callback failures.
func (c *Controller) OnError(fn func(state LoopState, err error)) {
	c.onError = fn
}

// handleStateChange is the StateMachine.OnChange callback. It writes the new
// phase, then dispatches per-state hooks.
//
// CAUTION: this runs while the StateMachine lock is held (per StateMachine.OnChange's
// contract), so callbacks must not call back into the controller's sm.
func (c *Controller) handleStateChange(_ LoopState, to LoopState) {
	if c.onPhaseChange != nil {
		c.onPhaseChange(to.String())
	}
	switch to {
	case StateEvaluating:
		if c.onEnterEvaluate != nil {
			if err := c.onEnterEvaluate(); err != nil && c.onError != nil {
				c.onError(to, err)
			}
		}
	case StateImproving:
		if c.onEnterImprove != nil {
			if err := c.onEnterImprove(); err != nil && c.onError != nil {
				c.onError(to, err)
			}
		}
	}
}

// Start transitions from Idle to Planning.
func (c *Controller) Start() error {
	return c.sm.Transition(StatePlanning)
}

// Advance moves the state machine to the next logical state in the happy path:
// Planning->Executing, Executing->Evaluating, Evaluating->Improving, Improving->Planning.
// Callers use Complete() or Cancel() for terminal transitions.
func (c *Controller) Advance() error {
	current := c.sm.Current()
	next, ok := nextState(current)
	if !ok {
		return fmt.Errorf("no automatic advance from state %s", current)
	}
	return c.sm.Transition(next)
}

// nextState returns the default next state in the happy-path cycle.
func nextState(s LoopState) (LoopState, bool) {
	switch s {
	case StatePlanning:
		return StateExecuting, true
	case StateExecuting:
		return StateEvaluating, true
	case StateEvaluating:
		return StateImproving, true
	case StateImproving:
		return StatePlanning, true
	default:
		return 0, false
	}
}

// Complete transitions from Evaluating to Complete.
func (c *Controller) Complete() error {
	return c.sm.Transition(StateComplete)
}

// RecordSpend records a cost and may trigger a Cooldown transition if spend
// thresholds are breached.
func (c *Controller) RecordSpend(amount float64) {
	c.budget.Record(amount)

	action := c.budget.Check()
	if action >= ActionCooldown {
		current := c.sm.Current()
		// Only transition to cooldown from active states; ignore if already
		// in cooldown, drain, exit, or complete.
		switch current {
		case StateCooldown, StateDrain, StateExit, StateComplete:
			return
		}
		// Best-effort: if transition fails (e.g. concurrent change), that's OK.
		_ = c.sm.Transition(StateCooldown)
	}
}

// Cancel initiates graceful shutdown: current state -> Drain -> Exit.
func (c *Controller) Cancel() {
	current := c.sm.Current()
	if current == StateExit {
		return
	}
	if current != StateDrain {
		// Best-effort transition to Drain; may fail from Complete, that's fine.
		_ = c.sm.Transition(StateDrain)
	}
	_ = c.sm.Transition(StateExit)
}

// State returns the current loop state.
func (c *Controller) State() LoopState {
	return c.sm.Current()
}

// Progress returns a snapshot of current loop progress.
func (c *Controller) Progress() ProgressSnapshot {
	return ProgressSnapshot{
		State:       c.sm.String(),
		SpentUSD:    c.budget.global - c.budget.Remaining(),
		BudgetUSD:   c.budget.global,
		Transitions: len(c.sm.History()),
	}
}
