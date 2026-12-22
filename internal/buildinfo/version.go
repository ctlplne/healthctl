// Package buildinfo identifies the running binary in newly created records.
// It must never re-label records restored from another build.
package buildinfo

import "strings"

const Version = "0.2.0"

// Supplied via -ldflags by packagers. Do not use an environment variable,
// a runtime setting or an image tag to identify the executing software.
var revision string

func AppVersion() string { return version(revision) }

func version(commit string) string {
	if len(commit) != 40 || strings.Trim(commit, "0123456789abcdef") != "" {
		return Version + "+unversioned"
	}
	return Version + "+git." + commit
}
