//go:build !linux

// (Cago) Platforms other than Linux watch everything under the target.

package watching

// NewRecursiveWatcherSkipping is NewRecursiveWatcher where skip reports, for
// a directory's watch-root-relative path, that nothing under it needs
// watching. Only the Linux watcher, which costs one watch per directory, makes
// use of it.
func NewRecursiveWatcherSkipping(target string, _ func(string) bool) (RecursiveWatcher, error) {
	return NewRecursiveWatcher(target)
}
