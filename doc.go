// Package agentloop implements a perpetual autonomous-agent control loop: a
// guarded finite-state machine (Idle -> Planning -> Executing -> Evaluating
// -> Improving -> Planning, with Cooldown/Drain/Exit side paths) plus a
// threshold-based budget enforcer that can force the loop into Cooldown
// when spend crosses configurable warn/cooldown/escalate/stop thresholds.
package agentloop
