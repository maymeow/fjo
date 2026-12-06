package termsanitize_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/maymeow/fjo/tools/termsanitize"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), termsanitize.Analyzer, "github.com/maymeow/fjo/internal/cli/a")
}
