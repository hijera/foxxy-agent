Feature: One configured model keeps onboarding closed
  The provider picker stays closed when any model has a configured provider.
  The status still reports missing credentials for the agent's default model.

  @http
  Scenario: Skipping setup survives a server restart in the same profile
    Given a foxxycode HTTP server with a fresh profile
    When I dismiss onboarding and restart the server
    Then the onboarding status reports a dismissal without creating a config file

  @http
  Scenario: Retyping a keyless openai provider to neuraldeep saves without reopening onboarding
    Given a foxxycode HTTP server whose config has a keyed neuraldeep agent provider and a keyless openai provider
    When I retype the openai provider to neuraldeep through the settings REST flow
    Then the save succeeds and the saved config holds the openai provider as neuraldeep
    And the onboarding status keeps the provider picker closed
    And the onboarding status lists "openai" among the providers without a key

  @http
  Scenario: The hub sign-in widget answers for the retyped row before it is saved
    Given a foxxycode HTTP server whose config has a keyed neuraldeep agent provider and a keyless openai provider
    When I ask the NeuralDeep sign-in status for the openai provider before saving
    Then the sign-in status reports the openai provider disconnected instead of a conflict

  @http
  Scenario: A key from the conventional environment variable counts
    Given OPENAI_API_KEY is set in the environment
    And a foxxycode HTTP server whose config has a keyed neuraldeep agent provider and a keyless openai provider
    When I retype the openai provider to neuraldeep through the settings REST flow
    Then the save succeeds and the saved config holds the openai provider as neuraldeep
    And the onboarding status lists no providers without a key

  @http
  Scenario: A configured alternative keeps the picker closed when the default provider lacks credentials
    Given the agent model is going to point at the openai provider
    And a foxxycode HTTP server whose config has a keyed neuraldeep agent provider and a keyless openai provider
    When I retype the openai provider to neuraldeep through the settings REST flow
    Then the save succeeds and the saved config holds the openai provider as neuraldeep
    And the onboarding status keeps the provider picker closed
    And the onboarding status reports missing agent credentials
