package buildinfo

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGet(t *testing.T) {
	info := Get()
	assert.Equal(t, AppName, info.AppName)
	assert.NotEmpty(t, info.Version)
	assert.Equal(t, runtime.Version(), info.GoVersion)
	assert.Equal(t, runtime.GOOS+"/"+runtime.GOARCH, info.Platform)
}

func TestFullVersion(t *testing.T) {
	origVersion, origCommit, origDate := Version, Commit, Date
	t.Cleanup(func() {
		Version, Commit, Date = origVersion, origCommit, origDate
	})

	Version = "2.0.0"
	Commit = "none"
	Date = "unknown"
	assert.Equal(t, "2.0.0", FullVersion())

	Commit = "abc1234"
	Date = "2026-12-22T00:00:00Z"
	assert.Equal(t, "2.0.0 (commit: abc1234, built: 2026-12-22T00:00:00Z)", FullVersion())
}
