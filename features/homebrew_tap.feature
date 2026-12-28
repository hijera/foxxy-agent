Feature: FoxxyCode installs from a configured Homebrew tap
  Each release renders a cask from its two macOS archives. When the publisher
  configures a tap, the release job uploads the archives before committing
  the cask to that tap. Users install by name and follow releases with
  `brew upgrade`.

  Scenario: A release renders the cask of its own macOS archives
    Given the macOS archives of release "1.3.14"
    When the Homebrew cask is rendered for release "1.3.14"
    Then the cask "foxxycode" is at version "1.3.14"
    And on "arm" it downloads "foxxycode_1.3.14_darwin_arm64.tar.gz" with that archive's checksum
    And on "intel" it downloads "foxxycode_1.3.14_darwin_amd64.tar.gz" with that archive's checksum
    And it installs the binary, the man page and the bash and zsh completions
    And it lifts the quarantine from the installed binary
    And it uses no stanza current Homebrew deprecates

  Scenario: A release publishes its cask to the tap
    Given a Homebrew tap whose cask is at release "1.3.13"
    And the macOS archives of release "1.3.14"
    And the Homebrew cask is rendered for release "1.3.14"
    When release "1.3.14" publishes its cask to the tap
    Then the cask in the tap is the one rendered for release "1.3.14"
    And the newest commit of the tap names release "1.3.14"
