package api

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestEndpointRegistryUsesStdlibMethods fails when endpoint() or
// endpointSince() is registered with a string literal method ("GET") instead
// of http.MethodGet. Phase 3d (pull_write) used the stdlib constants; the
// shared registry in endpoints.go and repos.go kept literals, so AGENTS.md's
// usestdlibvars rule never reached the place methods are actually defined.
func TestEndpointRegistryUsesStdlibMethods(t *testing.T) {
	fset := token.NewFileSet()
	var violations []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, lit := range literalMethodRegistrations(fset, file) {
			violations = append(violations, fmt.Sprintf(
				"%s:%d: %s(%q, ...); use http.Method%s (usestdlibvars does not see endpoint helpers)",
				filepath.Base(path), lit.line, lit.helper, lit.method, methodTitle(lit.method)))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("endpoint registry uses string literal HTTP methods:\n%s", strings.Join(violations, "\n"))
	}
}

type literalMethodReg struct {
	helper string
	method string
	line   int
}

func literalMethodRegistrations(fset *token.FileSet, file *ast.File) []literalMethodReg {
	var out []literalMethodReg
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name, methodArg, ok := endpointMethodArg(call)
		if !ok {
			return true
		}
		lit, ok := methodArg.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		method, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		out = append(out, literalMethodReg{
			helper: name,
			method: method,
			line:   fset.Position(call.Pos()).Line,
		})
		return true
	})
	return out
}

func endpointMethodArg(call *ast.CallExpr) (name string, method ast.Expr, ok bool) {
	id, ok := call.Fun.(*ast.Ident)
	if !ok {
		return "", nil, false
	}
	switch id.Name {
	case "endpoint":
		if len(call.Args) < 1 {
			return "", nil, false
		}
		return id.Name, call.Args[0], true
	case "endpointSince":
		if len(call.Args) < 2 {
			return "", nil, false
		}
		return id.Name, call.Args[1], true
	}
	return "", nil, false
}

func methodTitle(method string) string {
	if method == "" {
		return method
	}
	return strings.ToUpper(method[:1]) + strings.ToLower(method[1:])
}

func TestEndpointRegistryDetectorFlagsLiteral(t *testing.T) {
	src := `package p
var (
	good = endpoint(http.MethodGet, "/x")
	bad  = endpoint("GET", "/y")
	bad2 = endpointSince(17, "POST", "/z")
)
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := literalMethodRegistrations(fset, file)
	if len(got) != 2 {
		t.Fatalf("want 2 literal registrations, got %#v", got)
	}
	if got[0].helper != "endpoint" || got[0].method != "GET" || got[0].line != 4 {
		t.Fatalf("first hit: %#v", got[0])
	}
	if got[1].helper != "endpointSince" || got[1].method != "POST" || got[1].line != 5 {
		t.Fatalf("second hit: %#v", got[1])
	}
}
