package api

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// allowedUnusedOptionsFields lists "Type.Field" entries that may exist in
// internal/api without a CLI assignment. Every entry needs a comment with the
// reason (same pattern as cli.allowedDuplicates).
var allowedUnusedOptionsFields = map[string]bool{
	// none today — past offenders (RunNumber, PullSearch.Sort/Milestone,
	// CreateRepoOptions.Readme) were removed when unused
}

// TestAPIOptionsFieldsUsedByCLI fails when an exported field on an *Options or
// *Search struct in internal/api is never assigned from internal/cli.
// Speculative fields have landed more than once (Phase 3c unused PullSearch
// fields; PR #38 RunNumber; CreateRepoOptions.Readme never wired to a flag).
func TestAPIOptionsFieldsUsedByCLI(t *testing.T) {
	fields, err := optionsSearchFields(".")
	if err != nil {
		t.Fatal(err)
	}
	used, err := cliAssignedFields(filepath.Join("..", "cli"))
	if err != nil {
		t.Fatal(err)
	}
	var unused []string
	for key, typ := range fields {
		if allowedUnusedOptionsFields[key] {
			continue
		}
		field := key[strings.LastIndex(key, ".")+1:]
		if used[field] {
			continue
		}
		unused = append(unused, fmt.Sprintf("%s (%s) — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason", key, typ))
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Fatalf("unused API options/search fields:\n%s", strings.Join(unused, "\n"))
	}
}

func optionsSearchFields(dir string) (map[string]string, error) {
	fset := token.NewFileSet()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				// Client construction Options is wired from app/config, not CLI payloads.
				if ts.Name.Name == "Options" {
					continue
				}
				if !strings.HasSuffix(ts.Name.Name, "Options") && !strings.HasSuffix(ts.Name.Name, "Search") {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, field := range st.Fields.List {
					for _, name := range field.Names {
						if !name.IsExported() {
							continue
						}
						out[ts.Name.Name+"."+name.Name] = filepath.ToSlash(path)
					}
				}
			}
		}
		return nil
	})
	return out, err
}

func cliAssignedFields(dir string) (map[string]bool, error) {
	fset := token.NewFileSet()
	used := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.KeyValueExpr:
				if id, ok := v.Key.(*ast.Ident); ok && id.IsExported() {
					used[id.Name] = true
				}
			case *ast.SelectorExpr:
				if v.Sel != nil && v.Sel.IsExported() {
					used[v.Sel.Name] = true
				}
			case *ast.AssignStmt:
				for _, lhs := range v.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if ok && sel.Sel.IsExported() {
						used[sel.Sel.Name] = true
					}
				}
			}
			return true
		})
		return nil
	})
	return used, err
}

func TestOptionsUsedDetectorFlagsUnreadField(t *testing.T) {
	fields := map[string]string{"CreateRepoOptions.Readme": "repos.go"}
	used := map[string]bool{"Name": true, "Description": true}
	var unused []string
	for key := range fields {
		field := key[strings.LastIndex(key, ".")+1:]
		if used[field] || allowedUnusedOptionsFields[key] {
			continue
		}
		unused = append(unused, key)
	}
	if len(unused) != 1 || unused[0] != "CreateRepoOptions.Readme" {
		t.Fatalf("want CreateRepoOptions.Readme unused, got %v", unused)
	}
}
