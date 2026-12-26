package check

import (
	"fmt"
	"strings"
	"testing"
)

const open = "items = append(items, item)"

func fixture(decls, body string) []byte {
	return []byte(fmt.Sprintf(`package example
import synch "sync"
func Collect(){
var items []int
%s
for i:=0;i<5;i++ {
go func(item int){
%s
}(i)
}
}
`, decls, body))
}

func TestSource(t *testing.T) {
	for _, test := range []struct {
		name, decls, body, guard string
		ok                       bool
	}{
		{"missing", "", open, "", true},
		{"mutex", "var m synch.Mutex", "m.Lock();" + open + ";m.Unlock()", "m", true},
		{"defer", "var m synch.Mutex", "m.Lock();defer m.Unlock();" + open, "m", true},
		{"unlocked early", "var m synch.Mutex", "m.Lock();m.Unlock();" + open, "", false},
		{"local", "", "var m synch.Mutex;m.Lock();" + open + ";m.Unlock()", "", false},
		{"shadowed mutex", "var m synch.Mutex", "var m synch.Mutex;m.Lock();" + open + ";m.Unlock()", "", false},
		{"different", "var m,n synch.Mutex", "m.Lock();" + open + ";n.Unlock()", "", false},
		{"fake", "var m Other", "m.Lock();" + open + ";m.Unlock()", "", false},
		{"read lock", "var m synch.RWMutex", "m.RLock();" + open + ";m.RUnlock()", "", false},
		{"shadowed slice", "", "var items []int;" + open, "", false},
		{"shadowed append", "", "append:=f;" + open, "", false},
		{"multiple assignments", "", open + ";" + open, "", false},
		{"address escape", "", "p:=&items;" + open, "", false},
		{"different slice", "", "items=append(other,item)", "", false},
		{"variadic", "", "items=append(items,more...)", "", false},
		{"multiple elements", "", "items=append(items,item,item)", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, err := Inspect("c.go", fixture(test.decls, test.body), "Collect", "items", "")
			if (err == nil) != test.ok || s.Guard != test.guard {
				t.Fatalf("site %+v, error %v", s, err)
			}
			if test.ok && (s.Line != 8 || s.Worker != "go" || s.Element != "int") {
				t.Fatalf("wrong site %+v", s)
			}
		})
	}
}

func TestConcurrencyContext(t *testing.T) {
	src := []byte(`package p
import group "golang.org/x/sync/errgroup"
func F(){
 var r []*int
 g,ctx:=group.WithContext(ctx)
 for i:=range jobs {g.Go(func()error { r=append(r, &i);return nil })}
}`)
	s, err := Inspect("a.go", src, "F", "r", "")
	if err != nil || s.Worker != "errgroup.Go" || s.Element != "pointer" {
		t.Fatalf("%+v %v", s, err)
	}
	for _, change := range [][2]string{{"group.WithContext", "custom.WithContext"}, {"for i:=range jobs", "if cond"}, {"g.Go", "g.Do"}} {
		if _, err := Inspect("a.go", []byte(strings.Replace(string(src), change[0], change[1], 1)), "F", "r", ""); err == nil {
			t.Errorf("accepted %v", change)
		}
	}
	cb := []byte(`package example
func F(){
 type task struct {a,b *int; c chan int}
 r:=[]task{}
 queue.Visit(func(t task){r=append(r,t)})
}`)
	if _, err := Inspect("a.go", cb, "F", "r", ""); err == nil {
		t.Error("guessed callback semantics")
	}
	if _, err := Inspect("a.go", cb, "F", "r", "Different"); err == nil {
		t.Error("matched wrong callback")
	}
	s, err = Inspect("a.go", cb, "F", "r", "Visit")
	if err != nil || s.Element != "pointers[3]" {
		t.Fatalf("%+v %v", s, err)
	}
}

const listing = "p.Collect.func1 STEXT size=200\n" +
	"\t0x01 00001 (/src/c.go:8)\tMOVQ\tp.&items+80(SP), DX\n" +
	"\t0x02 00002 (/src/c.go:8)\tMOVQ\t16(DX), CX\n" +
	"\t0x03 00003 (/src/c.go:8)\tMOVQ\t8(DX), BX\n" +
	"\t0x04 00004 (/src/c.go:8)\tINCQ\tBX\n" +
	"\t0x05 00005 (/src/c.go:8)\tCMPQ\tCX, BX\n" +
	"\t0x06 00006 (/src/c.go:8)\tJCC\t12\n" +
	"\t0x07 00007 (/src/c.go:8)\tCALL\truntime.growslice(SB)\n" +
	"\t0x08 00008 (/src/c.go:8)\tMOVQ\tp.&items+80(SP), R9\n" +
	"\t0x09 00009 (/src/c.go:8)\tMOVQ\tCX, 16(R9)\n" +
	"\t0x0a 00010 (/src/c.go:8)\tMOVQ\tAX, 8(R11)\n" +
	"\t0x0b 00011 (/src/c.go:8)\tMOVQ\tR9, DX\n" +
	"\t0x0c 00012 (/src/c.go:8)\tMOVQ\tBX, 8(DX)\n"

