// Package model reasons about the final fields published by two writers.
// There is one common field order, each writer stores each field at most
// once, and proposals have already been computed. All merges of the two
// ordered sequences of indivisible stores are allowed.
package model

import "fmt"

// Field is one proposed value. A skipped value must equal the initial value.
type Field struct {
	Value int
	Skip  bool
}

// Cost counts changes of writer between adjacent stores. It does not count
// context switches. An unreachable result has no cost or winner sequence.
type Cost struct {
	Reachable bool   `json:"reachable"`
	Winners   string `json:"winners,omitempty"`
	Changes   int    `json:"changes,omitempty"`
}

// Comparison measures the same target with and without skipped stores.
type Comparison struct {
	Emitted  Cost `json:"emitted"`
	Restored Cost `json:"restored"`
}

// Compare computes two exact minima in linear time. All slices must be in
// the common store order. Both writers must have at least one actual store.
func Compare(initial []int, x, y []Field, target []int) (Comparison, error) {
	if len(initial) != len(target) || len(x) != len(initial) || len(y) != len(initial) {
		return Comparison{}, fmt.Errorf("field counts differ")
	}
	var hasX, hasY bool
	for i, v := range initial {
		if (x[i].Skip && x[i].Value != v) || (y[i].Skip && y[i].Value != v) {
			return Comparison{}, fmt.Errorf("field %d skips a changed value", i)
		}
		hasX = hasX || !x[i].Skip
		hasY = hasY || !y[i].Skip
	}
	if !hasX || !hasY {
		return Comparison{}, fmt.Errorf("both writers must store at least one field")
	}
	return Comparison{minimum(x, y, target, false), minimum(x, y, target, true)}, nil
}

func minimum(x, y []Field, target []int, restore bool) Cost {
	var last byte
	runs := 0
	winners := make([]byte, 0, len(target))
	for i, want := range target {
		a, b := x[i], y[i]
		// If neither stores, their values equal the initial value.
		if !restore && (a.Skip || b.Skip) {
			only := a.Value
			if a.Skip {
				only = b.Value
			}
			if only != want {
				return Cost{}
			}
			continue
		}
		if want != a.Value && want != b.Value {
			return Cost{}
		}
		if a.Value == b.Value {
			continue
		}
		winner := byte('X')
		if b.Value == want {
			winner = 'Y'
		}
		if winner != last {
			runs++
		}
		last = winner
		winners = append(winners, winner)
	}
	return Cost{Reachable: true, Winners: string(winners), Changes: max(1, runs)}
}
