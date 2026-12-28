package importer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrInsideRepo: the input must live outside any git working tree, so a data file cannot be
// committed by accident ("data out of git").
var ErrInsideRepo = errors.New("the input file is inside a git working tree")

// ErrNotRegular: the input must be a regular file (not a directory, a pipe or a device).
var ErrNotRegular = errors.New("the input is not a regular file")

// Open opens the input file for Run. It refuses a file that is inside a git working tree (a
// ".git" in the folder or in any parent; symbolic links are resolved first), that is not a regular
// file, or that is larger than maxBytes. The returned reader also fails with ErrInputTooLarge if
// the file grows past maxBytes while it is read.
//
// shortcut: the git check needs the ".git" folder to be visible. In the documented Docker command
// the file is mounted at a path with no ".git" above it, so the check cannot see the repository
// there: the protection is then the .gitignore of data/. Upgrade by checking the mount source.
func Open(path string, maxBytes int64) (io.ReadCloser, error) {
	abs, err := filepath.Abs(path)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return nil, fmt.Errorf("input file: %w", err)
	}
	if insideWorkTree(abs) {
		return nil, ErrInsideRepo
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, fmt.Errorf("input file: %w", err)
	}
	fi, err := f.Stat()
	switch {
	case err != nil:
		_ = f.Close()
		return nil, fmt.Errorf("input file: %w", err)
	case !fi.Mode().IsRegular():
		_ = f.Close()
		return nil, ErrNotRegular
	case fi.Size() > maxBytes:
		_ = f.Close()
		return nil, ErrInputTooLarge
	}
	return struct {
		io.Reader
		io.Closer
	}{&capReader{r: f, left: maxBytes}, f}, nil
}

func insideWorkTree(abs string) bool {
	for dir := filepath.Dir(abs); ; {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true // a folder, or a file in a git worktree
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// capReader fails with ErrInputTooLarge on the first byte past left.
type capReader struct {
	r    io.Reader
	left int64
}

func (c *capReader) Read(p []byte) (int, error) {
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return n, ErrInputTooLarge
	}
	return n, err
}
