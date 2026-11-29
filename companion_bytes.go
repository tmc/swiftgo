package swiftgo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	errEmptyCompanionBytes = errors.New("swiftgo: empty companion image bytes")
	companionMaterializeMu sync.Mutex
)

// WithCompanionBytes attaches an embedded companion Swift dynamic library
// (for example loaded via //go:embed) to the opened [Library].
//
// The dylib bytes are materialized once to a content-addressed path in the
// user cache directory (falling back to [os.TempDir]) and reused on subsequent
// calls without rewriting the file. Symbols resolved through the [Library] are
// searched across the primary image first and then each companion image in
// option order, while sharing one [Library] ownership domain so [Value]
// handles cross primary and companion calls without [ErrForeignLibrary].
//
// WithCompanionBytes may be passed multiple times. Empty dylib bytes are
// rejected by [Open].
func WithCompanionBytes(name string, dylib []byte) Option {
	return func(c *openConfig) {
		c.companions = append(c.companions, companionSpec{
			name:    name,
			bytes:   dylib,
			isBytes: true,
		})
	}
}

// AttachCompanionBytes dynamically attaches an embedded companion Swift
// dynamic library to an already-open [Library]. The dylib bytes are
// materialized once to a content-addressed cache path and attached via
// [Library.AttachCompanionImage].
//
// AttachCompanionBytes is idempotent when the same companion bytes are already
// attached to l and safe for concurrent use. It returns [ErrClosed] if l is
// nil, zero, or closed.
func (l *Library) AttachCompanionBytes(name string, dylib []byte) error {
	if l.activeGen() == 0 {
		return ErrClosed
	}
	p, err := materializeCompanionBytes(name, dylib)
	if err != nil {
		return err
	}
	return l.AttachCompanionImage(p)
}

func materializeCompanionBytes(name string, dylib []byte) (string, error) {
	if len(dylib) == 0 {
		return "", errEmptyCompanionBytes
	}
	safeName := sanitizeCompanionName(name)
	sum := sha256.Sum256(dylib)
	hex16 := hex.EncodeToString(sum[:8])
	dir := companionCacheDir()
	dst := filepath.Join(dir, hex16+"-"+safeName)

	// Fast path: reuse an existing file of matching size without rewriting it,
	// avoiding XNU vnode invalidation (CS_KILL) on already-mapped dylibs.
	if info, err := os.Stat(dst); err == nil && info.Mode().IsRegular() && info.Size() == int64(len(dylib)) {
		return dst, nil
	}

	companionMaterializeMu.Lock()
	defer companionMaterializeMu.Unlock()

	if info, err := os.Stat(dst); err == nil && info.Mode().IsRegular() && info.Size() == int64(len(dylib)) {
		return dst, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("swiftgo: create companion cache dir: %w", err)
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("swiftgo: create companion temp file: %w", err)
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := f.Write(dylib); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("swiftgo: write companion image: %w", err)
	}
	if err := f.Chmod(0o755); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("swiftgo: chmod companion image: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("swiftgo: close companion image: %w", err)
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		if info, statErr := os.Stat(dst); statErr == nil && info.Mode().IsRegular() && info.Size() == int64(len(dylib)) {
			return dst, nil
		}
		return "", fmt.Errorf("swiftgo: install companion image: %w", err)
	}
	cleanup = false
	return dst, nil
}

func companionCacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "swiftgo", "companions")
}

func sanitizeCompanionName(name string) string {
	norm := strings.ReplaceAll(name, "\\", "/")
	base := path.Base(norm)
	if base == "." || base == ".." || base == "/" {
		base = ""
	}
	var b strings.Builder
	b.Grow(len(base))
	for i := 0; i < len(base); i++ {
		c := base[i]
		if (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '.' || c == '-' || c == '_' {
			b.WriteByte(c)
		}
	}
	clean := strings.TrimLeft(b.String(), ".")
	if clean == "" {
		clean = "companion"
	}
	if runtime.GOOS == "darwin" && !strings.HasSuffix(clean, ".dylib") {
		clean += ".dylib"
	}
	return clean
}
