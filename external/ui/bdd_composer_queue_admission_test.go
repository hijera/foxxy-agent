//go:build http && ui

package ui

import (
	"testing"

	"github.com/cucumber/godog"
)

func TestComposerQueueAdmissionFeature(t *testing.T) {
	suite := godog.TestSuite{
		Name: "composer_queue_admission",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			sc.Step(`^an immediate follow-up reaches the queue once and only after the server accepts the first prompt$`, func() error {
				return runVitestScenario("src/ui/App.stopQueue.test.tsx", "an immediate follow-up waits for the local prompt (accepted=true)")
			})
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"../../features/composer_queue_admission.feature"}, TestingT: t, Strict: true},
	}
	if suite.Run() != 0 {
		t.Fatal("composer queue admission failed")
	}
}
