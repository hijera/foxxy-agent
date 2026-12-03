Feature: A browser follows the session goal over HTTP
  The web UI sets a goal with /goal, watches the supervisor work on it in the
  turn's stream, reads it back with the session, and pauses or clears it
  through the goal route.

  Scenario: A goal from /goal to its pause and its removal
    Given a FoxxyCode server whose supervisor finds the goal met on its second check
    When the browser sends "/goal ship the fix" as a streamed prompt
    Then the stream carries the goal kickoff and the goal updates
    And the goal route reports the goal complete after one continuation
    And the goal route names the checker "fake/model" at its default level "medium"
    And the session messages carry the goal and both goal turns
    When the browser sets the objective "write the docs" through the goal route
    And the browser pauses the goal through the goal route
    Then the goal route reports the goal "write the docs" as paused
    When the browser sends "/goal resume -m fake/model -r low" as a streamed prompt
    Then the original goal "write the docs" resumes with reasoning "low"
    When the browser clears the goal through the goal route
    Then the goal route reports no goal

  Scenario: A goal uses an attached picture and reference text on its kickoff
    Given a FoxxyCode server whose supervisor finds the goal met on its second check
    When the browser sends a goal with a picture and a reference file
    Then the stream carries the goal kickoff and the goal updates
    And the goal kickoff in the transcript carries the picture and reference text

  Scenario: A queued pause supersedes the check of an interrupted goal turn
    Given a FoxxyCode server that queues a pause during the check of a stopped goal turn
    When the browser sends "/goal ship the docs" as a streamed prompt
    Then the stream reports the worker interruption and that the queue could continue
    And the goal route reports the goal "ship the docs" as paused
