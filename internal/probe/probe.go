// Package probe compiles a fixed, self-contained Go program to check
// whether the skipped-store premise holds on the local Go compiler.
package probe

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

//go:embed testdata/stores.go
var source []byte

type Result struct {
	Compiler string `json:"compiler"`
	Reslice  string `json:"reslice"`
	Replace  string `json:"replace"`
	Fast     string `json:"append_in_capacity"`
	Growth   string `json:"append_growth"`
}

func Run() (Result, error) {
	if runtime.GOARCH != "amd64" {
		return Result{}, fmt.Errorf("compiler probe supports amd64 only")
	}
	tmp, err := os.MkdirTemp("", "untorn-probe-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmp)
	if err = os.WriteFile(filepath.Join(tmp, "stores.go"), source, 0600); err != nil {
		return Result{}, err
	}
	compile := func(args ...string) (string, error) {
		cmd := exec.Command("go", append([]string{"tool", "compile"}, args...)...)
		cmd.Dir = tmp
		cmd.Env = append(os.Environ(), "GOARCH=amd64", "GOPROXY=off", "GOWORK=off")
		data, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("go tool compile: %w\n%s", err, data)
		}
		return strings.TrimSpace(string(data)), nil
	}
	version, err := compile("-V")
	if err != nil {
		return Result{}, err
	}
	asm, err := compile("-p", "probes", "-S", "-o", "stores.o", "stores.go")
	if err != nil {
		return Result{}, err
	}
	return parse(version, asm)
}

func parse(compiler, asm string) (Result, error) {
	r := Result{Compiler: compiler}
	var current *string
	var grow, capacity, join, length int
	var capRead bool
	for _, line := range strings.Split(asm, "\n") {
		if sym, _, ok := strings.Cut(line, " STEXT "); ok {
			switch sym {
			case "probes.Reslice":
				current = &r.Reslice
			case "probes.Replace":
				current = &r.Replace
			case "probes.Add":
				current = &r.Growth
			default:
				current = nil
			}
			continue
		}
		if current == nil {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pc, e := strconv.Atoi(fields[1])
		if e != nil {
			continue
		}
		op, arg := fields[3], fields[4]
		if current == &r.Growth {
			if op == "JCC" {
				join, _ = strconv.Atoi(arg)
			}
			if op == "CALL" && arg == "runtime.growslice(SB)" {
				grow = pc
			}
		}
		if current == &r.Reslice && op == "MOVQ" && arg == "probes.Items+16(SB)," {
			capRead = true
		}
		if len(fields) != 6 || op != "MOVQ" {
			continue
		}
		switch fields[5] {
		case "probes.Items+8(SB)":
			*current += "L"
			if current == &r.Growth {
				length = pc
			}
		case "probes.Items+16(SB)":
			*current += "C"
			if current == &r.Growth {
				capacity = pc
			}
		}
	}
	if !capRead || r.Reslice != "L" || r.Replace != "LC" || r.Growth != "CL" || grow <= 0 || grow >= capacity || capacity >= length || join != length {
		return Result{}, fmt.Errorf("unrecognized amd64 lowering in %s, no mask inferred", compiler)
	}
	r.Fast = "L"
	return r, nil
}
