package agent

import (
	"strings"
	"testing"
)

func TestExportUsageListsEveryExportFormat(t *testing.T) {
	if !strings.Contains(exportUsage, "jsonl|pdf|docx") {
		t.Fatalf("export usage omits formats: %s", exportUsage)
	}
}
