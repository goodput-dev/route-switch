package gateway

import (
	"sync"
	"testing"
)

// The proxy calls SelectCombination from one goroutine per request, so these
// strategies must not share unsynchronized random state. Run with -race.
func TestLoadBalancer_ConcurrentSelection(t *testing.T) {
	for _, strategy := range []LoadBalancerStrategy{RoundRobinStrategy, RandomStrategy, WeightedRoundRobin} {
		t.Run(string(strategy), func(t *testing.T) {
			registry := NewPromptRegistry()
			for _, id := range []string{"a", "b"} {
				if err := registry.AddCombination(&PromptCombination{ID: id, Name: id, Prompt: "p", Model: "m", Provider: "x", Weight: 1}); err != nil {
					t.Fatal(err)
				}
			}
			lb := NewLoadBalancer(registry, strategy)

			var wg sync.WaitGroup
			for range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range 100 {
						if _, err := lb.SelectCombination(); err != nil {
							t.Error(err)
						}
					}
				}()
			}
			wg.Wait()
		})
	}
}
