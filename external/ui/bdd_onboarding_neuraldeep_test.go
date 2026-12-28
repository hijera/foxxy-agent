//go:build http && ui

package ui

import (
	"regexp"
	"testing"

	"github.com/cucumber/godog"
)

func TestOnboardingNeuralDeepDomainFeature(t *testing.T) {
	suite := godog.TestSuite{
		Name: "onboarding_provider_picker",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			for _, name := range []string{
				"offers the NeuralDeep domain before credentials and uses it for models and save",
				"uses the selected NeuralDeep domain for hub sign in",
				"checks the provider through the selected proxy without saving",
				"reports an unreachable proxy without saving",
				"ignores a late connection test after the proxy changes",
				"replaces an automatic choice when the API changes",
				"prefers the preset chat model over the first catalog entry",
				"asks for a model when the catalog has no clear default",
				"isolates credentials and API addresses across provider cards",
				"requires a choice even for a single unrecognized model",
				"saves a manual model while a catalog request is pending",
				"keeps a successful check when Codex sign out fails",
				"loads the default OpenAI endpoint only on Refresh for a blank compatible URL",
				"still requires a choice while a proxy edit resets the catalog",
				"keeps a qualified reference across incompatible catalogs",
				"rejects a slash-only API address before probing or saving",
				"keeps image support for the selected model across a proxy edit",
				"highlights the actual recommended upstream model",
				"names the provider when checking a key from the environment",
				"finishes NeuralDeep sign in after a slow status read",
				"loads a saved compatible provider with a blank key only on Refresh",
				"blocks catalog requests for a login from another NeuralDeep hub",
				"clears the validation error when the model ID changes",
				"keeps other providers and models when setup runs again",
				"locks connection fields and cancels pending discovery while saving",
				"keeps a typed reference when saving after discovery finishes",
				"waits for the selected hub status before saving a keyless provider",
			} {
				sc.Step("^onboarding "+regexp.QuoteMeta(name)+"$", func() error {
					return runVitestScenario("src/ui/onboarding/ProviderPickerDialog.test.tsx", "ProviderPickerDialog "+name)
				})
			}
		},
		Options: &godog.Options{
			Format: "pretty",
			Paths: []string{
				"../../features/onboarding_neuraldeep_domain.feature",
				"../../features/onboarding_provider_proxy.feature",
			},
			TestingT: t, Strict: true,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("Provider onboarding feature failed")
	}
}
