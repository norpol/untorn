// Package collector shows an append protected by one shared mutex.
package collector

import "sync"

// Results calls each job once and collects only non-nil errors.
// Completion order is unspecified.
func Results(jobs []func() error) []error {
	var results []error
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := job(); err != nil {
				mu.Lock()
				results = append(results, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return results
}
