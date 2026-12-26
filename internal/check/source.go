// Package check verifies a named collector contract in one Go function.
package check

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"strconv"
)

// Site is a single, lexically identified append in a repeated worker.
// The caller supplies the input assumption that multiple workers can run.
type Site struct {
	File     string `json:"file"`
	Function string `json:"function"`
	Slice    string `json:"slice"`
	Line     int    `json:"line"`
	Worker   string `json:"worker"`
	Element  string `json:"element"`
	Guard    string `json:"guard,omitempty"`
}

// Inspect uses the parser's file-local bindings. Imported packages need
// not be available when checking an archived compiler listing.
func Inspect(filename string, src []byte, function, slice, callback string) (Site, error) {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, filename, src, 0)
	if err != nil {
		return Site{}, err
	}
	var fn *ast.FuncDecl
	for _, decl := range file.Decls {
		d, ok := decl.(*ast.FuncDecl)
		if !ok || d.Name.Name != function {
			continue
		}
		if fn != nil {
			return Site{}, fmt.Errorf("ambiguous function %q", function)
		}
		fn = d
	}
	if fn == nil || fn.Body == nil {
		return Site{}, fmt.Errorf("function %q not found", function)
	}
	site := Site{File: filepath.Base(filename), Function: function, Slice: slice}
	outer := outerVariables(fn.Body)
	obj := outer[slice]
	var typ ast.Expr
	if obj != nil {
		typ = obj.Decl.(*ast.ValueSpec).Type
	} else {
		// An empty literal starts with the same size pair as a nil slice.
		for _, stmt := range fn.Body.List {
			a, ok := stmt.(*ast.AssignStmt)
			if !ok || a.Tok != token.DEFINE || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
				continue
			}
			id, ok := a.Lhs[0].(*ast.Ident)
			lit, literal := a.Rhs[0].(*ast.CompositeLit)
			if ok && id.Name == slice && literal && len(lit.Elts) == 0 {
				obj, typ = id.Obj, lit.Type
			}
		}
	}
	if obj == nil {
		return Site{}, fmt.Errorf("expected var %s []T or %s := []T{} in the function body", slice, slice)
	}
	arr, ok := typ.(*ast.ArrayType)
	if !ok || arr.Len != nil {
		return Site{}, fmt.Errorf("%s must be a slice", slice)
	}
	// Only shapes with a known element size and pointer class are
	// supported by the sequential capacity calibration.
	switch elt := arr.Elt.(type) {
	case *ast.StarExpr:
		site.Element = "pointer"
	case *ast.Ident:
		if elt.Obj == nil && (elt.Name == "error" || elt.Name == "int" || elt.Name == "string") {
			site.Element = elt.Name
		} else if words := pointerWords(elt); words > 0 && words <= 4 {
			site.Element = fmt.Sprintf("pointers[%d]", words)
		}
	}
	if site.Element == "" {
		return Site{}, fmt.Errorf("unsupported element type for %s", slice)
	}

	var stack, parents []ast.Node
	var appendStmt *ast.AssignStmt
	var bad bool
	locks := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch n := node.(type) {
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if n == obj.Decl || !refers(l, obj) {
					continue
				}
				if appendStmt != nil || !unitAppend(n, obj) {
					bad = true
					continue
				}
				appendStmt = n
				parents = append([]ast.Node(nil), stack...)
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && refers(n.X, obj) {
				bad = true
			}
		case *ast.RangeStmt:
			if refers(n.Key, obj) || refers(n.Value, obj) {
				bad = true
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Lock", "Unlock", "TryLock", "RLock", "RUnlock":
					locks++
				}
			}
		}
		stack = append(stack, node)
		return true
	})
	if bad || appendStmt == nil {
		return Site{}, fmt.Errorf("expected one assignment of the form %s = append(%s, item) and no address escape", slice, slice)
	}
	site.Line = fs.PositionFor(appendStmt.Pos(), false).Line
	site.Worker = worker(parents, importName(file, "golang.org/x/sync/errgroup"), callback)
	if site.Worker == "" {
		return Site{}, fmt.Errorf("no supported repeated worker enclosing %s", slice)
	}
	block, ok := parents[len(parents)-1].(*ast.BlockStmt)
	if !ok {
		return Site{}, fmt.Errorf("append must be a statement in a block")
	}
	site.Guard = mutexAt(block, appendStmt, outer, importName(file, "sync"))
	if locks != 0 && (site.Guard == "" || locks != 2) {
		return Site{}, fmt.Errorf("unrecognized lock scope, check the selected append manually")
	}
	return site, nil
}