func TestListing(t *testing.T) {
	s, err := Inspect("c.go", fixture("", open), "Collect", "items", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{"&items", "&different"}, {"c.go:8", "d.go:8"}, {"Collect.func1", "Other.func1"},
		{"CX, 16(R9)", "CX, 16(R11)"}, {"8(DX)", "8(SP)"}, {"JCC\t12", "JCC\t9"},
		{"INCQ", "DECQ"}, {"CMPQ", "NOP"}, {"growslice", "other"}, {"\tMOVQ", "\tMOVD"},
	} {
		if _, err := Listing(strings.NewReader(strings.ReplaceAll(listing, change[0], change[1])), s); err == nil {
			t.Errorf("accepted %v", change)
		}
	}
	withExtraStore := listing + "\t0x0d 00013 (/src/c.go:8)\tMOVQ\tCX, 16(DX)\n"
	if _, err := Listing(strings.NewReader(withExtraStore), s); err == nil {
		t.Error("classified an extra capacity store as omission")
	}
	if _, err := Listing(strings.NewReader(listing+listing), s); err == nil {
		t.Error("two matches")
	}
	for _, n := range []int{1, 2, 4, 5, 257} {
		r, err := Check(s, strings.NewReader(listing), n)
		if n == 1 || n == 257 {
			if err == nil {
				t.Error("accepted invalid budget")
			}
			continue
		}
		if err != nil || r.Status != "unguarded" || !r.LostUpdate || r.Stores.Capacity != 9 || r.Stores.Length != 12 {
			t.Fatalf("%+v %v", r, err)
		}
		if (n == 5) != (r.Mixed != nil) {
			t.Fatalf("unexpected model for %d: %+v", n, r)
		}
		if m := r.Mixed; m != nil && (m.Cost.Emitted.Changes != 1 || m.Cost.Restored.Changes != 2 || m.Final.Len <= m.Final.Cap) {
			t.Fatal(m)
		}
	}
	guarded, err := Inspect("c.go", fixture("var m synch.Mutex", "m.Lock();"+open+";m.Unlock()"), "Collect", "items", "")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(guarded, strings.NewReader(listing), 5)
	if err != nil || r.Status != "guarded" || r.LostUpdate || r.Mixed != nil {
		t.Fatalf("%+v %v", r, err)
	}
}

// Go can place the conditional jump at an inlined Lock position and
// spill a captured slice only on the growth path, under the callback's
// position. These variations still have to identify the exact same slot.
func TestClosureSpill(t *testing.T) {
	s, err := Inspect("c.go", fixture("", open), "Collect", "items", "")
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(listing, "p.&items+80(SP), DX", "8(SI), DX", 1)
	modified = strings.Replace(modified, "(/src/c.go:8)\tJCC", "(/src/sync/mutex.go:46)\tJCC", 1)
	spill := "\t0x06 00006 (/src/c.go:7)\tMOVQ\tDX, p.&items+80(SP)\n"
	modified = strings.Replace(modified, "\t0x07", spill+"\t0x07", 1)
	if _, err := Listing(strings.NewReader(modified), s); err != nil {
		t.Fatal(err)
	}
	modified = strings.Replace(modified, "&items+80", "&items+88", 1)
	if _, err := Listing(strings.NewReader(modified), s); err == nil {
		t.Fatal("accepted different stack slots")
	}
}

func TestCalibrationControls(t *testing.T) {
	stores := Stores{Fast: "L", Growth: "CL"}
	// Plenty of room everywhere, or growth on every append. Neither
	// supplies the required pair of different capacity observations.
	for _, caps := range [][]int{{0, 8, 8, 8, 8, 8}, {0, 1, 2, 3, 4, 5}} {
		if m, err := mixedSize(stores, caps); m != nil || err != nil {
			t.Fatalf("%v: %v %v", caps, m, err)
		}
	}
	if _, err := mixedSize(Stores{Fast: "CL", Growth: "CL"}, []int{0, 1, 2, 4, 4, 8}); err == nil {
		t.Fatal("unobserved omission")
	}
}
