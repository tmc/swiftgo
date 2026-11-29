package swiftgo

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestWithCompanionImageEmptyPath(t *testing.T) {
	_, err := Open("/nonexistent/primary.dylib", WithCompanionImage(""))
	if err == nil {
		t.Fatal("Open with empty companion image path succeeded, want error")
	}
	if !strings.Contains(err.Error(), "empty companion image path") {
		t.Fatalf("Open error = %q, want substring %q", err, "empty companion image path")
	}
}

func TestAttachCompanionImageClosedAndEmpty(t *testing.T) {
	var zero *Library
	if err := zero.AttachCompanionImage("/tmp/foo.dylib"); !errors.Is(err, ErrClosed) {
		t.Fatalf("nil.AttachCompanionImage err = %v, want ErrClosed", err)
	}
	var l Library
	if err := l.AttachCompanionImage("/tmp/foo.dylib"); !errors.Is(err, ErrClosed) {
		t.Fatalf("zero.AttachCompanionImage err = %v, want ErrClosed", err)
	}
}

func TestWithCompanionBytesEmpty(t *testing.T) {
	tests := []struct {
		name  string
		dylib []byte
	}{
		{name: "nil", dylib: nil},
		{name: "empty", dylib: []byte{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Open("/nonexistent/primary.dylib", WithCompanionBytes("shim.dylib", tc.dylib))
			if err == nil {
				t.Fatal("Open with empty companion bytes succeeded, want error")
			}
			if !strings.Contains(err.Error(), "empty companion image bytes") {
				t.Fatalf("Open error = %q, want substring %q", err, "empty companion image bytes")
			}
		})
	}
}

func TestAttachCompanionBytesClosed(t *testing.T) {
	var zero *Library
	if err := zero.AttachCompanionBytes("shim.dylib", []byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("nil.AttachCompanionBytes err = %v, want ErrClosed", err)
	}
	var l Library
	if err := l.AttachCompanionBytes("shim.dylib", []byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("zero.AttachCompanionBytes err = %v, want ErrClosed", err)
	}
	if err := l.AttachCompanionBytes("shim.dylib", nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("zero.AttachCompanionBytes(nil) err = %v, want ErrClosed", err)
	}
}

func TestSanitizeCompanionName(t *testing.T) {
	suffix := ""
	if runtime.GOOS == "darwin" {
		suffix = ".dylib"
	}
	tests := []struct {
		in   string
		want string
	}{
		{in: "", want: "companion" + suffix},
		{in: ".", want: "companion" + suffix},
		{in: "..", want: "companion" + suffix},
		{in: "/", want: "companion" + suffix},
		{in: "///", want: "companion" + suffix},
		{in: "...", want: "companion" + suffix},
		{in: "../../etc/passwd", want: "passwd" + suffix},
		{in: `..\..\evil\shim`, want: "shim" + suffix},
		{in: "a/b/..", want: "companion" + suffix},
		{in: "dir/sub/libShim.dylib", want: "libShim.dylib"},
		{in: ".hidden", want: "hidden" + suffix},
		{in: "my-shim_v1.2", want: "my-shim_v1.2" + suffix},
		{in: "bad\x00name/foo:bar?baz", want: "foobarbaz" + suffix},
	}
	for _, tc := range tests {
		got := sanitizeCompanionName(tc.in)
		if got != tc.want {
			t.Errorf("sanitizeCompanionName(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if strings.ContainsAny(got, `/\`) || strings.Contains(got, "..") || strings.HasPrefix(got, ".") {
			t.Errorf("sanitizeCompanionName(%q) = %q contains unsafe path chars", tc.in, got)
		}
	}
}

func TestMaterializeCompanionBytes(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmpHome, "cache"))

	if _, err := materializeCompanionBytes("shim.dylib", nil); !errors.Is(err, errEmptyCompanionBytes) {
		t.Fatalf("materializeCompanionBytes(nil) err = %v, want errEmptyCompanionBytes", err)
	}

	payload := []byte("fake-companion-dylib-payload")
	dst, err := materializeCompanionBytes("../../../tmp/escape.dylib", payload)
	if err != nil {
		t.Fatalf("materializeCompanionBytes: %v", err)
	}
	wantDir := companionCacheDir()
	if filepath.Dir(dst) != wantDir {
		t.Fatalf("materialized dir = %q, want %q", filepath.Dir(dst), wantDir)
	}
	if !strings.HasSuffix(filepath.Base(dst), "-escape.dylib") {
		t.Fatalf("materialized base = %q, want suffix -escape.dylib", filepath.Base(dst))
	}
	gotBytes, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", dst, err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("materialized bytes mismatch: got %q, want %q", gotBytes, payload)
	}

	info1, err := os.Stat(dst)
	if err != nil {
		t.Fatalf("Stat(%q): %v", dst, err)
	}

	// Second call reuses the existing file without rewriting.
	dst2, err := materializeCompanionBytes("../../../tmp/escape.dylib", payload)
	if err != nil {
		t.Fatalf("second materializeCompanionBytes: %v", err)
	}
	if dst2 != dst {
		t.Fatalf("second path = %q, want %q", dst2, dst)
	}
	info2, err := os.Stat(dst2)
	if err != nil {
		t.Fatalf("Stat(%q): %v", dst2, err)
	}
	if !os.SameFile(info1, info2) {
		t.Fatalf("second materializeCompanionBytes replaced file inode")
	}

	// Concurrent materialization of fresh bytes under -race.
	concurrentPayload := []byte("concurrent-companion-payload")
	var wg sync.WaitGroup
	paths := make([]string, 8)
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			p, err := materializeCompanionBytes("concurrent-shim", concurrentPayload)
			if err != nil {
				t.Errorf("goroutine %d materializeCompanionBytes: %v", idx, err)
				return
			}
			paths[idx] = p
		}(i)
	}
	wg.Wait()
	for i := 1; i < len(paths); i++ {
		if paths[i] != paths[0] {
			t.Fatalf("paths[%d] = %q, want %q", i, paths[i], paths[0])
		}
	}
}
