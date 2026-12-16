Feature: A settings save rewrites only what the operator changed
  The settings screen reads the configuration as JSON (GET /foxxycode/config) and writes
  the whole document back (PUT /foxxycode/config). What it reads is the configuration as
  the loader resolved it and as the process runs it: ${FOXXYCODE_HOME} and ~ already stand
  for the directories they name, ${VAR} for what the environment supplied, every field
  of a provider or a model is spelled out, and foxxycode serve has filled in the relay's
  listen address. A save used to write all of that back as it came, so one click on
  Save turned ${FOXXYCODE_HOME}/memory into an absolute path, gave every list entry a zero
  for each field it never named and put a start-up default into the file.

  A save now keeps what the file says for every value the operator did not change: a
  spelling that still loads as the value being saved is written back as it was, quotes
  and flow lists included, in single values and in list entries alike, and a field or a
  section the file never had stays out of it. What the operator changed is written the
  way they changed it.

  "Did not change" is measured against what that browser read. The document it reads
  names the configuration it came from (its revision), so a browser that read the
  config before another one saved leaves the other save alone in every value it did not
  touch itself.

  A section the binary behind the server cannot run, the metrics exporter in a build
  without its tag, is left out of the form. It stays in the document the form reads and
  writes back, so a save keeps it in config.yaml as it was, its token included.

  Scenario: A save without changes leaves config.yaml as it was
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    When the settings screen saves the config without changing anything
    Then config.yaml is byte for byte what it was

  Scenario: A save writes the value the operator changed and keeps the rest as written
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    When the settings screen saves the config with "agent.max_turns" set to 42
    Then config.yaml is what it was with "max_turns: 40" written as "max_turns: 42"

  Scenario: A save does not undo what another browser saved after this one read the config
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    And a second browser has read the config
    When the settings screen saves the config with "agent.max_turns" set to 42
    And the second browser saves what it read with "agent.model" set to "spare/tiny"
    Then config.yaml carries both saves and is otherwise what it was

  Scenario: A save from a form that does not show metrics keeps it on disk
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    And the binary behind the server has no metrics support
    When the settings screen saves the config with "agent.max_turns" set to 42
    Then the settings form offers no "metrics" section
    And config.yaml is what it was with "max_turns: 40" written as "max_turns: 42"

  Scenario: A second save uses the merged configuration returned by the first save
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    And a second browser has read the config
    When the settings screen saves the config with "agent.max_turns" set to 42
    And the second browser saves what it read with "agent.model" set to "spare/tiny"
    And the second browser reverts its model using the save response without another read
    Then config.yaml is what it was with "max_turns: 40" written as "max_turns: 42"

  Scenario: Screenshot budgets are saved separately for each model
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    When the settings screen saves screenshot budgets of 4 and 0 for the two models
    Then reopening the settings shows screenshot budgets of 4 and 0 for the two models

  Scenario: A cleared budget is saved by removing the key so the legacy browser-wide limit applies again
    Given a foxxycode server whose config.yaml spells its paths with ${FOXXYCODE_HOME}, ${CWD}, ~ and ${VAR}
    When the settings screen saves screenshot budgets of 4 and 0 for the two models
    And the settings screen clears the screenshot budgets of the two models
    Then reopening the settings shows no screenshot budgets for the two models
