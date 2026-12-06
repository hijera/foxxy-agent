Feature: Session mode is restored when switching sessions
  The Mode the composer shows is session state, not client state: it is read
  back every time a session is opened. Leaving a session and coming back must
  show the Mode that session was left in, and two running sessions keep each
  their own Mode on every switch between them. A Mode the reader picks by hand
  outranks a read of the stored profile that is already in flight: the pick is
  what the composer keeps showing.

  Scenario: A hand-picked Mode survives leaving and reopening its session
    Then a hand-picked mode is restored after leaving and reopening its session

  Scenario: Two running sessions each keep their own Mode on every switch
    Then two running sessions each show their own mode on every switch

  Scenario: A Mode picked before the session's own arrives is kept
    Then a Mode picked before the session's own arrives is kept

  Scenario: A pick still in flight survives leaving and reopening its session
    Then a pick still in flight survives leaving and reopening its session

  Scenario: A settings snapshot newer than the mode write lands when it settles
    Then a settings snapshot newer than the mode write lands when it settles
