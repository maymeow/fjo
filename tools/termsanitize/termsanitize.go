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
	Doc:      "forbids writing unsanitized internal/api strings to CLI output; wrap in cmdutil.OneLine or output.Sanitize",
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

// collectTaintedVars records local string variables whose value can carry an
// unsanitized internal/api string (method result, string field, or another
// tainted local). Propagation runs to a fixpoint so one-hop copies are caught.
func collectTaintedVars(pass *analysis.Pass, ins *inspector.Inspector) map[types.Object]string {
	tainted := map[types.Object]string{}
	var assigns []*ast.AssignStmt
	ins.Preorder([]ast.Node{(*ast.AssignStmt)(nil)}, func(n ast.Node) {
		as, ok := n.(*ast.AssignStmt)
		if ok {
			assigns = append(assigns, as)
		}
	})

	for changed := true; changed; {
		changed = false
		for _, as := range assigns {
			for i, lhs := range as.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok || id.Name == "_" {
					continue
				}
				obj := pass.TypesInfo.ObjectOf(id)
				if obj == nil || !isStringLike(obj.Type()) {
					continue
				}
				if _, already := tainted[obj]; already {
					continue
				}
				var rhs ast.Expr
				if len(as.Rhs) == len(as.Lhs) {
					rhs = as.Rhs[i]
				} else if len(as.Rhs) == 1 {
					rhs = as.Rhs[0]
				}
				if rhs == nil || containsSanitizer(pass, rhs) {
					continue
				}
				if src := taintSource(pass, rhs, tainted); src != "" {
					tainted[obj] = src
					changed = true
				}
			}
		}
	}
	return tainted
}

func taintSource(pass *analysis.Pass, e ast.Expr, tainted map[types.Object]string) string {
	if src := apiCallSource(pass, e); src != "" {
		return src
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		return apiStringField(pass, x)
	case *ast.Ident:
		if obj := pass.TypesInfo.Uses[x]; obj != nil {
			return tainted[obj]
		}
	case *ast.CallExpr:
		// Opaque calls may sanitize; only transparent string builders
		// (fmt.Sprint*) propagate taint from their arguments.
		if !isTransparentStringCall(pass, x) {
			return ""
		}
		for _, arg := range x.Args {
			if src := taintSource(pass, arg, tainted); src != "" {
				return src
			}
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			if src := taintSource(pass, x.X, tainted); src != "" {
				return src
			}
			return taintSource(pass, x.Y, tainted)
		}
	}
	return ""
}

func isTransparentStringCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
		return false
	}
	switch fn.Name() {
	case "Sprint", "Sprintf", "Sprintln":
		return true
	}
	return false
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
	}
	return nil
}

func checkExpr(pass *analysis.Pass, e ast.Expr, tainted map[types.Object]string) {
	if e == nil {
		return
	}
	ast.Inspect(e, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		switch node := n.(type) {
		case *ast.CallExpr:
			if isSanitizerCall(pass, node) {
				return false
			}
			if t := pass.TypesInfo.TypeOf(node); t != nil && !canCarryText(t) {
				return false
			}
		case *ast.SelectorExpr:
			if field := apiStringField(pass, node); field != "" {
				pass.Reportf(node.Pos(),
					"unsanitized server string %s written to output; wrap in cmdutil.OneLine or output.Sanitize",
					field)
				return false
			}
		case *ast.Ident:
			if obj := pass.TypesInfo.Uses[node]; obj != nil {
				if src, ok := tainted[obj]; ok {
					pass.Reportf(node.Pos(),
						"unsanitized server string %s (from %s) written to output; wrap in cmdutil.OneLine or output.Sanitize",
						node.Name, src)
					return false
				}
			}
		}
		return true
	})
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

func containsSanitizer(pass *analysis.Pass, e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok && isSanitizerCall(pass, call) {
			found = true
			return false
		}
		return true
	})
	return found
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
