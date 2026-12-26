package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/norpol/untorn/internal/check"
)

func TestCLI(t *testing.T) {
	for _, test := range []struct {
		args   string
		status int
		want   string
	}{
		{"help", 0, "untorn check"},
		{"unknown", 2, "untorn check"},
		{"model 4 3 1 2", 0, "1 with omission, 2 restored"},
		{"model 4 3 1 3", 0, "C partial split false"},
		{"model -json 4 3 1 2", 0, `"B": true`},
		{"model 1 2 3 2", 2, "0 <= m <= d"},
		{"model -json 3 2 n 5", 2, "inconclusive"},
		{"check -json", 2, "inconclusive"},
		{"check -h", 0, "-appends"},
	} {
		var out bytes.Buffer
		if rc := run(strings.Fields(test.args), &out, &out); rc != test.status || !strings.Contains(out.String(), test.want) {
			t.Fatalf("%s = %d, %s", test.args, rc, out.String())
		}
	}
}

// Compile but do not execute the temporary collector. The three versions
// differ only in which mutex, if any, encloses the same append.
func TestCollectorEndToEnd(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("amd64 compiler check")
	}
	dir := t.TempDir()
	t.Setenv("GOWORK", "off")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/results\n\ngo 1.22\n"), 0600); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile("../../examples/collector/collector.go")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "collector.go")
	for _, test := range []struct {
		status int
		name   string
	}{
		{0, "guarded"}, {1, "unguarded"}, {2, "inconclusive"},
	} {
		src := string(original)
		if test.status != 0 {
			src = strings.ReplaceAll(src, "var mu sync.Mutex", "")
		}
		if test.status == 1 {
			src = strings.NewReplacer("mu.Lock()", "", "mu.Unlock()", "").Replace(src)
		}
		if test.status == 2 {
			src = strings.Replace(src, "mu.Lock()", "var mu sync.Mutex; mu.Lock()", 1)
		}
		if err := os.WriteFile(file, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		rc := run([]string{"check", "-json", "-func", "Results", "-slice", "results", file}, &out, &diag)
		var r check.Report
		if err := json.Unmarshal(out.Bytes(), &r); err != nil || rc != test.status || r.Status != test.name {
			t.Fatalf("%s = %d %v\n%s\n%s", test.name, rc, err, out.String(), diag.String())
		}
		if (test.status == 1) != (r.Mixed != nil) {
			t.Fatalf("incorrect size comparison %s", out.String())
		}
	}
}
