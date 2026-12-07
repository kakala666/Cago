//go:build linux

// (Cago) Tests for the inotify-based recursive watcher.

package watching

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// expectNoEvent fails if watcher reports path within a short while.
func expectNoEvent(t *testing.T, watcher RecursiveWatcher, path string) {
	t.Helper()
	deadline := time.After(300 * time.Millisecond)
	for {
		select {
		case got := <-watcher.Events():
			if got == path {
				t.Fatal("unexpected event for", path)
			}
		case err := <-watcher.Errors():
			t.Fatal("watcher error:", err)
		case <-deadline:
			return
		}
	}
}

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(time.Now().String()), 0600); err != nil {
		t.Fatal(err)
	}
}

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
}

func newWatcher(t *testing.T, root string, skip func(string) bool) RecursiveWatcher {
	t.Helper()
	watcher, err := NewRecursiveWatcherSkipping(root, skip)
	if err != nil {
		t.Fatal("unable to establish watch:", err)
	}
	t.Cleanup(func() { watcher.Terminate() })
	return watcher
}

func TestRecursiveWatcherSeesChangesDeepInAnExistingTree(t *testing.T) {
	root := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "a/b/c"))
	watcher := newWatcher(t, root, nil)

	mustWrite(t, filepath.Join(root, "a/b/c/file"))
	verifyWatchEvent(t, watcher, map[string]bool{"a/b/c/file": true})
}

func TestRecursiveWatcherFollowsNewlyCreatedDirectories(t *testing.T) {
	root := t.TempDir()
	watcher := newWatcher(t, root, nil)

	mustMkdirAll(t, filepath.Join(root, "x/y/z"))
	verifyWatchEvent(t, watcher, map[string]bool{"x": true})
	mustWrite(t, filepath.Join(root, "x/y/z/file"))
	verifyWatchEvent(t, watcher, map[string]bool{"x/y/z/file": true})
}

// stallBeforeWatching returns a skip function that holds the watcher just
// before it starts watching dir, until release is called or a second has
// passed, so that a test can act in that window if the watcher has already
// reported anything by then.
func stallBeforeWatching(dir string) (skip func(string) bool, release func()) {
	released := make(chan struct{})
	var once sync.Once
	skip = func(p string) bool {
		if p == dir {
			select {
			case <-released:
			case <-time.After(time.Second):
			}
		}
		return false
	}
	return skip, func() { once.Do(func() { close(released) }) }
}

// A new directory, or any directory under it, must not be reported before it
// is watched: whoever reacts to the report by writing in it (or by scanning
// it) would otherwise miss what happens before the watch is in place.
func TestRecursiveWatcherReportsANewDirectoryOnlyOnceItIsWatched(t *testing.T) {
	for name, tc := range map[string]struct{ create, stall, reported, file string }{
		"the new directory":              {"sub", "sub", "sub", "sub/file"},
		"a directory deep in a new tree": {"x/y/z", "x/y/z", "x", "x/y/z/file"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			skip, release := stallBeforeWatching(tc.stall)
			t.Cleanup(release)
			watcher := newWatcher(t, root, skip)

			mustMkdirAll(t, filepath.Join(root, tc.create))
			verifyWatchEvent(t, watcher, map[string]bool{tc.reported: true})
			mustWrite(t, filepath.Join(root, tc.file))
			release()
			verifyWatchEvent(t, watcher, map[string]bool{tc.file: true})
		})
	}
}

func TestRecursiveWatcherReportsEveryDirectoryOfATreeMovedIn(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	mustMkdirAll(t, filepath.Join(outside, "tree/sub/deeper"))
	watcher := newWatcher(t, root, nil)

	// A tree moved in may have changed while it was away, so every directory
	// of it must be rechecked, not only its top.
	if err := os.Rename(filepath.Join(outside, "tree"), filepath.Join(root, "tree")); err != nil {
		t.Fatal(err)
	}
	verifyWatchEvent(t, watcher, map[string]bool{"tree": true, "tree/sub": true, "tree/sub/deeper": true})

	mustWrite(t, filepath.Join(root, "tree/sub/deeper/file"))
	verifyWatchEvent(t, watcher, map[string]bool{"tree/sub/deeper/file": true})
}

func TestRecursiveWatcherForgetsATreeMovedOut(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "tree/sub"))
	watcher := newWatcher(t, root, nil)

	if err := os.Rename(filepath.Join(root, "tree"), filepath.Join(outside, "tree")); err != nil {
		t.Fatal(err)
	}
	verifyWatchEvent(t, watcher, map[string]bool{"tree": true})

	mustWrite(t, filepath.Join(outside, "tree/sub/file"))
	expectNoEvent(t, watcher, "tree/sub/file")
}

func TestRecursiveWatcherFollowsATreeRenamedInside(t *testing.T) {
	root := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "old/sub"))
	watcher := newWatcher(t, root, nil)

	if err := os.Rename(filepath.Join(root, "old"), filepath.Join(root, "new")); err != nil {
		t.Fatal(err)
	}
	verifyWatchEvent(t, watcher, map[string]bool{"old": true, "new": true, "new/sub": true})

	mustWrite(t, filepath.Join(root, "new/sub/file"))
	verifyWatchEvent(t, watcher, map[string]bool{"new/sub/file": true})
}

func TestRecursiveWatcherLeavesSkippedDirectoriesUnwatched(t *testing.T) {
	root := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "node_modules/pkg"))
	skip := func(path string) bool { return filepath.Base(path) == "node_modules" }
	watcher := newWatcher(t, root, skip)

	mustWrite(t, filepath.Join(root, "node_modules/pkg/file"))
	expectNoEvent(t, watcher, "node_modules/pkg/file")

	// A skipped directory created later is still reported itself, as its
	// parent's content, but not watched inside.
	mustMkdirAll(t, filepath.Join(root, "app/node_modules/pkg"))
	verifyWatchEvent(t, watcher, map[string]bool{"app": true})
	mustWrite(t, filepath.Join(root, "app/node_modules/pkg/file"))
	expectNoEvent(t, watcher, "app/node_modules/pkg/file")
}

func TestRecursiveWatcherReportsChangesToTheRootItself(t *testing.T) {
	root := t.TempDir()
	watcher := newWatcher(t, root, nil)

	if err := os.Chmod(root, 0750); err != nil {
		t.Fatal(err)
	}
	verifyWatchEvent(t, watcher, map[string]bool{"": true})
}

func TestRecursiveWatcherFailsWhenTheRootGoes(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	mustMkdirAll(t, root)
	watcher := newWatcher(t, root, nil)

	if err := os.Rename(root, filepath.Join(parent, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(maximumEventWaitTime)
	for {
		select {
		case <-watcher.Events():
		case err := <-watcher.Errors():
			if err == nil || err == ErrWatchTerminated {
				t.Fatal("expected a watch failure, got", err)
			}
			return
		case <-deadline:
			t.Fatal("no error after the root was moved away")
		}
	}
}

func TestRecursiveWatcherRefusesAMissingRoot(t *testing.T) {
	if _, err := NewRecursiveWatcherSkipping(filepath.Join(t.TempDir(), "missing"), nil); err == nil {
		t.Fatal("expected an error for a missing root")
	}
}
