// store_test.go
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(StoreOpts{Root: t.TempDir()})
}

func TestSHA1PathTransform(t *testing.T) {
	pk := SHA1PathTransform("momsbestpicture")

	if len(pk.File) != 40 {
		t.Fatalf("file name length = %d, want 40", len(pk.File))
	}
	parts := strings.Split(pk.Dir, string(filepath.Separator))
	if len(parts) != 8 {
		t.Fatalf("dir depth = %d, want 8", len(parts))
	}
	if strings.Join(parts, "") != pk.File {
		t.Fatalf("dir parts %v do not add up to file %q", parts, pk.File)
	}
	if again := SHA1PathTransform("momsbestpicture"); again != pk {
		t.Fatal("transform is not deterministic")
	}
	if other := SHA1PathTransform("another"); other == pk {
		t.Fatal("different keys produced the same path")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	s := newTestStore(t)
	want := []byte("some jpg bytes")

	if s.Has("pic") {
		t.Fatal("Has() true before Write")
	}
	n, err := s.Write("pic", bytes.NewReader(want))
	if err != nil || n != int64(len(want)) {
		t.Fatalf("Write = (%d, %v)", n, err)
	}
	if !s.Has("pic") {
		t.Fatal("Has() false after Write")
	}

	size, r, err := s.Read("pic")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got, _ := io.ReadAll(r)
	if !bytes.Equal(got, want) || size != int64(len(want)) {
		t.Fatalf("Read = %q (size %d), want %q", got, size, want)
	}
}

func TestStoreDeletePrunesDirs(t *testing.T) {
	s := newTestStore(t)
	for i := 0; i < 5; i++ {
		key := fmt.Sprintf("key_%d", i)
		if _, err := s.Write(key, strings.NewReader("x")); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(key); err != nil {
			t.Fatal(err)
		}
		if s.Has(key) {
			t.Fatalf("%s still present after Delete", key)
		}
	}
	if err := s.Delete("never-existed"); err != nil {
		t.Fatalf("deleting a missing key should be a no-op, got %v", err)
	}
	entries, _ := os.ReadDir(s.Root)
	if len(entries) != 0 {
		t.Fatalf("root should be empty after deletes, has %d entries", len(entries))
	}
}

func TestStoreWriteFailureLeavesNoFile(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Write("bad", io.MultiReader(strings.NewReader("par"), errReader{}))
	if err == nil {
		t.Fatal("expected an error")
	}
	if s.Has("bad") {
		t.Fatal("a failed write must not leave a visible file")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }
