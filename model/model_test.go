package model

import "testing"

func TestNoteExample(t *testing.T) {
	got, err := Omission(Size{0, 4}, Size{3, 4}, Size{1, 2})
	want := Comparison{Cost{true, "X", 1}, Cost{true, "YX", 2}}
	if err != nil || got != want {
		t.Fatalf("got %+v (%v), want %+v", got, err, want)
	}
	// Same stores and overlap, different constraint on the untouched field.
	for _, d := range []int{2, 3} {
		p, err := Guarded(4, 3, 1, d)
		if err != nil || p.C != (d == 2) {
			t.Fatalf("d=%d: %+v %v", d, p, err)
		}
	}
}

func TestValidation(t *testing.T) {
	skip := []Field{{Value: 1, Skip: true}}
	set := []Field{{Value: 2}}
	for _, initial := range [][]int{nil, {0}, {1}} {
		if _, err := Compare(initial, skip, set, []int{2}); err == nil {
			t.Errorf("accepted %v", initial)
		}
	}
	if _, err := Guarded(4, 3, 3, 2); err == nil {
		t.Error("accepted invalid replacement")
	}
	if _, err := Omission(Size{1, 2}, Size{1, 3}, Size{0, 1}); err == nil {
		t.Error("accepted changed capacity")
	}
}

// Oracle for the arbitrary-width theorem. Assigning a bitmask to each
// target makes the exhaustive test small enough for normal go test runs.
type write struct{ field, value int }
type costs [32]int

func enumerate(x, y []write, target, last, changes int, minima *costs) int {
	if len(x)+len(y) == 0 {
		if minima[target] == 0 || changes < minima[target] {
			minima[target] = changes
		}
		return 1
	}
	n := 0
	for w, seq := range [][]write{x, y} {
		if len(seq) == 0 {
			continue
		}
		next := target&^(1<<seq[0].field) | seq[0].value<<seq[0].field
		count := changes
		if last >= 0 && last != w {
			count++
		}
		if w == 0 {
			n += enumerate(x[1:], y, next, w, count, minima)
		} else {
			n += enumerate(x, y[1:], next, w, count, minima)
		}
	}
	return n
}
func proposal(code, width int) ([]Field, []write, []write) {
	fields := make([]Field, width)
	var actual, all []write
	for i := range fields {
		digit := code % 3
		code /= 3
		fields[i] = Field{Value: digit / 2, Skip: digit == 0}
		w := write{i, fields[i].Value}
		all = append(all, w)
		if digit != 0 {
			actual = append(actual, w)
		}
	}
	return fields, actual, all
}
func TestAllBinaryFields(t *testing.T) {
	orders, triples, lower, restoredOnly := 0, 0, 0, 0
	for width, limit := 1, 3; width <= 5; width, limit = width+1, limit*3 {
		initial, target := make([]int, width), make([]int, width)
		for a := 1; a < limit; a++ {
			x, xs, xf := proposal(a, width)
			for b := 1; b < limit; b++ {
				y, ys, yf := proposal(b, width)
				var masked, full costs
				orders += enumerate(xs, ys, 0, -1, 0, &masked)
				enumerate(xf, yf, 0, -1, 0, &full)
				for bits := 0; bits < 1<<width; bits++ {
					for i := range target {
						target[i] = bits >> i & 1
					}
					got, err := Compare(initial, x, y, target)
					if err != nil || got.Emitted.Changes != masked[bits] || got.Restored.Changes != full[bits] ||
						got.Emitted.Reachable != (masked[bits] > 0) || got.Restored.Reachable != (full[bits] > 0) {
						t.Fatalf("x=%v y=%v target=%v got %+v (%v) want %d/%d", x, y, target, got, err, masked[bits], full[bits])
					}
					if masked[bits] != 0 {
						triples++
						if masked[bits] > full[bits] {
							t.Fatal("restoration lowered the minimum")
						}
						if masked[bits] < full[bits] {
							lower++
						}
					} else if full[bits] != 0 {
						restoredOnly++
					}
				}
			}
		}
	}
	t.Logf("%d masked orders, %d triples, %d lower, %d restored only", orders, triples, lower, restoredOnly)
	if orders != 2572456 || triples != 176434 || lower != 55156 || restoredOnly != 223076 {
		t.Fatal("totals differ from research note 01")
	}
}

// Independent event interpreter for the guarded experiment. '?' reads
// capacity, 'B' writes both fields, 'L' length and 'C' capacity.
func schedules(x, y string, current Size, n, a int, other Size, blocked bool, totals *[3]int) bool {
	if len(x)+len(y) == 0 {
		totals[0]++
		if blocked {
			totals[1]++
			return false
		}
		if current.Len > current.Cap {
			totals[2]++
			return true
		}
		return false
	}
	bad := false
	for w, seq := range []string{x, y} {
		if len(seq) == 0 {
			continue
		}
		s, observed, fail := current, a, blocked
		p := other
		if w == 0 {
			p = Size{n, a}
		}
		switch seq[0] {
		case '?':
			observed = s.Cap
			fail = n > observed
		case 'B':
			s = p
		case 'L':
			s.Len = p.Len
		case 'C':
			s.Cap = p.Cap
		}
		if w == 0 {
			bad = schedules(x[1:], y, s, n, observed, other, fail, totals) || bad
		} else {
			bad = schedules(x, y[1:], s, n, observed, other, fail, totals) || bad
		}
	}
	return bad
}
func TestAllGuardedSchedules(t *testing.T) {
	var totals [3]int
	for c := 0; c <= 8; c++ {
		for n := 0; n <= 8; n++ {
			for d := 0; d <= 8; d++ {
				for m := 0; m <= d; m++ {
					p, err := Guarded(c, n, m, d)
					if err != nil {
						t.Fatal(err)
					}
					for _, v := range []struct {
						x, y string
						bad  bool
					}{
						{"?B", "B", p.A}, {"?L", "B", p.B}, {"?L", "LC", p.C}, {"?L", "CL", p.C},
						{"?LC", "LC", p.DLC_LC}, {"?LC", "CL", p.DLC_CL}, {"?CL", "LC", p.DCL_LC}, {"?CL", "CL", p.DCL_CL},
					} {
						if schedules(v.x, v.y, Size{0, c}, n, 0, Size{m, d}, false, &totals) != v.bad {
							t.Fatalf("%d %d %d %d %+v", c, n, m, d, v)
						}
					}
				}
			}
		}
	}
	t.Logf("%d schedules, %d blocked, %d invalid", totals[0], totals[1], totals[2])
	if totals != [3]int{211410, 85320, 6930} {
		t.Fatal("totals differ from research note 01")
	}
}
