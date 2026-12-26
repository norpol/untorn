package check

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// Stores records the two paths seen at a source location. The offsets are
// decimal PCs relative to the enclosing function in Go's -S output.
type Stores struct {
	Fast     string `json:"in_capacity"`
	Growth   string `json:"growth"`
	Branch   int    `json:"branch_pc"`
	Capacity int    `json:"capacity_pc"`
	Length   int    `json:"length_pc"`
}

type instruction struct {
	pc           int
	op, src, dst string
}

// Listing recognizes a deliberately narrow linux/amd64 compiler pattern.
// Unfamiliar instructions or ambiguous matches never supply a default mask.
func Listing(r io.Reader, s Site) (Stores, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 4<<20)
	match := false
	var code []instruction
	named := func(value string) bool {
		return strings.Contains(value, ".&"+s.Slice+"+") && strings.HasSuffix(value, "(SP)")
	}
	var atSiteCompare bool
	var selected bool
	where := fmt.Sprintf(":%d)", s.Line)
	for sc.Scan() {
		rawLine := sc.Bytes()
		if !match && !bytes.Contains(rawLine, []byte(" STEXT ")) {
			continue
		}
		line := string(rawLine)
		if symbol, _, ok := strings.Cut(line, " STEXT "); ok {
			match = strings.Contains(symbol, "."+s.Function+".func")
			atSiteCompare = false
			selected = false
			continue
		}
		if !match || (!strings.Contains(line, where) && !atSiteCompare && !strings.Contains(line, ".&"+s.Slice+"+")) {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 4 {
			continue
		}
		raw, file, ok := strings.Cut(fields[1], " (")
		addr := strings.Fields(raw)
		if !ok || len(addr) != 2 {
			continue
		}
		// Inlining can attribute a branch to sync.Mutex.Lock and a
		// closure spill to the callback declaration on the previous line.
		site := strings.HasSuffix(file, where) && filepath.Base(strings.TrimSuffix(file, where)) == s.File
		branch := atSiteCompare && fields[2] == "JCC"
		atSiteCompare = site && fields[2] == "CMPQ"
		if !site && !branch && !(selected && fields[2] == "MOVQ" && strings.Contains(fields[3], ".&"+s.Slice+"+")) {
			continue
		}
		if !selected && len(code) > 0 {
			return Stores{}, fmt.Errorf("more than one compiler function at %s:%d", s.File, s.Line)
		}
		selected = true
		pc, err := strconv.Atoi(addr[1])
		if err != nil {
			return Stores{}, fmt.Errorf("invalid compiler PC %q", addr[1])
		}
		src, dst, _ := strings.Cut(fields[3], ", ")
		code = append(code, instruction{pc, fields[2], src, dst})
	}
	if err := sc.Err(); err != nil {
		return Stores{}, err
	}
	fail := fmt.Errorf("unsupported or mismatched amd64 append listing for %s:%d (%s.%s)", s.File, s.Line, s.Function, s.Slice)
	grow, branch := -1, -1
	for i, ins := range code {
		if ins.op == "CALL" && ins.src == "runtime.growslice(SB)" {
			if grow >= 0 {
				return Stores{}, fail
			}
			grow = i
		}
		if ins.op == "JCC" {
			if branch >= 0 {
				return Stores{}, fail
			}
			branch = i
		}
	}
	if branch < 0 || grow <= branch {
		return Stores{}, fail
	}
	join, err := strconv.Atoi(code[branch].src)
	if err != nil || join <= code[grow].pc {
		return Stores{}, fail
	}
	// Match a captured local loaded from its named stack slot. The
	// reload after growslice can use a different physical register.
	var slot, base, slowBase string
	// A callback may load its capture directly from the closure,
	// then spill the address to a named slot only on the growth path.
	for _, ins := range code[branch+1 : grow] {
		if ins.op == "MOVQ" && named(ins.dst) {
			slot, base = ins.dst, ins.src
		}
	}
	var capRead, lenRead, increment, compared bool
	var capReg, lenReg string
	for _, ins := range code[:branch] {
		switch {
		case ins.op == "MOVQ" && named(ins.src):
			slot, base = ins.src, ins.dst
		case base != "" && ins.op == "MOVQ" && ins.src == "16("+base+")":
			capRead, capReg = true, ins.dst
		case base != "" && ins.op == "MOVQ" && ins.src == "8("+base+")":
			lenRead, lenReg = true, ins.dst
		case lenRead && ins.op == "INCQ" && ins.src == lenReg:
			increment = true
		case capRead && increment && ins.op == "CMPQ" && ins.src == capReg && ins.dst == lenReg:
			compared = true
		}
	}
	if !compared || base == "R11" {
		return Stores{}, fail
	}
	stores := Stores{Branch: code[branch].pc}
	for _, ins := range code[grow+1:] {
		// If another capacity store is visible at or beyond the
		// join, the fast path cannot be classified as length only.
		if ins.pc >= join && ins.dst == "16("+base+")" {
			return Stores{}, fail
		}
		if ins.pc > join || ins.op != "MOVQ" {
			continue
		}
		switch {
		case ins.src == slot:
			slowBase = ins.dst
		case slowBase != "" && slowBase != "R11" && ins.dst == "16("+slowBase+")" && ins.pc < join:
			if stores.Capacity != 0 {
				return Stores{}, fail
			}
			stores.Capacity = ins.pc
		case ins.pc == join && ins.dst == "8("+base+")" && ins.src == lenReg:
			stores.Length = ins.pc
		}
	}
	if stores.Capacity == 0 || stores.Length == 0 {
		return Stores{}, fail
	}
	stores.Fast = "L"
	stores.Growth = "CL"
	return stores, nil
}
