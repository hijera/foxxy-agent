Feature: Queueing a message while the composer starts a turn
  The composer offers Stop while the IDE is still preparing the first request.

  Scenario: Two messages sent in quick succession
    Then an immediate follow-up reaches the queue once and only after the server accepts the first prompt

  Scenario: The first follow-up includes an attachment
    Then a later text message waits for the earlier attachment to reach the queue

  Scenario: The first request is refused while another chat is open
    Then both messages return to the original chat without changing the open chat
