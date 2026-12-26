package check

import (
	"fmt"
	"io"

	"github.com/norpol/untorn/model"
)

// Report separates compiler observations from the conditional arithmetic.
// A guarded site still has a store mask. It has no overlapping publications
// under this contract, so no mixed-state comparison is made.
type Report struct {
	Site       Site   `json:"site"`
	Stores     Stores `json:"stores"`
	Status     string `json:"status"`
	Appends    int    `json:"appends"`
	Capacities []int  `json:"sequential_capacities"`
	LostUpdate bool   `json:"lost_update_possible"`
	Mixed      *Mixed `json:"conditional_size_example,omitempty"`
}

type Mixed struct {
	Initial model.Size       `json:"initial"`
	X       model.Size       `json:"x"`
	Y       model.Size       `json:"y"`
	Final   model.Size       `json:"final"`
	Cost    model.Comparison `json:"minimum_changes"`
}

// Check verifies a caller-selected collection site. The input contract
// assumes that appends can overlap in the absence of a common guard.
func Check(site Site, listing io.Reader, appends int) (Report, error) {
	if appends < 2 || appends > 256 {
		return Report{}, fmt.Errorf("appends must be between 2 and 256")
	}
	stores, err := Listing(listing, site)
	if err != nil {
		return Report{}, err
	}
	r := Report{Site: site, Stores: stores, Appends: appends}
	switch site.Element {
	case "error":
		r.Capacities = capacities[error](appends)
	case "pointers[2]":
		r.Capacities = capacities[[2]*int](appends)
	case "pointers[3]":
		r.Capacities = capacities[[3]*int](appends)
	case "pointers[4]":
		r.Capacities = capacities[[4]*int](appends)
	case "pointer", "pointers[1]":
		r.Capacities = capacities[*int](appends)
	case "int":
		r.Capacities = capacities[int](appends)
	case "string":
		r.Capacities = capacities[string](appends)
	default:
		return Report{}, fmt.Errorf("unsupported capacity calibration")
	}
	if site.Guard != "" {
		r.Status = "guarded"
		return r, nil
	}
	r.Status = "unguarded"
	// Two proposals from the same observation both add one. Whichever
	// length survives, it accounts for only one of the two results.
	r.LostUpdate = true
	r.Mixed, err = mixedSize(stores, r.Capacities)
	return r, err
}

// Keep calibration growth in a separate call to avoid inlining it into a
// small fixed-size loop. This measures the runtime that built Untorn.
//
//go:noinline
func grow[T any](items []T) []T {
	var zero T
	return append(items, zero)
}

func capacities[T any](n int) []int {
	caps := make([]int, n+1)
	var items []T
	for i := 1; i <= n; i++ {
		items = grow(items)
		caps[i] = cap(items)
	}
	return caps
}

// Y's proposal is the first growth from empty. X uses a later valid
// prefix with room for one more item. The prefix contains n-1 appends,
// then X and Y each contribute one, requiring n+1 calls in total.
// This assumption is conditional. We do not infer timing from the AST.
func mixedSize(stores Stores, caps []int) (*Mixed, error) {
	if stores.Fast != "L" || stores.Growth != "CL" || len(caps) < 3 || caps[0] != 0 {
		return nil, fmt.Errorf("incompatible size model")
	}
	y := model.Size{Len: 1, Cap: caps[1]}
	for n := 2; n+1 < len(caps); n++ {
		c := caps[n-1]
		if n > c || caps[n] != c {
			continue
		}
		bounds, err := model.Guarded(c, n, y.Len, y.Cap)
		if err != nil {
			return nil, err
		}
		if !bounds.C {
			continue
		}
		m := &Mixed{
			Initial: model.Size{Len: n - 1, Cap: c},
			X:       model.Size{Len: n, Cap: c}, Y: y,
			Final: model.Size{Len: n, Cap: y.Cap},
		}
		m.Cost, err = model.Omission(m.Initial, m.X, m.Y)
		return m, err
	}
	return nil, nil
}
