// Package termsanitize reports CLI output calls that write server-provided
// strings from internal/api without wrapping them in output.Sanitize or
// cmdutil.OneLine.
package termsanitize

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

const (
	apiPkgPath     = "github.com/maymeow/fjo/internal/api"
	outputPkgPath  = "github.com/maymeow/fjo/internal/output"
	cmdutilPkgPath = "github.com/maymeow/fjo/internal/cli/cmdutil"
)

func init() {
	register.Plugin("termsanitize", New)
}

// New is the golangci-lint module plugin constructor. The linter has no
// settings.
func New(any) (register.LinterPlugin, error) {
	return plugin{}, nil
}

type plugin struct{}

func (plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{Analyzer}, nil
}

func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

// Analyzer is the termsanitize analysis pass.
var Analyzer = &analysis.Analyzer{
	Name:     "termsanitize",
	Doc:      "forbids writing unsanitized internal/api strings to CLI output; wrap in cmdutil.OneLine or output.Sanitize, or pass them to cmdutil.ReportAction",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	ins, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok {
		return nil, nil
	}

	tainted := collectTaintedVars(pass, ins)

	ins.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(n ast.Node) {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return
		}
		args := outputArgs(pass, call)
		for _, arg := range args {
			checkExpr(pass, arg, tainted)
		}
	})
	return nil, nil
}

// binding is one assignment of rhs to the local lhs.
type binding struct {
	lhs *ast.Ident
	rhs ast.Expr
}

// collectBindings lists every `x = e`, `x := e`, `var x = e` and
// `for _, x := range e` in the package. A single right-hand side that feeds
// several variables (`v, err := c.Call()`) binds each of them to it.
func collectBindings(ins *inspector.Inspector) []binding {
	var out []binding
	pair := func(lhs []ast.Expr, rhs []ast.Expr) {
		for i, l := range lhs {
			id, ok := l.(*ast.Ident)
			if !ok || id.Name == "_" {
				continue
			}
			switch {
			case len(rhs) == len(lhs):
				out = append(out, binding{id, rhs[i]})
			case len(rhs) == 1:
				out = append(out, binding{id, rhs[0]})
			}
		}
	}
	ins.Preorder([]ast.Node{(*ast.AssignStmt)(nil), (*ast.ValueSpec)(nil), (*ast.RangeStmt)(nil)}, func(n ast.Node) {
		switch x := n.(type) {
		case *ast.AssignStmt:
			pair(x.Lhs, x.Rhs)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(x.Names))
			for i, name := range x.Names {
				lhs[i] = name
			}
			pair(lhs, x.Values)
		case *ast.RangeStmt:
			if x.Value != nil {
				pair([]ast.Expr{x.Value}, []ast.Expr{x.X})
			}
		}
	})
	return out
}

// collectTaintedVars records local string variables whose value can carry an
// unsanitized internal/api string. It is flow-insensitive: a variable that is
// tainted anywhere stays tainted everywhere, so wrap at the write site.
// Propagation runs to a fixpoint so copies through several locals are caught.
func collectTaintedVars(pass *analysis.Pass, ins *inspector.Inspector) map[types.Object]string {
	tainted := map[types.Object]string{}
	bindings := collectBindings(ins)
	for changed := true; changed; {
		changed = false
		for _, bd := range bindings {
			obj := pass.TypesInfo.ObjectOf(bd.lhs)
			if obj == nil || !isStringLike(obj.Type()) {
				continue
			}
			if _, already := tainted[obj]; already {
				continue
			}
			if hit, ok := findTaint(pass, bd.rhs, tainted); ok {
				tainted[obj] = hit.src
				changed = true
			}
		}
	}
	return tainted
}

// taintHit is the first unsanitized server string found in an expression.
// ident is set when the string came through a tainted local variable.
type taintHit struct {
	pos   token.Pos
	ident string
	src   string
}