// pointerWords recognizes local structs made entirely of one-word GC
// references. Encoding size and pointer class avoids guessing padding.
func pointerWords(id *ast.Ident) int {
	if id.Obj == nil {
		return 0
	}
	t, ok := id.Obj.Decl.(*ast.TypeSpec)
	if !ok {
		return 0
	}
	str, ok := t.Type.(*ast.StructType)
	if !ok {
		return 0
	}
	n := 0
	for _, f := range str.Fields.List {
		switch f.Type.(type) {
		case *ast.StarExpr, *ast.ChanType:
			n += max(1, len(f.Names))
		default:
			return 0
		}
	}
	return n
}

func outerVariables(body *ast.BlockStmt) map[string]*ast.Object {
	out := make(map[string]*ast.Object)
	for _, s := range body.List {
		d, ok := s.(*ast.DeclStmt)
		if !ok {
			continue
		}
		g, ok := d.Decl.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			if len(v.Values) != 0 {
				continue
			}
			for _, name := range v.Names {
				out[name.Name] = name.Obj
			}
		}
	}
	return out
}

func importName(file *ast.File, pkg string) string {
	for _, imp := range file.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == pkg {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return path.Base(p)
		}
	}
	return ""
}

func refers(expr ast.Expr, obj *ast.Object) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && obj != nil && id.Obj == obj
}
func unitAppend(a *ast.AssignStmt, obj *ast.Object) bool {
	if a.Tok != token.ASSIGN || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return false
	}
	c, ok := a.Rhs[0].(*ast.CallExpr)
	if !ok || len(c.Args) != 2 || c.Ellipsis.IsValid() || !refers(c.Args[0], obj) {
		return false
	}
	f, ok := c.Fun.(*ast.Ident)
	return ok && f.Obj == nil && f.Name == "append"
}

// A repeated goroutine call must be inside a loop, not merely contain one.
// Nested synchronous callbacks can retain the outer worker's context.
func worker(nodes []ast.Node, errgroup, callback string) string {
	inLoop := false
	for i, n := range nodes {
		switch v := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			inLoop = true
		case *ast.FuncLit:
			if i < 2 {
				continue
			}
			call, ok := nodes[i-1].(*ast.CallExpr)
			if !ok {
				continue
			}
			if callback != "" {
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == callback && len(call.Args) == 1 && call.Args[0] == v {
					return "assumed callback " + callback
				}
				continue
			}
			if !inLoop {
				continue
			}
			if g, ok := nodes[i-2].(*ast.GoStmt); ok && g.Call == call && call.Fun == v {
				return "go"
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Go" || len(call.Args) != 1 || call.Args[0] != v {
				continue
			}
			group, ok := sel.X.(*ast.Ident)
			if !ok || group.Obj == nil {
				continue
			}
			init, ok := group.Obj.Decl.(*ast.AssignStmt)
			if !ok || len(init.Rhs) != 1 || len(init.Lhs) != 2 || !refers(init.Lhs[0], group.Obj) {
				continue
			}
			with, ok := init.Rhs[0].(*ast.CallExpr)
			if ok && packageMember(with.Fun, errgroup, "WithContext") {
				return "errgroup.Go"
			}
		}
	}
	return ""
}

func packageMember(e ast.Expr, pkg, name string) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != name {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && id.Obj == nil && id.Name == pkg
}

func mutexCall(stmt ast.Stmt, method string) *ast.Ident {
	var call *ast.CallExpr
	switch s := stmt.(type) {
	case *ast.ExprStmt:
		call, _ = s.X.(*ast.CallExpr)
	case *ast.DeferStmt:
		if method == "Unlock" {
			call = s.Call
		}
	}
	if call == nil || len(call.Args) != 0 {
		return nil
	}
	s, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != method {
		return nil
	}
	id, _ := s.X.(*ast.Ident)
	return id
}

func mutexAt(b *ast.BlockStmt, stmt ast.Stmt, outer map[string]*ast.Object, syncPkg string) string {
	for i, s := range b.List {
		if s != stmt || i < 1 {
			continue
		}
		var lock, unlock *ast.Ident
		if _, ok := b.List[i-1].(*ast.DeferStmt); ok && i >= 2 {
			lock = mutexCall(b.List[i-2], "Lock")
			unlock = mutexCall(b.List[i-1], "Unlock")
		} else if i+1 < len(b.List) {
			lock = mutexCall(b.List[i-1], "Lock")
			unlock = mutexCall(b.List[i+1], "Unlock")
		}
		if lock == nil || unlock == nil || lock.Obj == nil || lock.Obj != unlock.Obj || outer[lock.Name] != lock.Obj {
			return ""
		}
		if packageMember(lock.Obj.Decl.(*ast.ValueSpec).Type, syncPkg, "Mutex") {
			return lock.Name
		}
	}
	return ""
}
