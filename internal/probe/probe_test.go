package probe

import (
	"runtime"
	"testing"
)

func TestCompiler(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("amd64 compiler check")
	}
	p, err := Run()
	if err != nil {
		t.Fatal(err)
	}
	if p.Fast != "L" || p.Growth != "CL" || p.Reslice != "L" || p.Replace != "LC" {
		t.Fatal(p)
	}
}
func TestMissingEvidence(t *testing.T) {
	if _, err := parse("test", "probes.Add STEXT"); err == nil {
		t.Fatal("accepted incomplete listing")
	}
}
