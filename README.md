# agentloop

> **Maintenance has ended.** The source and documentation remain available for existing Go imports and reference. No further releases or fixes are planned.

[![ci](https://github.com/hairglasses-studio/agentloop/actions/workflows/ci.yml/badge.svg)](https://github.com/hairglasses-studio/agentloop/actions/workflows/ci.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/hairglasses-studio/agentloop.svg)](https://pkg.go.dev/github.com/hairglasses-studio/agentloop) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A perpetual autonomous-agent control loop for Go: a guarded finite-state
machine driving Plan -> Execute -> Evaluate -> Improve, wrapped with a
threshold-driven budget enforcer that can force the loop into cooldown
mid-cycle when spend runs hot.

Zero dependencies outside the Go standard library.

## Why

Long-running agent loops (an agent that plans, executes, evaluates its own
output, and improves before looping back) need two things that are easy to
get wrong by hand:

1. **Guarded transitions.** Not every state can go to every other state.
   `agentloop` encodes the valid transition table once and rejects anything
   else, so a bug elsewhere in your program can't accidentally skip
   evaluation or resume from a terminal state.
2. **Budget-driven state coercion.** An autonomous loop that spends money
   (LLM tokens, compute, API calls) needs a way to notice it's running hot
   and change its own behavior — not just log a warning after the fact.
   `agentloop`'s `BudgetEnforcer` maps spend percentage to an action
   (`continue` / `warn` / `cooldown` / `escalate` / `stop`), and `Controller`
   wires that straight into a forced `Cooldown` transition.

## Core pieces

- **`StateMachine`** — a thread-safe FSM over `LoopState` (`Idle`,
  `Planning`, `Executing`, `Evaluating`, `Improving`, `Complete`, `Cooldown`,
  `Drain`, `Exit`). Holds the standard transition table, records a full
  history of transitions, and notifies an `OnChange` callback after every
  successful move.
- **`BudgetEnforcer`** — tracks cumulative spend against a global cap and
  reports the highest-priority `BudgetAction` crossed: 80% -> `warn`, 90% ->
  `cooldown`, 95% -> `escalate`, 100% -> `stop`. A zero or negative budget
  means "unlimited."
- **`Controller`** — the high-level API. Wires per-state callbacks
  (`OnEnterEvaluate`, `OnEnterImprove`, `OnPhaseChange`, `OnError`) onto the
  state machine, exposes `Start`/`Advance`/`Complete`/`Cancel` for driving
  the happy path and graceful shutdown, and calls `RecordSpend` to feed the
  budget enforcer and force `Cooldown` when thresholds are breached.

## Install

```sh
go get github.com/hairglasses-studio/agentloop
```

## Usage

Start with a fresh controller from `agentloop.NewController(budgetUSD)`.
The caller supplies a `work` function that runs one phase and returns its
cost, whether the evaluation passed, and any error.

```go
func run(c *agentloop.Controller, work func(agentloop.LoopState) (float64, bool, error)) error {
	if err := c.Start(); err != nil {
		return err
	}
	for {
		phase := c.State()
		cost, passed, err := work(phase)
		c.RecordSpend(cost)
		if err != nil {
			return err
		}
		if c.State() == agentloop.StateCooldown {
			return fmt.Errorf("budget cooldown after spending $%.2f", c.Progress().SpentUSD)
		}
		if phase == agentloop.StateEvaluating && passed {
			return c.Complete()
		}
		if err := c.Advance(); err != nil {
			return err
		}
	}
}
```

A failed evaluation advances to improvement. A budget cooldown returns control
to the caller. The controller retains its spend, so restarting immediately
would leave the same budget threshold in effect.

See [`example/main.go`](example/main.go) for a complete runnable program
that drives the FSM through a mock plan/execute/evaluate/improve cycle,
including a forced cooldown once the budget threshold is crossed.

## Testing

```sh
go build ./...
go test ./...
```

## Status

No tagged releases yet. The API may change before v1.0.

## Related

Part of a set of small Go packages for running fleets of coding agents:

- [mcp-gateway](https://github.com/hairglasses-studio/mcp-gateway): JSON-RPC reverse proxy for MCP servers
- [hook-runner](https://github.com/hairglasses-studio/hook-runner): governed hook execution for agent tool use
- [agent-patterns](https://github.com/hairglasses-studio/agent-patterns): multi-agent coordination primitives
- [durable-recovery](https://github.com/hairglasses-studio/durable-recovery): crash recovery and resume for agent sessions
- [leasequeue](https://github.com/hairglasses-studio/leasequeue): crash-safe work leases with fencing tokens
- [worktree-isolate](https://github.com/hairglasses-studio/worktree-isolate): git worktrees for parallel agents
- [agent-consensus](https://github.com/hairglasses-studio/agent-consensus): quorum before an agent acts
- [provider-quota](https://github.com/hairglasses-studio/provider-quota): LLM rate-limit headroom signal
- [provider-shim](https://github.com/hairglasses-studio/provider-shim): one interface over the Claude, Codex and Gemini CLIs
- [browserctl](https://github.com/hairglasses-studio/browserctl): Chrome DevTools Protocol reliability facade
- [syspressure](https://github.com/hairglasses-studio/syspressure): system pressure classifier

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security issues as described in [SECURITY.md](SECURITY.md).

## License

MIT. See [LICENSE](LICENSE).
