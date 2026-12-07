//go:build linux

// (Cago) Recursive watching on Linux with one inotify watch per directory, so
// that the Machine side of a synchronization reacts to changes instead of
// rescanning everything every polling interval.
//
// Paths are reported relative to the watch root, like the other recursive
// watchers. A directory that appears (created, or moved in from elsewhere) is
// watched and every directory in it is reported, since it may have changed
// while it was unwatched; one that is moved away stops being watched. If the
// kernel's queue overflows, ErrWatchInternalOverflow tells the endpoint to
// rescan everything.

package watching

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// RecursiveWatchingSupported indicates whether or not the current platform
// supports native recursive watching.
const RecursiveWatchingSupported = true

const (
	// inotifyRecursiveMask is what a directory is watched for.
	inotifyRecursiveMask = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_ATTRIB |
		unix.IN_CLOSE_WRITE | unix.IN_MOVED_FROM | unix.IN_MOVED_TO |
		unix.IN_DELETE_SELF | unix.IN_MOVE_SELF |
		unix.IN_ONLYDIR | unix.IN_DONT_FOLLOW | unix.IN_EXCL_UNLINK

	// inotifyReadBufferSize holds many events per read.
	inotifyReadBufferSize = 64 * 1024
)

// NewRecursiveWatcher creates a new recursive watcher for target.
func NewRecursiveWatcher(target string) (RecursiveWatcher, error) {
	return NewRecursiveWatcherSkipping(target, nil)
}

// NewRecursiveWatcherSkipping is NewRecursiveWatcher where skip reports, for
// a directory's watch-root-relative path, that nothing under it needs
// watching.
func NewRecursiveWatcherSkipping(target string, skip func(string) bool) (RecursiveWatcher, error) {
	target, err := filepath.EvalSymlinks(target)
	if err != nil {
		return nil, fmt.Errorf("unable to resolve symbolic links for watch target: %w", err)
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("unable to create inotify instance: %w", err)
	}
	// wake interrupts the reader when the watcher is terminated.
	var wake [2]int
	if err := unix.Pipe2(wake[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("unable to create wake pipe: %w", err)
	}
	w := &linuxRecursiveWatcher{
		fd:      fd,
		wake:    wake,
		root:    target,
		skip:    skip,
		paths:   make(map[int32]string),
		wds:     make(map[string]int32),
		pending: make(map[string]bool),
		signal:  make(chan struct{}, 1),
		stop:    make(chan struct{}),
		events:  make(chan string),
		errors:  make(chan error, 1),
	}
	if err := w.watchTree("", nil); err != nil {
		w.close()
		return nil, err
	}
	if _, ok := w.wds[""]; !ok {
		w.close()
		return nil, errors.New("watch target vanished")
	}
	w.done.Add(2)
	go func() {
		defer w.done.Done()
		w.fail(w.read())
	}()
	go func() {
		defer w.done.Done()
		w.forward()
	}()
	return w, nil
}

type linuxRecursiveWatcher struct {
	fd   int
	wake [2]int
	root string
	skip func(string) bool

	// paths maps a watch to its directory's root-relative path; wds is its
	// inverse. Only the reader goroutine touches them after construction.
	paths map[int32]string
	wds   map[string]int32

	// pending holds paths not yet forwarded, in order, without duplicates.
	mu      sync.Mutex
	queue   []string
	pending map[string]bool
	signal  chan struct{}

	stop      chan struct{}
	stopOnce  sync.Once
	closeOnce sync.Once
	done      sync.WaitGroup
	events    chan string
	errors    chan error
}

// watchTree watches the directory at rel and every directory under it that
// isn't skipped, adding the paths it watches to found if that is set. Each
// directory is watched before it is read, so nothing created in it later goes
// unseen.
func (w *linuxRecursiveWatcher) watchTree(rel string, found *[]string) error {
	if rel != "" && w.skip != nil && w.skip(rel) {
		return nil
	}
	abs := filepath.Join(w.root, rel)
	wd, err := unix.InotifyAddWatch(w.fd, abs, inotifyRecursiveMask)
	if err != nil {
		if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) {
			// Gone again, or not a directory: its parent reports that.
			return nil
		}
		if errors.Is(err, unix.ENOSPC) {
			return fmt.Errorf("out of inotify watches (fs.inotify.max_user_watches) at %q: %w", rel, err)
		}
		return fmt.Errorf("unable to watch %q: %w", rel, err)
	}
	w.forgetWatch(int32(wd))
	w.paths[int32(wd)] = rel
	w.wds[rel] = int32(wd)
	if found != nil {
		*found = append(*found, rel)
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if err := w.watchTree(path.Join(rel, entry.Name()), found); err != nil {
				return err
			}
		}
	}
	return nil
}

// forgetWatch drops what is known about wd.
func (w *linuxRecursiveWatcher) forgetWatch(wd int32) {
	if old, ok := w.paths[wd]; ok {
		delete(w.paths, wd)
		if w.wds[old] == wd {
			delete(w.wds, old)
		}
	}
}

