// store.go
package main

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const defaultRoot = "dfs_data"

// PathKey says where on disk a logical key lives.
type PathKey struct {
	Dir  string // nested directories, e.g., "6804d/c1d87/..."
	File string // the full hash, used as the file name
}

func (p PathKey) FullPath() string { return filepath.Join(p.Dir, p.File) }

// PathTransformFunc maps a user-facing key to a location on disk.
type PathTransformFunc func(key string) PathKey

// SHA1PathTransform hashes the key and splits the hex digest into 5-char
// directories. SHA-1 is used only to spread files over a directory tree,
// never for security.
func SHA1PathTransform(key string) PathKey {
	sum := sha1.Sum([]byte(key))
	h := hex.EncodeToString(sum[:])

	const block = 5
	parts := make([]string, len(h)/block)
	for i := range parts {
		parts[i] = h[i*block : (i+1)*block]
	}
	return PathKey{Dir: filepath.Join(parts...), File: h}
}

type StoreOpts struct {
	Root      string
	Transform PathTransformFunc
}

// Store is a tiny on-disk blob store: key -> bytes.
type Store struct {
	StoreOpts
}

func NewStore(opts StoreOpts) *Store {
	if opts.Transform == nil {
		opts.Transform = SHA1PathTransform
	}
	if opts.Root == "" {
		opts.Root = defaultRoot
	}
	return &Store{StoreOpts: opts}
}

// locate returns the absolute directory and file path for a key.
func (s *Store) locate(key string) (dir, file string) {
	pk := s.Transform(key)
	return filepath.Join(s.Root, pk.Dir), filepath.Join(s.Root, pk.FullPath())
}

func (s *Store) Has(key string) bool {
	_, file := s.locate(key)
	_, err := os.Stat(file)
	return err == nil
}

// Write streams r to disk under key and returns the number of bytes written.
// It writes to a temp file first and renames it, so readers never see a
// half-written file.
func (s *Store) Write(key string, r io.Reader) (n int64, err error) {
	dir, file := s.locate(key)
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	if n, err = io.Copy(tmp, r); err != nil {
		return n, fmt.Errorf("store: write %q: %w", key, err)
	}
	if err = tmp.Close(); err != nil {
		return n, err
	}
	if err = os.Rename(tmp.Name(), file); err != nil {
		return n, err
	}
	return n, nil
}

// Read opens the blob for key. The caller must Close the reader.
func (s *Store) Read(key string) (int64, io.ReadCloser, error) {
	_, file := s.locate(key)
	f, err := os.Open(file)
	if err != nil {
		return 0, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, nil, err
	}
	return fi.Size(), f, nil
}

// Delete removes the blob  and directories that become empty.
// Deleting a missing key is not an error (it keeps broadcasts idempotent).
func (s *Store) Delete(key string) error {
	_, file := s.locate(key)
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	root := filepath.Clean(s.Root)
	for dir := filepath.Dir(file); dir != root && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
		if err := os.Remove(dir); err != nil {
			break // directory not empty (or already gone): stop pruning
		}
	}
	return nil
}

// Clear removes everything under the root. Handy in tests.
func (s *Store) Clear() error { return os.RemoveAll(s.Root) }
