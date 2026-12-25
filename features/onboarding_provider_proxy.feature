Feature: Test a provider connection before saving it
  The onboarding picker checks the remote catalog using the current proxy.
  A configured local model alone cannot confirm that the provider is reachable.

  Scenario: Test the unsaved connection
    Then onboarding checks the provider through the selected proxy without saving

  Scenario: The backend answers HTTP 200 but the provider request fails
    Then onboarding reports an unreachable proxy without saving

  Scenario: Edit the proxy while a connection test is pending
    Then onboarding ignores a late connection test after the proxy changes
