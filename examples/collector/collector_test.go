package collector

import (
	"errors"
	"testing"
)

func TestResults(t *testing.T) {
	failure := errors.New("job failed")
	var jobs []func() error
	for i := range 100 {
		jobs = append(jobs, func() error {
			if i%2 == 0 {
				return failure
			}
			return nil
		})
	}
	if got := len(Results(jobs)); got != 50 {
		t.Fatalf("collected %d errors, want 50", got)
	}
}
