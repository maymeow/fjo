package api

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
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
	// none today — past offenders (RunNumber, PullSearch.Sort/Milestone,
	// CreateRepoOptions.Readme, IssueSearch.MentionedBy) were removed when unused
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

// cliAssignedAPIFields records "Type.Field" keys assigned in internal/cli via
// api.Type{Field: ...} composites, writes to locals typed as api.Type (including
// nested opts.payload.Field flag bindings), and copies of those locals.
func cliAssignedAPIFields(dir string) (map[string]bool, error) {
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
		recordCLIAssignments(file, used)
		return nil
	})
	return used, err
}

func recordCLIAssignments(file *ast.File, used map[string]bool) {
	// localStructFields[structName][field] = api type name (CreateReleaseOptions, …)
	localStructFields := map[string]map[string]string{}
	// locals[varName] = either "api:Type" or "local:StructName"
	locals := map[string]string{}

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
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			fields := map[string]string{}
			for _, field := range st.Fields.List {
				apiType, ok := apiTypeName(field.Type)
				if !ok {
					continue
				}
				for _, name := range field.Names {
					fields[name.Name] = apiType
				}
			}
			if len(fields) > 0 {
				localStructFields[ts.Name.Name] = fields
			}
		}
	}

	mark := func(typ, field string) {
		if typ != "" && field != "" {
			used[typ+"."+field] = true
		}
	}

	setLocal := func(name, kind string) {
		if name != "" && kind != "" {
			locals[name] = kind
		}
	}

	apiKind := func(typ string) string { return "api:" + typ }
	localKind := func(typ string) string { return "local:" + typ }

	resolveAPIType := func(e ast.Expr) string {
		switch v := e.(type) {
		case *ast.Ident:
			kind := locals[v.Name]
			switch {
			case strings.HasPrefix(kind, "api:"):
				return strings.TrimPrefix(kind, "api:")
			case strings.HasPrefix(kind, "local:"):
				return ""
			}
		case *ast.SelectorExpr:
			if apiType, ok := apiTypeName(v); ok {
				return apiType
			}
			base, ok := v.X.(*ast.Ident)
			if !ok {
				return ""
			}
			kind := locals[base.Name]
			if strings.HasPrefix(kind, "local:") {
				structName := strings.TrimPrefix(kind, "local:")
				return localStructFields[structName][v.Sel.Name]
			}
		case *ast.CompositeLit:
			if apiType, ok := apiTypeName(v.Type); ok {
				return apiType
			}
		}
		return ""
	}

	recordComposite := func(lit *ast.CompositeLit) {
		typ, ok := apiTypeName(lit.Type)
		if !ok {
			return
		}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if id, ok := kv.Key.(*ast.Ident); ok && id.IsExported() {
				mark(typ, id.Name)
			}
		}
	}

	recordAssignedSelector := func(sel *ast.SelectorExpr) {
		if !sel.Sel.IsExported() {
			return
		}
		if typ := resolveAPIType(sel.X); typ != "" {
			mark(typ, sel.Sel.Name)
		}
	}

	bindLocalFromTypeExpr := func(name string, typ ast.Expr) {
		if apiType, ok := apiTypeName(typ); ok {
			setLocal(name, apiKind(apiType))
			return
		}
		if id, ok := typ.(*ast.Ident); ok {
			if _, exists := localStructFields[id.Name]; exists {
				setLocal(name, localKind(id.Name))
			}
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.ValueSpec:
			for i, name := range node.Names {
				if node.Type != nil {
					bindLocalFromTypeExpr(name.Name, node.Type)
				}
				if i < len(node.Values) {
					rhs := node.Values[i]
					if lit, ok := rhs.(*ast.CompositeLit); ok {
						recordComposite(lit)
						bindLocalFromTypeExpr(name.Name, lit.Type)
					}
					if typ := resolveAPIType(rhs); typ != "" {
						setLocal(name.Name, apiKind(typ))
					}
					if id, ok := rhs.(*ast.Ident); ok {
						if kind := locals[id.Name]; kind != "" {
							setLocal(name.Name, kind)
						}
					}
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				var rhs ast.Expr
				switch {
				case len(node.Rhs) == len(node.Lhs):
					rhs = node.Rhs[i]
				case len(node.Rhs) == 1:
					rhs = node.Rhs[0]
				}
				if id, ok := lhs.(*ast.Ident); ok && rhs != nil {
					if lit, ok := rhs.(*ast.CompositeLit); ok {
						recordComposite(lit)
						bindLocalFromTypeExpr(id.Name, lit.Type)
					}
					if typ := resolveAPIType(rhs); typ != "" {
						setLocal(id.Name, apiKind(typ))
					}
					if rid, ok := rhs.(*ast.Ident); ok {
						if kind := locals[rid.Name]; kind != "" {
							setLocal(id.Name, kind)
						}
					}
					if sel, ok := rhs.(*ast.SelectorExpr); ok {
						if typ := resolveAPIType(sel); typ != "" {
							setLocal(id.Name, apiKind(typ))
						}
					}
				}
				if sel, ok := lhs.(*ast.SelectorExpr); ok {
					recordAssignedSelector(sel)
				}
			}
			for _, rhs := range node.Rhs {
				if lit, ok := rhs.(*ast.CompositeLit); ok {
					recordComposite(lit)
				}
			}
		case *ast.CompositeLit:
			recordComposite(node)
		case *ast.UnaryExpr:
			if node.Op != token.AND {
				return true
			}
			if sel, ok := node.X.(*ast.SelectorExpr); ok {
				recordAssignedSelector(sel)
			}
		}
		return true
	})
}