// findTaint walks e and returns the first unsanitized server string that can
// reach its value. Assignments and write sites both use it so the two cannot
// disagree. It stops at sanitizer calls and at calls that cannot carry text
// (len, strings.Contains, ...).
func findTaint(pass *analysis.Pass, e ast.Expr, tainted map[types.Object]string) (taintHit, bool) {
	var hit taintHit
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch node := n.(type) {
		case *ast.CallExpr:
			if t := pass.TypesInfo.TypeOf(node); t != nil && !canCarryText(t) {
				return false
			}
			if src := apiCallSource(pass, node); src != "" {
				hit, found = taintHit{pos: node.Pos(), src: src}, true
				return false
			}
			if isSanitizerCall(pass, node) {
				return false
			}
		case *ast.SelectorExpr:
			if field := apiStringField(pass, node); field != "" {
				hit, found = taintHit{pos: node.Pos(), src: field}, true
				return false
			}
		case *ast.Ident:
			if obj := pass.TypesInfo.Uses[node]; obj != nil {
				if src, ok := tainted[obj]; ok {
					hit, found = taintHit{pos: node.Pos(), ident: node.Name, src: src}, true
					return false
				}
			}
		}
		return true
	})
	return hit, found
}

func outputArgs(pass *analysis.Pass, call *ast.CallExpr) []ast.Expr {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil {
		return nil
	}
	switch fn.Pkg().Path() {
	case "fmt":
		switch fn.Name() {
		case "Fprintf":
			if len(call.Args) > 2 {
				return call.Args[2:]
			}
		case "Fprint", "Fprintln":
			if len(call.Args) > 1 {
				return call.Args[1:]
			}
		}
	case "io":
		if fn.Name() == "WriteString" && len(call.Args) > 1 {
			return call.Args[1:]
		}
	case cmdutilPkgPath:
		// ReportAction applies OneLine before writing; trusted sanitizing sink.
		if fn.Name() == "ReportAction" {
			return nil
		}
	}
	return nil
}

func checkExpr(pass *analysis.Pass, e ast.Expr, tainted map[types.Object]string) {
	if e == nil {
		return
	}
	hit, ok := findTaint(pass, e, tainted)
	if !ok {
		return
	}
	if hit.ident != "" {
		pass.Reportf(hit.pos,
			"unsanitized server string %s (from %s) written to output; wrap in cmdutil.OneLine or output.Sanitize",
			hit.ident, hit.src)
		return
	}
	pass.Reportf(hit.pos,
		"unsanitized server string %s written to output; wrap in cmdutil.OneLine or output.Sanitize",
		hit.src)
}

func isSanitizerCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil {
		return false
	}
	switch fn.Pkg().Path() {
	case outputPkgPath:
		return fn.Name() == "Sanitize"
	case cmdutilPkgPath:
		return fn.Name() == "OneLine"
	}
	return false
}

func apiStringField(pass *analysis.Pass, sel *ast.SelectorExpr) string {
	selection, ok := pass.TypesInfo.Selections[sel]
	if !ok || selection.Kind() != types.FieldVal {
		return ""
	}
	fieldType := pass.TypesInfo.TypeOf(sel)
	if !isStringLike(fieldType) {
		return ""
	}
	recv := selection.Recv()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != apiPkgPath {
		return ""
	}
	return named.Obj().Name() + "." + sel.Sel.Name
}

func apiCallSource(pass *analysis.Pass, e ast.Expr) string {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return ""
	}
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != apiPkgPath {
		return ""
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return ""
	}
	recv := sig.Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Name() != "Client" {
		return ""
	}
	return "api.Client." + fn.Name()
}

func isStringLike(t types.Type) bool {
	if t == nil {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.String
	case *types.Slice:
		if b, ok := u.Elem().Underlying().(*types.Basic); ok {
			return b.Kind() == types.String
		}
	}
	return false
}

// canCarryText is true unless t is a non-string basic type. Pruning those
// (len, strings.Contains, …) avoids false positives; everything else is
// walked so wrappers like Stringer or fmt.Sprintf still expose api fields.
func canCarryText(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return !ok || b.Info()&types.IsString != 0
}
