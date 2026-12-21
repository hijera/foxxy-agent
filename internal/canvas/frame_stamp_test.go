package canvas

import "testing"

func TestReportStampFollowsPageAndGeneration(t *testing.T) {
	ws, _ := workspace(t, "site/a.html", "site/b.html")
	f := Frame{Workspace: ws, Root: "site", Path: "site/a.html", Gen: 1}
	original := f.ReportStamp()
	f.X += 100
	if f.ReportStamp() != original {
		t.Fatal("drag invalidated the report")
	}
	for _, change := range []func(*Frame){
		func(p *Frame) { p.Gen++ },
		func(p *Frame) { p.Path = "site/b.html" },
		func(p *Frame) { p.Root = "" },
	} {
		other := f
		change(&other)
		if other.ReportStamp() == original {
			t.Fatalf("accepted stale report for %+v", other)
		}
	}
}
