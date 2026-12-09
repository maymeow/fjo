package api

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestJSONUsesEndpointMethod fails when Client.JSON or Client.NewRequest is
// called with a path from Endpoint.Expand but the method is not that same
// endpoint's .Method. Restating the method (literals, http.Method*, or a
// different endpoint's Method) drifted across phases.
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
		t.Fatalf("HTTP method does not match Endpoint.Expand:\n%s", strings.Join(violations, "\n"))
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
			epName, ok := pathEndpoint(pathArg, expanded)
			if !ok || methodOf(methodArg, epName) {
				return true
			}
			p := fset.Position(node.Pos())
			out = append(out, fmt.Sprintf(
				"%s:%d: Client.%s method must be %s.Method (same endpoint as the Expand path)",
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
	var ep string
	ast.Inspect(pathArg, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && ep == "" {
			ep = expanded[id.Name]
		}
		return ep == ""
	})
	return ep, ep != ""
}

func methodOf(e ast.Expr, epName string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Method" && exprString(sel.X) == epName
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
	listPath := epListRuns.Expand("a", "b")
	_ = c.JSON(nil, http.MethodGet, listPath+"?limit=1", nil, nil)
	_ = c.JSON(nil, epGetIssue.Method, epDeleteIssue.Expand("a", "b", "1"), nil, nil)
	_ = c.JSON(nil, epGetIssue.Method, epGetIssue.Expand("a", "b", "1"), nil, nil)
	_ = c.JSON(nil, epListRuns.Method, listPath+"?limit=1", nil, nil)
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
	if len(got) != 5 {
		t.Fatalf("want 5 violations, got %d:\n%s", len(got), strings.Join(got, "\n"))
	}
	for _, v := range got {
		if !strings.Contains(v, "method must be") {
			t.Fatalf("unexpected violation: %s", v)
		}
	}
}
