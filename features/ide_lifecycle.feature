Feature: Stopping the IDE's own FoxxyCode process
  Scenario: Checking activity does not interrupt work
    Given the IDE owns a server with an active turn
    When the IDE checks for work before restarting
    Then the server reports busy and keeps serving
    When the turn finishes and the IDE checks again
    Then the server reports idle and keeps serving
    When the IDE closes its control pipe
    Then the server requests normal shutdown
