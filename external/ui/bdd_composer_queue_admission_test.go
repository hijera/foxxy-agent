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
			sc.Step(`^a later text message waits for the earlier attachment to reach the queue$`, func() error {
				return runVitestScenario("src/ui/App.stopQueue.test.tsx", "follow-ups before admission pending follow-ups retain submission order while files load")
			})
			sc.Step(`^both messages return to the original chat without changing the open chat$`, func() error {
				return runVitestScenario("src/ui/App.stopQueue.test.tsx", "follow-ups before admission a refused prompt and follow-up return to their own chat after navigation (413)")
			})
			sc.Step(`^both refusals restore the messages and files in order before newer text$`, func() error {
				return runVitestScenario("src/ui/App.stopQueue.test.tsx", "follow-ups before admission queue refusals keep A2 and A3 ahead of a newer draft")
			})
			sc.Step(`^the replacement chat ignores the old queue response$`, func() error {
				return runVitestScenario("src/ui/App.stopQueue.test.tsx", "follow-ups before admission a reused session ID discards old queue refusals (late=true)")
			})
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"../../features/composer_queue_admission.feature"}, TestingT: t, Strict: true},
	}
	if suite.Run() != 0 {
		t.Fatal("composer queue admission failed")
	}
}
