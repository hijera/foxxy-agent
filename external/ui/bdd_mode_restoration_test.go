//go:build http && ui

package ui

import (
	"testing"

	"github.com/cucumber/godog"
)

// The session mode is state of the rendered composer, so each step runs the
// Vitest test that mounts the App against a stubbed API and reads its Mode
// chip.
func TestWebUIModeRestorationFeature(t *testing.T) {
	steps := []struct{ step, file, name string }{
		{`^a hand-picked mode is restored after leaving and reopening its session$`,
			"src/ui/App.sessionSelection.test.tsx",
			"a hand-picked mode is restored after leaving and reopening its session"},
		{`^two running sessions each show their own mode on every switch$`,
			"src/ui/App.sessionSelection.test.tsx",
			"two running sessions each show their own mode on every switch"},
		{`^a Mode picked before the session's own arrives is kept$`,
			"src/ui/App.sessionSelection.test.tsx",
			"a Mode picked before the session's own arrives is kept"},
		{`^a pick still in flight survives leaving and reopening its session$`,
			"src/ui/App.sessionSelection.test.tsx",
			"a pick still in flight survives leaving and reopening its session"},
		{`^a settings snapshot newer than the mode write lands when it settles$`,
			"src/ui/App.sessionSelection.test.tsx",
			"a settings snapshot newer than the mode write lands when it settles"},
	}
	suite := godog.TestSuite{
		Name: "web_ui_mode_restoration",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			for _, s := range steps {
				file, name := s.file, s.name
				sc.Step(s.step, func() error { return runVitestScenario(file, name) })
			}
		},
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"../../features/web_ui_mode_restoration.feature"},
			TestingT: t,
			Strict:   true,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("web UI mode restoration feature failed")
	}
}
