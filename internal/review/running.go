package review

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// maxRunningBytes bounds the record read from a lock file; a worktree path is at most 1 KiB.
const maxRunningBytes = 16 << 10

// Running is a review in progress, as its rvw process records it for other rvw processes.
type Running struct {
	// ID names the review in a command line. It stays the same across refreshes and is not secret.
	ID string `json:"id"`
	// URL holds the session token.
	URL string `json:"url"`
	// Worktree is the top level of the reviewed worktree.
	Worktree string    `json:"worktree"`
	Source   string    `json:"source"`
	Started  time.Time `json:"started"`
	// Build is the version of the rvw that serves the review. A client must be of the same one.
	Build string `json:"build"`
}

// RunningReviews returns the reviews in progress of worktree whose draft locks are in dir, the
// oldest first. A lock file that cannot be read hides no other review: its error comes with the reviews found.
// It takes no lock, so it never makes a starting review fail.
func RunningReviews(dir, worktree string) ([]Running, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list running reviews: %w", err)
	}
	var found []Running
	var unread error
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), lockSuffix) {
			continue
		}
		r, live, err := readRunning(filepath.Join(dir, e.Name()))
		if err != nil {
			unread = errors.Join(unread, fmt.Errorf("list running reviews: %w", err))
			continue
		}
		// A refresh holds the old and the new draft's lock for a moment, with one ID.
		same := func(x Running) bool { return x.ID == r.ID }
		if live && r.Worktree == worktree && !slices.ContainsFunc(found, same) {
			found = append(found, r)
		}
	}
	slices.SortFunc(found, func(a, b Running) int { return a.Started.Compare(b.Started) })
	return found, unread
}

// readRunning reads the record in the lock file at path. live is false when no process holds the
// lock, which is how a killed review leaves its record, and when the review has recorded nothing yet.
func readRunning(path string) (r Running, live bool, err error) {
	f, err := os.Open(path) //nolint:gosec // G304: path is a lock file listed in the draft directory
	if errors.Is(err, fs.ErrNotExist) {
		return Running{}, false, nil
	}
	if err != nil {
		return Running{}, false, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	r, ok := recorded(f)
	if !ok {
		return Running{}, false, nil
	}
	held, err := lockHeld(f)
	return r, held, err
}

// recorded reads the record in a lock file. It is false for a review that is still starting or
// has ended.
func recorded(f *os.File) (Running, bool) {
	data, err := io.ReadAll(io.NewSectionReader(f, 0, maxRunningBytes))
	if err != nil || len(data) == 0 {
		return Running{}, false
	}
	var r Running
	if err := json.Unmarshal(data, &r); err != nil {
		return Running{}, false
	}
	return r, true
}

// lockHeld reports whether any process holds f's lock. F_GETLK sees flock locks on macOS and takes
// none: taking one, even for a moment, could make a review that starts now find its draft locked.
func lockHeld(f *os.File) (bool, error) {
	probe := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: io.SeekStart}
	if err := syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &probe); err != nil {
		return false, fmt.Errorf("read the lock of %s: %w", f.Name(), err)
	}
	return probe.Type != syscall.F_UNLCK, nil
}