// unwatchTree stops watching the directory at rel and everything under it.
func (w *linuxRecursiveWatcher) unwatchTree(rel string) {
	prefix := rel + "/"
	for p, wd := range w.wds {
		if p == rel || strings.HasPrefix(p, prefix) {
			_, _ = unix.InotifyRmWatch(w.fd, uint32(wd))
			delete(w.wds, p)
			delete(w.paths, wd)
		}
	}
}

// read handles the kernel's events until the watcher stops or fails.
func (w *linuxRecursiveWatcher) read() error {
	buffer := make([]byte, inotifyReadBufferSize)
	fds := []unix.PollFd{{Fd: int32(w.fd), Events: unix.POLLIN}, {Fd: int32(w.wake[0]), Events: unix.POLLIN}}
	for {
		if _, err := unix.Poll(fds, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return fmt.Errorf("unable to poll inotify: %w", err)
		}
		if fds[1].Revents != 0 {
			return ErrWatchTerminated
		}
		n, err := unix.Read(w.fd, buffer)
		if err != nil {
			if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
				continue
			}
			return fmt.Errorf("unable to read inotify events: %w", err)
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= n; {
			event := (*unix.InotifyEvent)(unsafe.Pointer(&buffer[offset]))
			nameBytes := buffer[offset+unix.SizeofInotifyEvent : offset+unix.SizeofInotifyEvent+int(event.Len)]
			name := strings.TrimRight(string(nameBytes), "\x00")
			offset += unix.SizeofInotifyEvent + int(event.Len)
			if err := w.handle(event.Wd, event.Mask, name); err != nil {
				return err
			}
		}
	}
}

// handle processes one event.
func (w *linuxRecursiveWatcher) handle(wd int32, mask uint32, name string) error {
	if mask&unix.IN_Q_OVERFLOW != 0 {
		return ErrWatchInternalOverflow
	}
	dir, known := w.paths[wd]
	if !known {
		// A watch already let go of.
		return nil
	}
	if mask&unix.IN_IGNORED != 0 {
		w.forgetWatch(wd)
		if dir == "" {
			return errors.New("watch root change")
		}
		return nil
	}
	if name == "" {
		if dir == "" && mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF) != 0 {
			return errors.New("watch root change")
		}
		// Anything else about a directory itself is reported as it.
		if mask&(unix.IN_DELETE_SELF|unix.IN_MOVE_SELF) == 0 {
			w.push(dir)
		}
		return nil
	}
	p := path.Join(dir, name)
	if mask&unix.IN_ISDIR != 0 && mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 {
		// A directory that appears is reported, with every directory in it,
		// only once all of them are watched: whoever reacts to the report
		// then sees, by watching or by scanning, everything written in them.
		var found []string
		if err := w.watchTree(p, &found); err != nil {
			return err
		}
		if len(found) == 0 || found[0] != p {
			// Skipped, or gone again: reported as its parent's content.
			w.push(p)
		}
		for _, f := range found {
			w.push(f)
		}
		return nil
	}
	w.push(p)
	if mask&(unix.IN_ISDIR|unix.IN_MOVED_FROM) == unix.IN_ISDIR|unix.IN_MOVED_FROM {
		w.unwatchTree(p)
	}
	return nil
}

// push queues a path for forwarding unless it is already waiting.
func (w *linuxRecursiveWatcher) push(p string) {
	w.mu.Lock()
	if !w.pending[p] {
		w.pending[p] = true
		w.queue = append(w.queue, p)
	}
	w.mu.Unlock()
	select {
	case w.signal <- struct{}{}:
	default:
	}
}

// forward hands queued paths to the consumer.
func (w *linuxRecursiveWatcher) forward() {
	for {
		select {
		case <-w.stop:
			return
		case <-w.signal:
		}
		for {
			w.mu.Lock()
			if len(w.queue) == 0 {
				w.mu.Unlock()
				break
			}
			p := w.queue[0]
			w.queue = w.queue[1:]
			delete(w.pending, p)
			w.mu.Unlock()
			select {
			case w.events <- p:
			case <-w.stop:
				return
			}
		}
	}
}

// fail reports why reading ended and stops forwarding.
func (w *linuxRecursiveWatcher) fail(err error) {
	if err != ErrWatchTerminated {
		w.errors <- err
	}
	w.stopOnce.Do(func() { close(w.stop) })
}

func (w *linuxRecursiveWatcher) close() {
	w.closeOnce.Do(func() {
		unix.Close(w.fd)
		unix.Close(w.wake[0])
		unix.Close(w.wake[1])
	})
}

// Events implements RecursiveWatcher.Events.
func (w *linuxRecursiveWatcher) Events() <-chan string {
	return w.events
}

// Errors implements RecursiveWatcher.Errors.
func (w *linuxRecursiveWatcher) Errors() <-chan error {
	return w.errors
}

// Terminate implements RecursiveWatcher.Terminate.
func (w *linuxRecursiveWatcher) Terminate() error {
	_, _ = unix.Write(w.wake[1], []byte{0})
	w.stopOnce.Do(func() { close(w.stop) })
	w.done.Wait()
	w.close()
	return nil
}