func apiTypeName(e ast.Expr) (string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel == nil {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "api" {
		return "", false
	}
	return sel.Sel.Name, true
}

func TestOptionsUsedDetectorFlagsUnreadField(t *testing.T) {
	apiDir := t.TempDir()
	apiSrc := `package api

type RepoSearch struct {
	Sort string
}

type PullSearch struct {
	Sort   string
	Labels []string
}

type CreateReleaseOptions struct {
	Name    string
	TagName string
}

type CreateRepoOptions struct {
	Name   string
	Readme bool
}
`
	if err := os.WriteFile(filepath.Join(apiDir, "types.go"), []byte(apiSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	fields, err := optionsSearchFields(apiDir)
	if err != nil {
		t.Fatal(err)
	}

	cliDir := t.TempDir()
	cliSrc := `package issue
import "github.com/maymeow/fjo/internal/api"

type createOptions struct {
	payload api.CreateReleaseOptions
}

func f() {
	_ = api.RepoSearch{Sort: "updated"}
	var search api.PullSearch
	s := search
	s.Labels = nil
	var opts createOptions
	_ = &opts.payload.Name
	payload := opts.payload
	payload.TagName = "v1"
	_ = api.CreateRepoOptions{Name: "x"}
}
`
	if err := os.WriteFile(filepath.Join(cliDir, "sample.go"), []byte(cliSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	used, err := cliAssignedAPIFields(cliDir)
	if err != nil {
		t.Fatal(err)
	}

	unused := unusedOptionsFields(fields, used)
	want := []string{
		"CreateRepoOptions.Readme (" + filepath.ToSlash(filepath.Join(apiDir, "types.go")) + ") — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason",
		"PullSearch.Sort (" + filepath.ToSlash(filepath.Join(apiDir, "types.go")) + ") — not assigned from internal/cli; wire a flag, move to BACKLOG, or add to allowedUnusedOptionsFields with a reason",
	}
	if strings.Join(unused, "\n") != strings.Join(want, "\n") {
		t.Fatalf("unused:\n%s\nwant:\n%s\nused=%v", strings.Join(unused, "\n"), strings.Join(want, "\n"), used)
	}
}
