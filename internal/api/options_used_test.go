package api

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// allowedUnusedOptionsFields lists "Type.Field" entries that may exist in
// internal/api without a CLI assignment. Every entry needs a comment with the
// reason (same pattern as cli.allowedDuplicates).
var allowedUnusedOptionsFields = map[string]bool{
	// Assigned by `fjo ssh-key add` / `fjo repo deploy-key add` in the Phase 6c
	// command task; listed here until that change lands on this branch.
	"CreateKeyOptions.Title":    true,
	"CreateKeyOptions.Key":      true,
	"CreateKeyOptions.ReadOnly": true,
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
	used, err := cliAssignedAPIFields(filepath.Join("..", "cli"))
	if err != nil {
		t.Fatal(err)
	}
	unused := unusedOptionsFields(fields, used)
	if len(unused) > 0 {
		t.Fatalf("unused API options/search fields:\n%s", strings.Join(unused, "\n"))
	}
}

func unusedOptionsFields(fields map[string]string, used map[string]bool) []string {
	var unused []string
	for key, typ := range fields {
		if allowedUnusedOptionsFields[key] || used[key] {
			continue
		}
		unused = append(unused, fmt.Sprintf("%s (%s) — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason", key, typ))
	}
	sort.Strings(unused)
	return unused
}

func optionsSearchFields(dir string) (map[string]string, error) {
	fset := token.NewFileSet()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		if strings.Contains(filepath.ToSlash(path), "/testdata/") {
			return nil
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

// cliAssignedAPIFields records "Type.Field" keys assigned in packages under dir
// by type-checking each package with go/types (params, pointers, and nested
// flag bindings like &opts.payload.Name).
func cliAssignedAPIFields(dir string) (map[string]bool, error) {
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	used := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if base := filepath.Base(path); base == "testdata" || base == "vendor" {
			return filepath.SkipDir
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		var names []string
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			if ok, err := build.Default.MatchFile(path, e.Name()); err != nil || !ok {
				continue
			}
			names = append(names, filepath.Join(path, e.Name()))
		}
		if len(names) == 0 {
			return nil
		}
		return recordPackageAssignments(fset, imp, path, names, used)
	})
	return used, err
}

func recordPackageAssignments(fset *token.FileSet, imp types.Importer, dir string, files []string, used map[string]bool) error {
	var parsed []*ast.File
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		parsed = append(parsed, file)
	}

	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	conf := types.Config{Importer: imp}
	importPath, err := importPathForDir(dir)
	if err != nil {
		return err
	}
	if _, err := conf.Check(importPath, fset, parsed, info); err != nil {
		return fmt.Errorf("type-check %s: %w", importPath, err)
	}

	for _, file := range parsed {
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CompositeLit:
				recordTypedComposite(node, info, used)
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					recordTypedAssignedExpr(lhs, info, used)
				}
			case *ast.UnaryExpr:
				if node.Op == token.AND {
					recordTypedAssignedExpr(node.X, info, used)
				}
			}
			return true
		})
	}
	return nil
}

func recordTypedComposite(lit *ast.CompositeLit, info *types.Info, used map[string]bool) {
	tv, ok := info.Types[lit]
	if !ok {
		return
	}
	typName := apiOptionsTypeName(tv.Type)
	if typName == "" {
		return
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		id, ok := kv.Key.(*ast.Ident)
		if ok && id.IsExported() {
			used[typName+"."+id.Name] = true
		}
	}
}

func recordTypedAssignedExpr(e ast.Expr, info *types.Info, used map[string]bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel == nil || !sel.Sel.IsExported() {
		return
	}
	selection, ok := info.Selections[sel]
	if !ok || selection.Kind() != types.FieldVal {
		return
	}
	recv := selection.Recv()
	index := selection.Index()
	for _, i := range index[:len(index)-1] {
		if p, ok := recv.(*types.Pointer); ok {
			recv = p.Elem()
		}
		st, ok := recv.Underlying().(*types.Struct)
		if !ok || i < 0 || i >= st.NumFields() {
			return
		}
		recv = st.Field(i).Type()
	}
	typName := apiOptionsTypeName(recv)
	if typName == "" {
		return
	}
	used[typName+"."+sel.Sel.Name] = true
}

func apiOptionsTypeName(t types.Type) string {
	if t == nil {
		return ""
	}
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return ""
	}
	obj := named.Obj()
	if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "github.com/maymeow/fjo/internal/api" {
		return ""
	}
	name := obj.Name()
	if name == "Options" {
		return ""
	}
	if !strings.HasSuffix(name, "Options") && !strings.HasSuffix(name, "Search") {
		return ""
	}
	return name
}

func importPathForDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	root := abs
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return "", fmt.Errorf("go.mod not found above %s", dir)
		}
		root = parent
	}
	modData, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	modPath := ""
	for _, line := range strings.Split(string(modData), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			modPath = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			break
		}
	}
	if modPath == "" {
		return "", fmt.Errorf("module path missing in %s", filepath.Join(root, "go.mod"))
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return modPath, nil
	}
	return modPath + "/" + filepath.ToSlash(rel), nil
}

func TestOptionsUsedDetectorFlagsUnreadField(t *testing.T) {
	fields := map[string]string{
		"RepoSearch.Sort":              "types.go",
		"PullSearch.Draft":             "types.go",
		"PullSearch.Labels":            "types.go",
		"PullSearch.State":             "types.go",
		"CreateReleaseOptions.Name":    "types.go",
		"CreateReleaseOptions.TagName": "types.go",
		"CreateRepoOptions.Name":       "types.go",
		"CreateRepoOptions.Readme":     "types.go",
		"EditIssueOptions.Title":       "types.go",
		"EditIssueOptions.Body":        "types.go",
		"EditIssueOptions.State":       "types.go",
		"CreateIssueOptions.Title":     "types.go",
	}

	cliDir := filepath.Join("testdata", "optionsused", "cli")
	used, err := cliAssignedAPIFields(cliDir)
	if err != nil {
		t.Fatal(err)
	}

	unused := unusedOptionsFields(fields, used)
	want := []string{
		"CreateIssueOptions.Title (types.go) — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason",
		"CreateRepoOptions.Readme (types.go) — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason",
		"PullSearch.State (types.go) — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason",
	}
	if strings.Join(unused, "\n") != strings.Join(want, "\n") {
		t.Fatalf("unused:\n%s\nwant:\n%s\nused=%v", strings.Join(unused, "\n"), strings.Join(want, "\n"), used)
	}
	if !used["PullSearch.Draft"] {
		t.Fatalf("expected embedded wrap.Draft write to credit PullSearch.Draft; used=%v", used)
	}
}
