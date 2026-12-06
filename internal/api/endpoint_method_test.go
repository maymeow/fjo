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

// TestJSONUsesEndpointMethod fails when Client.JSON or Client.NewRequest is
// called with a restated HTTP method (string literal or http.Method*) while
// the path comes from a registered Endpoint.Expand. The method belongs on the
// Endpoint; restating it at the call site drifted across phases (issues used
// "GET", repos/pulls used http.MethodGet, later packages used ep.Method).
func TestJSONUsesEndpointMethod(t *testing.T) {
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
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			violations = append(violations, findRestatedMethods(fset, path, fn)...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("HTTP method restated beside Endpoint.Expand:\n%s", strings.Join(violations, "\n"))
	}
}

func findRestatedMethods(fset *token.FileSet, path string, fn *ast.FuncDecl) []string {
	expanded := map[string]string{}
	var out []string

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok || id.Name == "_" {
					continue
				}
				var rhs ast.Expr
				switch {
				case len(node.Rhs) == len(node.Lhs):
					rhs = node.Rhs[i]
				case len(node.Rhs) == 1:
					rhs = node.Rhs[0]
				}
				if ep, ok := endpointExpandIn(rhs); ok {
					expanded[id.Name] = ep
				}
			}
		case *ast.CallExpr:
			name, ok := clientCallName(node)
			if !ok || len(node.Args) < 3 {
				return true
			}
			methodArg, pathArg := node.Args[1], node.Args[2]
			if methodFromEndpoint(methodArg) || !restatedHTTPMethod(methodArg) {
				return true
			}
			epName, ok := pathEndpoint(pathArg, expanded)
			if !ok {
				return true
			}
			p := fset.Position(node.Pos())
			out = append(out, fmt.Sprintf(
				"%s:%d: Client.%s restates the HTTP method; use %s.Method (Endpoint carries the method from endpoint())",
				filepath.Base(path), p.Line, name, epName))
		}
		return true
	})
	return out
}

func clientCallName(call *ast.CallExpr) (string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	switch sel.Sel.Name {
	case "JSON", "NewRequest":
		return sel.Sel.Name, true
	}
	return "", false
}

func pathEndpoint(pathArg ast.Expr, expanded map[string]string) (string, bool) {
	if ep, ok := endpointExpandIn(pathArg); ok {
		return ep, true
	}
	id, ok := pathArg.(*ast.Ident)
	if !ok {
		return "", false
	}
	ep, ok := expanded[id.Name]
	return ep, ok
}

func methodFromEndpoint(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Method"
}

func restatedHTTPMethod(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return false
		}
		s, err := strconv.Unquote(v.Value)
		if err != nil {
			return false
		}
		switch s {
		case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
			return true
		}
	case *ast.SelectorExpr:
		if v.Sel == nil || !strings.HasPrefix(v.Sel.Name, "Method") {
			return false
		}
		id, ok := v.X.(*ast.Ident)
		return ok && id.Name == "http"
	}
	return false
}

func endpointExpandIn(e ast.Expr) (string, bool) {
	var found string
	ast.Inspect(e, func(n ast.Node) bool {
		if found != "" || n == nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Expand" {
			return true
		}
		found = exprString(sel.X)
		return false
	})
	return found, found != ""
}

func exprString(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return exprString(v.X) + "." + v.Sel.Name
	default:
		return "endpoint"
	}
}

func TestEndpointMethodDetectorFlagsLiteral(t *testing.T) {
	src := `package p
func bad(c *Client) {
	_ = c.JSON(nil, "GET", epGetIssue.Expand("a", "b", "1"), nil, nil)
	_ = c.JSON(nil, http.MethodPost, epCreateIssue.Expand("a", "b"), nil, nil)
	path := epCreateUserRepo.Expand()
	_ = c.JSON(nil, http.MethodPost, path, nil, nil)
	_ = c.JSON(nil, epGetIssue.Method, epGetIssue.Expand("a", "b", "1"), nil, nil)
	_ = c.NewRequest(nil, http.MethodGet, next, nil)
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		got = append(got, findRestatedMethods(fset, "sample.go", fn)...)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 violations, got %d:\n%s", len(got), strings.Join(got, "\n"))
	}
	for _, v := range got {
		if !strings.Contains(v, "restates the HTTP method") {
			t.Fatalf("unexpected violation: %s", v)
		}
	}
}
