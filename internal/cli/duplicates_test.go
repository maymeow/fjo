package cli

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// allowedDuplicates lists functions ("package.name") that may share a body
// with a function in another package because they must stay separate.
// Every entry needs a comment with the reason.
var allowedDuplicates = map[string]bool{}

func TestNoDuplicateFunctions(t *testing.T) {
	root := ".."
	fset := token.NewFileSet()
	bodies := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil {
				continue
			}
			name := file.Name.Name + "." + fn.Name.Name
			if allowedDuplicates[name] {
				continue
			}
			fingerprint, err := funcFingerprint(fn)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			bodies[fingerprint] = append(bodies[fingerprint], name+" ("+filepath.ToSlash(rel)+")")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, sites := range bodies {
		if len(sites) > 1 {
			sort.Strings(sites)
			t.Errorf("identical functions: %s\nmove the shared helper to internal/cli/cmdutil (commands) or internal/output (formatting), or add it to allowedDuplicates with a reason",
				strings.Join(sites, ", "))
		}
	}
}

// funcFingerprint returns a gofmt-printed signature and body with parameter,
// result and locally declared identifier names alpha-normalized so renaming
// local variables cannot hide a duplicated helper.
func funcFingerprint(fn *ast.FuncDecl) (string, error) {
	locals := map[string]string{}
	bind := func(id *ast.Ident) {
		if id == nil || id.Name == "_" {
			return
		}
		if _, ok := locals[id.Name]; !ok {
			locals[id.Name] = fmt.Sprintf("_v%d", len(locals))
		}
	}
	bindFields := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, field := range fl.List {
			for _, name := range field.Names {
				bind(name)
			}
		}
	}
	bindFields(fn.Type.Params)
	bindFields(fn.Type.Results)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						bind(id)
					}
				}
			}
		case *ast.ValueSpec:
			for _, name := range x.Names {
				bind(name)
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				if id, ok := x.Key.(*ast.Ident); ok {
					bind(id)
				}
				if id, ok := x.Value.(*ast.Ident); ok {
					bind(id)
				}
			}
		case *ast.FuncLit:
			bindFields(x.Type.Params)
			bindFields(x.Type.Results)
		}
		return true
	})

	var rewrite func(n ast.Node)
	rewrite = func(n ast.Node) {
		if n == nil {
			return
		}
		switch x := n.(type) {
		case *ast.SelectorExpr:
			rewrite(x.X)
			return
		case *ast.CompositeLit:
			rewrite(x.Type)
			// Syntactic only: named map types (type M map[K]V) and elided
			// inner literals ([]map[K]V{{k: v}}) are treated as structs.
			_, isMap := x.Type.(*ast.MapType)
			for _, elt := range x.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					rewrite(elt)
					continue
				}
				if isMap {
					rewrite(kv.Key)
				}
				rewrite(kv.Value)
			}
			return
		case *ast.Field:
			for _, name := range x.Names {
				if mapped, ok := locals[name.Name]; ok {
					name.Name = mapped
				}
			}
			rewrite(x.Type)
			return
		case *ast.Ident:
			if mapped, ok := locals[x.Name]; ok {
				x.Name = mapped
			}
			return
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			rewrite(child)
			return false
		})
	}
	rewrite(fn.Type)
	rewrite(fn.Body)

	var b bytes.Buffer
	if err := printer.Fprint(&b, token.NewFileSet(), fn.Type); err != nil {
		return "", err
	}
	if err := printer.Fprint(&b, token.NewFileSet(), fn.Body); err != nil {
		return "", err
	}
	return b.String(), nil
}

func TestFuncFingerprintNormalizesLocals(t *testing.T) {
	const src = `package p
func a(x int) int {
	val := x + 1
	return val
}
func b(y int) int {
	out := y + 1
	return out
}
func c(y int) int {
	out := y + 2
	return out
}
func d(k string) map[string]int {
	return map[string]int{k: 1}
}
func e(n string) map[string]int {
	return map[string]int{n: 1}
}
type T struct{ body string }
func f(body string) T {
	return T{body: body}
}
func g(x string) T {
	return T{body: x}
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	fp := func(i int) string {
		s, err := funcFingerprint(file.Decls[i].(*ast.FuncDecl))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if fp(0) != fp(1) {
		t.Fatalf("renamed locals should share a fingerprint:\n%s\nvs\n%s", fp(0), fp(1))
	}
	if fp(0) == fp(2) {
		t.Fatalf("different bodies must not share a fingerprint")
	}
	if fp(3) != fp(4) {
		t.Fatalf("renamed map-literal keys should share a fingerprint:\n%s\nvs\n%s", fp(3), fp(4))
	}
	if fp(6) != fp(7) {
		t.Fatalf("struct field keys must not be renamed:\n%s\nvs\n%s", fp(6), fp(7))
	}
}
