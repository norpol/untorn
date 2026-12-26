// Command untorn checks a specific Go slice collector regression contract.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/norpol/untorn/internal/check"
	"github.com/norpol/untorn/internal/probe"
	"github.com/norpol/untorn/model"
)

const usage = `Untorn  •  Go slice collector regression checks

  untorn check -func NAME -slice NAME [-callback METHOD] [-asm LISTING] [-appends 5] [-json] FILE.go
  untorn model [-json] C N M D
  untorn probe [-json]

check assumes the named collector can be called by overlapping workers.
It builds the local package with go build -gcflags=-S unless given -asm.
model checks reslicing to N with initial capacity C and a replacement (M,D).
probe compiles a standalone fixture. Compiler checks require amd64.

Exit status   0 guarded or calculation complete   1 guard missing   2 inconclusive or error
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(diagnostics, usage)
		return 2
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprint(out, usage)
		return 0
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(diagnostics)
	asJSON := fs.Bool("json", false, "write machine-readable output")
	fs.Usage = func() {
		fmt.Fprint(diagnostics, usage)
		fs.PrintDefaults()
	}
	var function, slice, listing, callback string
	var appends int
	switch args[0] {
	case "check":
		fs.StringVar(&function, "func", "", "name of the collecting function or method")
		fs.StringVar(&slice, "slice", "", "name of the captured slice")
		fs.StringVar(&callback, "callback", "", "assume repeated concurrent calls by this callback method")
		fs.StringVar(&listing, "asm", "", "saved amd64 go build -gcflags=-S output")
		fs.IntVar(&appends, "appends", 5, "assumed append budget for the size comparison (2 to 256)")
	case "model", "probe":
	default:
		fmt.Fprint(diagnostics, usage)
		return 2
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	fail := func(err error) int {
		if *asJSON {
			_ = json.NewEncoder(out).Encode(map[string]string{"status": "inconclusive", "reason": err.Error()})
		} else {
			fmt.Fprintln(diagnostics, "untorn:", err)
		}
		return 2
	}
	emit := func(value any) error {
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		return e.Encode(value)
	}
	switch args[0] {
	case "probe":
		if fs.NArg() != 0 {
			return fail(errors.New("probe takes no positional arguments"))
		}
		p, err := probe.Run()
		if err != nil {
			return fail(err)
		}
		if *asJSON {
			err = emit(p)
		} else {
			_, err = fmt.Fprintf(out, "%s • amd64 • size fields only\nreslice %s   replace %s   append with room %s   append with growth %s\n", p.Compiler, p.Reslice, p.Replace, p.Fast, p.Growth)
		}
		if err != nil {
			return fail(err)
		}
	case "model":
		if fs.NArg() != 4 {
			return fail(errors.New("model expects C N M D"))
		}
		var v [4]int
		for i, s := range fs.Args() {
			n, err := strconv.Atoi(s)
			if err != nil {
				return fail(err)
			}
			v[i] = n
		}
		p, err := model.Guarded(v[0], v[1], v[2], v[3])
		if err != nil {
			return fail(err)
		}
		var cost *model.Comparison
		if p.C {
			c, err := model.Omission(model.Size{Cap: v[0]}, model.Size{Len: v[1], Cap: v[0]}, model.Size{Len: v[2], Cap: v[3]})
			if err != nil {
				return fail(err)
			}
			cost = &c
		}
		if *asJSON {
			err = emit(struct {
				Bounds  model.Bounds      `json:"invalid_possible"`
				Minimum *model.Comparison `json:"minimum_changes,omitempty"`
			}{p, cost})
		} else {
			_, err = fmt.Fprintf(out, "Can final length exceed capacity?\nA complete group %t    B partial group %t    C partial split %t\nD complete split    LC/LC %t    LC/CL %t    CL/LC %t    CL/CL %t\n", p.A, p.B, p.C, p.DLC_LC, p.DLC_CL, p.DCL_LC, p.DCL_CL)
			if cost != nil && err == nil {
				err = printCost(out, model.Size{Len: v[1], Cap: v[3]}, *cost)
			}
		}
		if err != nil {
			return fail(err)
		}
	case "check":
		if function == "" || slice == "" || fs.NArg() != 1 {
			return fail(errors.New("check needs -func, -slice and one Go source file"))
		}
		report, err := verify(fs.Arg(0), function, slice, callback, listing, appends)
		if err != nil {
			return fail(err)
		}
		if *asJSON {
			err = emit(report)
		} else {
			err = printReport(out, report)
		}
		if err != nil {
			return fail(err)
		}
		if report.Status == "unguarded" {
			return 1
		}
	}
	return 0
}

func verify(file, fn, slice, callback, asm string, appends int) (check.Report, error) {
	var zero check.Report
	data, err := os.ReadFile(file)
	if err != nil {
		return zero, err
	}
	site, err := check.Inspect(file, data, fn, slice, callback)
	if err != nil {
		return zero, err
	}
	if runtime.GOARCH != "amd64" {
		return zero, errors.New("collector checks require amd64")
	}
	if asm != "" {
		f, err := os.Open(asm)
		if err != nil {
			return zero, err
		}
		defer f.Close()
		return check.Check(site, f, appends)
	}
	// Use the package's own compilation. Never run the program under test.
	cmd := exec.Command("go", "build", "-buildvcs=false", "-mod=readonly", "-gcflags=-S", "-o", os.DevNull, ".")
	cmd.Dir = filepath.Dir(file)
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOARCH=amd64")
	// Generic-heavy packages can produce hundreds of megabytes of output.
	listing, err := os.CreateTemp("", "untorn-*.s")
	if err != nil {
		return zero, err
	}
	defer os.Remove(listing.Name())
	defer listing.Close()
	cmd.Stdout, cmd.Stderr = listing, listing
	buildErr := cmd.Run()
	if _, err := listing.Seek(0, io.SeekStart); err != nil {
		return zero, err
	}
	if buildErr != nil {
		hint, _ := io.ReadAll(io.LimitReader(listing, 1600))
		return zero, fmt.Errorf("build failed (%w), install dependencies first or pass -asm\n%s", buildErr, hint)
	}
	return check.Check(site, listing, appends)
}

func printCost(w io.Writer, s model.Size, c model.Comparison) error {
	_, err := fmt.Fprintf(w, "Conditional model (len=%d, cap=%d)    minimum writer changes %d with omission, %d restored\n", s.Len, s.Cap, c.Emitted.Changes, c.Restored.Changes)
	return err
}

func printReport(w io.Writer, r check.Report) error {
	s := r.Site
	if _, err := fmt.Fprintf(w, "%s:%d  %s.%s  %s  [%s]\nSize stores    with room %s    with growth %s\n", s.File, s.Line, s.Function, s.Slice, r.Status, s.Worker, r.Stores.Fast, r.Stores.Growth); err != nil {
		return err
	}
	if s.Guard != "" {
		_, err := fmt.Fprintf(w, "Shared mutex %s covers the selected append. Overlap excluded for this contract.\n", s.Guard)
		return err
	}
	if _, err := fmt.Fprintf(w, "With overlapping workers, two appends can publish the same length and lose a result.\n"); err != nil {
		return err
	}
	if r.Mixed != nil {
		return printCost(w, r.Mixed.Final, r.Mixed.Cost)
	}
	_, err := fmt.Fprintf(w, "No mixed-size example under this %d-append calibration.\n", r.Appends)
	return err
}
