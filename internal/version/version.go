// Package version holds build metadata set via `-ldflags "-X ..."`.
package version

var (
	// Version is the git tag, empty for untagged builds.
	Version = ""
	// Commit is the short git commit hash.
	Commit = "unknown"
)
