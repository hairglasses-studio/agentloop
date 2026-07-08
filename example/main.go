// Command example drives agentloop's Controller through a mock
// plan/execute/evaluate/improve cycle, including a forced Cooldown once
// the budget threshold is crossed mid-loop, before finishing successfully.
package main

import (
	"fmt"
	"log"

	"github.com/hairglasses-studio/agentloop"
)

func main() {
	c := agentloop.NewController(10.0) // $10 mock budget

	c.OnEnterEvaluate(func() error {
		fmt.Println("  [evaluate] scoring last execution...")
		return nil
	})
	c.OnEnterImprove(func() error {
		fmt.Println("  [improve] refining plan from evaluation feedback...")
		return nil
	})
	c.OnPhaseChange(func(phase string) {
		fmt.Printf("-> phase: %s\n", phase)
	})
	c.OnError(func(state agentloop.LoopState, err error) {
		log.Printf("callback error in %s: %v", state, err)
	})

	must := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}

	// First pass through the happy path: Idle -> Planning -> Executing ->
	// Evaluating -> Improving.
	must(c.Start())
	fmt.Println("  [plan] drafting iteration 1...")
	must(c.Advance()) // -> Executing
	fmt.Println("  [execute] running agent workers...")
	c.RecordSpend(3.0) // $3 / $10 = 30%, still continue
	must(c.Advance())  // -> Evaluating (fires OnEnterEvaluate)
	c.RecordSpend(3.0) // $6 / $10 = 60%, still continue
	must(c.Advance())  // -> Improving (fires OnEnterImprove)

	// A cost spike while improving crosses the 90% cooldown threshold. The
	// controller forces a Cooldown transition from whatever state it's in.
	c.RecordSpend(3.0) // $9 / $10 = 90% -> forces Cooldown
	if c.State() == agentloop.StateCooldown {
		p := c.Progress()
		fmt.Printf("   budget threshold crossed: spent $%.2f of $%.2f\n", p.SpentUSD, p.BudgetUSD)
		// Recover back into Planning and finish the job.
		must(c.Start())
	}

	fmt.Println("  [plan] drafting iteration 2...")
	must(c.Advance()) // -> Executing
	fmt.Println("  [execute] running agent workers...")
	must(c.Advance()) // -> Evaluating (fires OnEnterEvaluate)
	must(c.Complete())

	fmt.Printf("\nfinal state: %s\n", c.State())
	fmt.Printf("total transitions recorded: %d\n", c.Progress().Transitions)
}
