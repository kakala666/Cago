// (Cago) Tests for which directories go unwatched.

package local

import (
	"testing"

	"github.com/mutagen-io/mutagen/pkg/synchronization/core/ignore"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core/ignore/mutagen"
)

func TestUnwatchedFollowsTheIgnoreRules(t *testing.T) {
	ignorer, err := mutagen.NewIgnorer([]string{"node_modules", "build", "!build/keep"})
	if err != nil {
		t.Fatal(err)
	}
	unwatched := unwatchedDirectories(ignorer)
	for path, want := range map[string]bool{
		"src":                  false,
		"src/app":              false,
		"node_modules":         true,
		"app/node_modules":     true,
		"node_modules/pkg/lib": true,
		// Scans never descend into an ignored directory, so nothing under
		// it can be unignored.
		"build":      true,
		"build/keep": true,
	} {
		if got := unwatched(path); got != want {
			t.Errorf("unwatched(%q) = %v, want %v", path, got, want)
		}
	}
}

// traversingIgnorer ignores vendor but keeps looking inside it, as
// Docker-style ignores can, and unignores vendor/keep.
type traversingIgnorer struct{}

func (traversingIgnorer) Ignore(path string, _ bool) (ignore.IgnoreStatus, bool) {
	switch path {
	case "vendor":
		return ignore.IgnoreStatusIgnored, true
	case "vendor/keep":
		return ignore.IgnoreStatusUnignored, false
	}
	return ignore.IgnoreStatusNominal, false
}

func TestUnwatchedWatchesWhatAnIgnoredDirectoryMayUnignore(t *testing.T) {
	unwatched := unwatchedDirectories(traversingIgnorer{})
	for path, want := range map[string]bool{
		"vendor":          false,
		"vendor/other":    true,
		"vendor/keep":     false,
		"vendor/keep/sub": false,
	} {
		if got := unwatched(path); got != want {
			t.Errorf("unwatched(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestUnwatchedWithoutAnIgnorerWatchesEverything(t *testing.T) {
	if unwatchedDirectories(nil) != nil {
		t.Fatal("expected no skipping without an ignorer")
	}
}
