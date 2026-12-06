// (Cago) Directories whose contents scans ignore need no watching.

package local

import (
	"github.com/mutagen-io/mutagen/pkg/filesystem/watching"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core/ignore"
)

// newRecursiveWatcher watches root, leaving out what scans ignore.
func newRecursiveWatcher(root string, ignorer ignore.Ignorer) (watching.RecursiveWatcher, error) {
	return watching.NewRecursiveWatcherSkipping(root, unwatchedDirectories(ignorer))
}

// unwatchedDirectories reports, for a directory's root-relative path, that a
// scan never looks inside it, following the same rules as the scan.
func unwatchedDirectories(ignorer ignore.Ignorer) func(string) bool {
	if ignorer == nil {
		return nil
	}
	return func(path string) bool {
		// Walk down from the root as the scan does: an ignored directory
		// masks what is under it unless something below may be unignored.
		masked := false
		for end := 0; end <= len(path); end++ {
			if end < len(path) && path[end] != '/' {
				continue
			}
			status, continueTraversal := ignorer.Ignore(path[:end], true)
			switch status {
			case ignore.IgnoreStatusIgnored:
				if !continueTraversal {
					return true
				}
				masked = true
			case ignore.IgnoreStatusUnignored:
				masked = false
			default:
				if masked && !continueTraversal {
					return true
				}
			}
		}
		return false
	}
}
