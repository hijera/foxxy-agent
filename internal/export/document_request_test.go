package export

import (
	"strings"
	"testing"
	"time"
)

func TestBareTargetErrorListsEveryExportFormat(t *testing.T) {
	_, _, err := ResolveExportRequest(t.TempDir(), ExportRequest{Target: "report"}, time.Now())
	if err == nil || !strings.Contains(err.Error(), "pdf, docx") {
		t.Fatalf("ResolveExportRequest() error = %v, want pdf and docx in the supported list", err)
	}
}
