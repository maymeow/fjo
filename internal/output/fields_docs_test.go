package output

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestJSONFieldsDocumented fails when a selectable JSON field in output.*Fields
// is missing from its catalog paragraph in docs/commands.md. Repo and issue
// catalogs were listed in full; pull request, checks, release and run fields
// were only discoverable via bare `--json`, so scripting docs drifted as new
// schemas landed.
func TestJSONFieldsDocumented(t *testing.T) {
	docs, err := os.ReadFile(filepath.Join("..", "..", "docs", "commands.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(docs)
	catalogs := documentedJSONFieldCatalogs()
	var missing []string
	for _, c := range catalogs {
		section, ok := jsonFieldsSection(text, c.name)
		if !ok {
			missing = append(missing, c.name+" (missing <!-- json-fields:"+c.name+" --> catalog)")
			continue
		}
		for _, field := range missingFields(section, c.fields) {
			missing = append(missing, c.name+"."+field)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("JSON fields missing from docs/commands.md catalog (wrap each name in backticks under <!-- json-fields:Name -->):\n%s", strings.Join(missing, "\n"))
	}
}

func documentedJSONFieldCatalogs() []struct {
	name   string
	fields []string
} {
	return []struct {
		name   string
		fields []string
	}{
		{"RepositoryFields", RepositoryFields},
		{"IssueFields", IssueFields},
		{"PullRequestFields", PullRequestFields},
		{"CheckFields", CheckFields},
		{"ReleaseFields", ReleaseFields},
		{"RunFields", RunFields},
		{"RunViewFields", RunViewFields},
		{"JobFields", JobFields},
		{"ArtifactFields", ArtifactFields},
		{"OrgFields", OrgFields},
		{"OrgMemberFields", OrgMemberFields},
		{"TeamFields", TeamFields},
		{"CollaboratorPermissionFields", CollaboratorPermissionFields},
		{"SSHKeyFields", SSHKeyFields},
		{"DeployKeyFields", DeployKeyFields},
		{"SecretFields", SecretFields},
		{"VariableFields", VariableFields},
	}
}

func jsonFieldsSection(docs, catalog string) (string, bool) {
	marker := "<!-- json-fields:" + catalog + " -->"
	start := strings.Index(docs, marker)
	if start < 0 {
		return "", false
	}
	rest := docs[start+len(marker):]
	end := len(rest)
	for _, sep := range []string{"\n\n", "\n<!-- json-fields:", "\n### ", "\n## "} {
		if i := strings.Index(rest, sep); i >= 0 && i < end {
			end = i
		}
	}
	return rest[:end], true
}

func missingFields(text string, fields []string) []string {
	var missing []string
	for _, f := range fields {
		if !strings.Contains(text, "`"+f+"`") {
			missing = append(missing, f)
		}
	}
	return missing
}

func TestJSONFieldsDocumentedDetectorFlagsGap(t *testing.T) {
	docs := "<!-- json-fields:RunFields -->\nJSON fields: `number`, `title`.\n\nOther: `state`.\n\n## Next\n<!-- json-fields:IssueFields -->\nJSON fields: `state`.\n"
	section, ok := jsonFieldsSection(docs, "RunFields")
	if !ok {
		t.Fatal("expected RunFields section")
	}
	got := missingFields(section, []string{"number", "title", "state", "status"})
	if strings.Join(got, ",") != "state,status" {
		t.Fatalf("want [state status] isolated to RunFields catalog paragraph, got %v\nsection=%q", got, section)
	}
}

func TestJSONFieldsCatalogTableComplete(t *testing.T) {
	declared, err := declaredFieldsVars(".")
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, c := range documentedJSONFieldCatalogs() {
		covered[c.name] = true
	}
	var missing []string
	for _, name := range declared {
		if !covered[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("output.*Fields vars not covered by TestJSONFieldsDocumented:\n%s\nadd them to documentedJSONFieldCatalogs and docs/commands.md", strings.Join(missing, "\n"))
	}
}

func declaredFieldsVars(dir string) ([]string, error) {
	fset := token.NewFileSet()
	var names []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, name := range vs.Names {
					if strings.HasSuffix(name.Name, "Fields") {
						names = append(names, name.Name)
					}
				}
			}
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no *Fields vars found in %s", dir)
	}
	return names, nil
}
