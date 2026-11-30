// Package version exposes the identity compiled into this executable. Release
// scripts set Tag and Commit with go build -ldflags -X; no runtime config,
// network lookup, or adjacent version file can change the displayed release.
package version

import (
	"fmt"
	"runtime/debug"
)

var (
	Tag    = "dev"
	Commit = ""
)

type buildIdentity struct {
	revision string
	modified bool
}

var built = readIdentity()

func readIdentity() buildIdentity {
	var identity buildIdentity
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				identity.revision = setting.Value
			case "vcs.modified":
				identity.modified = setting.Value == "true"
			}
		}
	}
	return identity
}

func revision(commit string, identity buildIdentity) string {
	if commit != "" {
		return commit
	}
	if identity.revision != "" {
		return identity.revision
	}
	return "unknown"
}

func label(tag, commit string, identity buildIdentity) string {
	if tag != "" && tag != "dev" {
		return tag
	}
	value := "dev"
	if rev := revision(commit, identity); rev != "unknown" {
		value += "-" + rev[:min(6, len(rev))]
	}
	if identity.modified {
		value += "-dirty"
	}
	return value
}

// Label is the exact release tag, or an explicitly marked development build.
func Label() string { return label(Tag, Commit, built) }

// Revision is the complete source commit when recorded by the linker or Go.
func Revision() string { return revision(Commit, built) }

// Summary omits the application name so the CLI and desktop can share it.
func Summary() string { return fmt.Sprintf("%s (commit %s)", Label(), Revision()) }
