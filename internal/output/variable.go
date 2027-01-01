package output

import "github.com/maymeow/fjo/internal/api"

// Variable is the normalized form of a repository Actions variable.
type Variable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// VariableFields lists the selectable fields for variable JSON output.
var VariableFields = []string{"name", "value"}

// NewVariable converts Forgejo's response to the stable JSON schema.
func NewVariable(v api.ActionVariable) Variable {
	return Variable{Name: v.Name, Value: v.Data}
}
