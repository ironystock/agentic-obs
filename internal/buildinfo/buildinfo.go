// Package buildinfo holds build-time version metadata injected via -ldflags.
package buildinfo

import (
	"fmt"
	"runtime"
)

// ProductTitle is the display name shared by MCP clients and discovery.
const ProductTitle = "agentic-obs — Your agent on the switcher"

// Populated at build time via ldflags:
//
//	-X github.com/ironystock/agentic-obs/v2/internal/buildinfo.Version=2.0.0
//	-X github.com/ironystock/agentic-obs/v2/internal/buildinfo.Commit=abc1234
//	-X github.com/ironystock/agentic-obs/v2/internal/buildinfo.Date=2026-12-22T00:00:00Z
var (
	AppName = "agentic-obs"
	Version = "2.0.0-dev"
	Commit  = "none"
	Date    = "unknown"
)

// Info captures structured build metadata.
type Info struct {
	AppName   string `json:"app_name"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	GoVersion string `json:"go_version"`
	Platform  string `json:"platform"`
}

// Get returns the current build metadata snapshot.
func Get() Info {
	return Info{
		AppName:   AppName,
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
}

// FullVersion formats a human-readable version string.
func FullVersion() string {
	if Commit == "none" || Commit == "" {
		return Version
	}
	return fmt.Sprintf("%s (commit: %s, built: %s)", Version, Commit, Date)
}
