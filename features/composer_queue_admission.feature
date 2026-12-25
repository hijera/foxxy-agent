Feature: Queueing a message while the composer starts a turn
  The composer offers Stop while the IDE is still preparing the first request.

  Scenario: Two messages sent in quick succession
    Then an immediate follow-up reaches the queue once and only after the server accepts the first prompt
