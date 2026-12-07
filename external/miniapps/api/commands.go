//go:build miniapps

package api

import "github.com/hijera/foxxycode-agent/internal/cmdprofile"

// CommandProfileByToolName finds a portable command declaration by its tool name.
func CommandProfileByToolName(profiles []cmdprofile.ProfileSpec, toolName string) (cmdprofile.ProfileSpec, bool) {
	for _, profile := range profiles {
		if profile.ToolName() == toolName {
			return profile, true
		}
	}
	return cmdprofile.ProfileSpec{}, false
}
