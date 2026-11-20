//go:build darwin

// Package fixture builds the Swift fixture library the differential tests call
// into, and caches the result by content.
//
// The cache is the point. Twenty-nine test files compile fixture.swift, and
// every mutation tooth runs a child `go test` in a fresh copy of the tree,
// which runs that package's TestMain again. Measured on DEV: swiftc takes
// about 6 seconds on the 3195-line fixture, and the tagged mutation suite has
// 190 cases, so the uncached arrangement spends roughly twenty minutes
// rebuilding a file that did not change.
//
// The key is the fixture's own bytes plus the compiler's version, so a
// mutation that rewrites fixture.swift gets its own entry and a toolchain
// upgrade invalidates every entry. Nothing about the cache can make a mutated
// fixture reuse an unmutated build: that would turn a tooth green by
// construction.
package fixture

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

// Module is the Swift module name the fixture is compiled under. Every mangled
// symbol in the differential tests embeds it.
const Module = "swiftfixture"

// Build compiles the fixture library, or reuses a cached build of the same
// source and compiler, and returns the directory holding libswiftfixture.dylib
// and swiftfixture.swiftmodule.
//
// It returns an error if swiftc is not installed, so a caller can skip rather
// than fail: a host without a Swift toolchain cannot produce the oracle these
// tests compare against. A skip is not evidence, so a caller that has already
// decided the toolchain must be present should treat the error as fatal.
func Build(extra ...string) (dir string, err error) {
	src, err := Source()
	if err != nil {
		return "", err
	}
	return BuildAs(Module, src, extra...)
}

// BuildAs compiles src under the given module name, or reuses a cached build of
// the same source, module and compiler, and returns the directory holding
// lib<module>.dylib, <module>.swiftmodule and <module>.swiftinterface.
//
// Two callers need to vary what Build fixes, and they vary opposite parameters,
// which is why this takes both rather than either:
//
//   - A module rename requires the SAME source under a DIFFERENT name. Every
//     mangled symbol embeds the module, so a rename changes every symbol while
//     changing no declaration; eligibility and lowering must not move.
//   - Two images exporting one symbol name require the SAME module name and
//     DIFFERENT sources. Only a differing body can say which of the two a
//     resolution reached: two builds of one source agree on every value, so
//     they can show that addresses differ and nothing more.
//
// Neither caller's artifact serves the other. What they share is this function.
func BuildAs(module, src string, extra ...string) (dir string, err error) {
	key := module + "\x00" + src + "\x00" + strings.Join(extra, " ")
	cacheMu.Lock()
	e, ok := cache[key]
	if !ok {
		e = &entry{}
		cache[key] = e
	}
	cacheMu.Unlock()
	e.once.Do(func() { e.dir, e.err = build(module, src, extra) })
	return e.dir, e.err
}

type entry struct {
	once sync.Once
	dir  string
	err  error
}

var (
	cacheMu sync.Mutex
	cache   = map[string]*entry{}

	swiftcVersionOnce sync.Once
	swiftcVersionOut  []byte
	swiftcVersionErr  error
)

func swiftcVersion() ([]byte, error) {
	swiftcVersionOnce.Do(func() {
		if _, err := exec.LookPath("swiftc"); err != nil {
			swiftcVersionErr = fmt.Errorf("fixture: swiftc not installed: %w", err)
			return
		}
		out, err := exec.Command("swiftc", "--version").Output()
		if err != nil {
			swiftcVersionErr = fmt.Errorf("fixture: swiftc --version: %w", err)
			return
		}
		swiftcVersionOut = out
	})
	return swiftcVersionOut, swiftcVersionErr
}

// Source returns the path to fixture.swift, resolved from this file's own
// location so that a caller in any package finds it without counting "..".
func Source() (string, error) {
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("fixture: cannot locate package source")
	}
	return filepath.Join(filepath.Dir(self), "fixture.swift"), nil
}

func build(module, src string, extra []string) (string, error) {
	version, err := swiftcVersion()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("fixture: read source: %w", err)
	}

	// The module name is keyed, not just the bytes. One source under two
	// module names produces two different sets of mangled symbols, so a key
	// that read only the content would hand the second caller the first
	// caller's dylib and every symbol in it would be spelled wrong.
	sum := sha256.New()
	sum.Write(data)
	sum.Write(version)
	sum.Write([]byte(module))
	sum.Write([]byte{0})
	for _, f := range extra {
		sum.Write([]byte(f))
		sum.Write([]byte{0})
	}
	key := hex.EncodeToString(sum.Sum(nil))[:24]

	final := filepath.Join(os.TempDir(), "swiftgo-fixture-"+key)
	lib := filepath.Join(final, "lib"+module+".dylib")
	if _, err := os.Stat(lib); err == nil {
		return final, nil
	}

	// Serialize cross-process builds of the same fixture key so parallel
	// `go test ./...` packages wait for one swiftc invocation rather than
	// spawning a dozen concurrent builds of the same file.
	lockPath := filepath.Join(os.TempDir(), "swiftgo-fixture-"+key+".lock")
	if lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644); err == nil {
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_EX)
		defer func() {
			_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
			_ = lf.Close()
		}()
		if _, err := os.Stat(lib); err == nil {
			return final, nil
		}
	}

	// Build into a private directory and move it into place whole. Two test
	// binaries racing here is the normal case, not the exceptional one:
	// `go test ./...` runs packages concurrently and the mutation runner
	// starts children. A half-written dylib that another process began
	// linking against would be a failure with no relation to the test that
	// hit it.
	tmp, err := os.MkdirTemp(os.TempDir(), "swiftgo-fixture-building-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	// The outputs are a superset of what any one caller needs: the library,
	// the binary module, and the textual interface. Emitting all three once
	// is what lets eleven packages share a build; emitting only what the
	// first caller asked for would give the second a cache hit missing the
	// file it came for.
	// The language mode is stated rather than left to the default. Swift 6.3
	// warns that emitting a module interface requires -language-mode; Swift
	// 6.4 makes it an error, so a host with the newer compiler cannot build
	// this fixture at all without it. Five is what the twenty-three other
	// call sites in this repository ask for, and it is the mode the default
	// already resolved to: the emitted interface says effective-5.10 with the
	// flag and without it. The flag records the mode, it does not change it.
	args := []string{
		"-emit-library", "-emit-module", "-enable-library-evolution",
		"-language-mode", "5",
		"-module-name", module,
		"-emit-module-path", filepath.Join(tmp, module+".swiftmodule"),
		"-emit-module-interface",
		"-emit-module-interface-path", filepath.Join(tmp, module+".swiftinterface"),
		"-o", filepath.Join(tmp, "lib"+module+".dylib"),
	}
	args = append(args, extra...)
	cmd := exec.Command("swiftc", append(args, src)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("fixture: swiftc: %w\n%s", err, out)
	}

	if err := os.Rename(tmp, final); err != nil {
		// Another process won the race and published the same key.
		// Its bytes are ours: the key is the source and the compiler.
		if _, statErr := os.Stat(lib); statErr == nil {
			return final, nil
		}
		return "", fmt.Errorf("fixture: publish build: %w", err)
	}
	return final, nil
}
