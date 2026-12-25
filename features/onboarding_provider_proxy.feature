Feature: Test a provider connection before saving it
  The onboarding picker checks the remote catalog using the current proxy.
  A configured local model alone cannot confirm that the provider is reachable.

  Scenario: Test the unsaved connection
    Then onboarding checks the provider through the selected proxy without saving

  Scenario: The backend answers HTTP 200 but the provider request fails
    Then onboarding reports an unreachable proxy without saving

  Scenario: Edit the proxy while a connection test is pending
    Then onboarding ignores a late connection test after the proxy changes

  Scenario: Changing the server after a successful test
    Then onboarding replaces an automatic choice when the API changes

  Scenario: A catalog with several kinds of model
    Then onboarding prefers the preset chat model over the first catalog entry

  Scenario: The preset is missing from a mixed catalog
    Then onboarding asks for a model when the catalog has no clear default

  Scenario: Switching from a custom endpoint to OpenAI
    Then onboarding isolates credentials and API addresses across provider cards

  Scenario: A catalog with just one embedding model
    Then onboarding requires a choice even for a single unrecognized model

  Scenario: A slow model list and a known chat model ID
    Then onboarding saves a manual model while a catalog request is pending

  Scenario: A failed attempt to disconnect Codex
    Then onboarding keeps a successful check when Codex sign out fails

  Scenario: Use the OpenAI URL by leaving the compatible endpoint blank
    Then onboarding loads the default OpenAI endpoint only on Refresh for a blank compatible URL

  Scenario: Edit the proxy after a catalog without the recommended model
    Then onboarding still requires a choice while a proxy edit resets the catalog

  Scenario: Keep an explicit model when the second server uses a matching namespace
    Then onboarding keeps a qualified reference across incompatible catalogs
