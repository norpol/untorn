package model

import "fmt"

// Size is the length and capacity projection of a slice.
type Size struct {
	Len int `json:"len"`
	Cap int `json:"cap"`
}

func (s Size) valid() bool { return 0 <= s.Len && s.Len <= s.Cap }

// Bounds reports existence of a final length greater than capacity.
// In D's name, LC means length then capacity and CL means the reverse.
// The order before the underscore is X's. For C either order gives P.
type Bounds struct {
	A      bool `json:"A"`
	B      bool `json:"B"`
	C      bool `json:"C"`
	DLC_LC bool `json:"D_LC_LC"`
	DLC_CL bool `json:"D_LC_CL"`
	DCL_LC bool `json:"D_CL_LC"`
	DCL_CL bool `json:"D_CL_CL"`
}

// Guarded starts at (0,c). X checks n against its capacity observation
// separately from its stores. Y publishes a valid replacement (m,d).
// A negative length is outside the experiment. A failed bound check is
// permitted but cannot give a completed invalid result.
func Guarded(c, n, m, d int) (Bounds, error) {
	if c < 0 || n < 0 || m < 0 || m > d {
		return Bounds{}, fmt.Errorf("expected nonnegative c, n and 0 <= m <= d")
	}
	p := d < n && n <= c
	q := n <= c && c < m
	return Bounds{B: p, C: p, DLC_LC: p || q, DLC_CL: q, DCL_LC: p, DCL_CL: p || q}, nil
}

// Omission compares a length-only update X with a complete publication Y.
// Both orders of the two size fields yield the same minimum for this
// target. Use capacity first to match the supported append lowering.
func Omission(initial, x, y Size) (Comparison, error) {
	if !initial.valid() || !x.valid() || !y.valid() || x.Cap != initial.Cap {
		return Comparison{}, fmt.Errorf("expected valid sizes and X retaining the initial capacity")
	}
	return Compare([]int{initial.Cap, initial.Len},
		[]Field{{Value: x.Cap, Skip: true}, {Value: x.Len}},
		[]Field{{Value: y.Cap}, {Value: y.Len}},
		[]int{y.Cap, x.Len})
}
