//go:build upstreamdeps && cli && gateway

package main

// Keep the packages tested by scripts/upstream_imports.py visible to go mod
// tidy even before the console starts using the image helpers.
import (
	_ "github.com/EvilFreelancer/coddy-agent/external/cli/markup"
	_ "github.com/EvilFreelancer/coddy-agent/external/cli/tui"
	_ "github.com/EvilFreelancer/coddy-agent/external/cli/xutil"
	_ "github.com/EvilFreelancer/coddy-agent/external/gateway/replyquote"
)
