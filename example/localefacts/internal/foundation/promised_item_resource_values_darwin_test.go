//go:build darwin

package foundation

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// promisedItemKeys are the keys both sides ask for. Each is read back through
// a different getter, so a binding that answered the wrong item, or ignored
// the key set, disagrees on at least one of them.
var promisedItemKeys = []string{"NSURLNameKey", "NSURLIsDirectoryKey", "NSURLIsRegularFileKey"}

// promisedItemPaths are a regular file, a directory and a path with nothing
// at it: two answers and a throw.
func promisedItemPaths(t *testing.T) []string {
	dir := t.TempDir()
	file := filepath.Join(dir, "regular.txt")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub dir")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	return []string{file, sub, filepath.Join(dir, "missing")}
}

func promisedItemSwift(t *testing.T, paths []string) []string {
	t.Helper()
	var src strings.Builder
	src.WriteString(`import Foundation
func b(_ v: Bool?) -> String { v.map { String($0) } ?? "nil" }
let keys: Set<URLResourceKey> = [.nameKey, .isDirectoryKey, .isRegularFileKey]
for p in CommandLine.arguments.dropFirst() {
	do {
		let v = try URL(fileURLWithPath: p).promisedItemResourceValues(forKeys: keys)
		print("ok:\(v.name ?? "nil")|\(b(v.isDirectory))|\(b(v.isRegularFile))")
	} catch {
		print("threw")
	}
}
`)
	dir := t.TempDir()
	source, binary := filepath.Join(dir, "main.swift"), filepath.Join(dir, "oracle")
	if err := os.WriteFile(source, []byte(src.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("swiftc", source, "-o", binary).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	// Stdout alone: CoreFoundation logs to stderr.
	out, err := exec.Command(binary, paths...).Output()
	if err != nil {
		t.Fatalf("Swift oracle: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(paths) {
		t.Fatalf("Swift oracle printed %d lines, want %d:\n%s", len(lines), len(paths), out)
	}
	return lines
}

func promisedItemGo(t *testing.T, path string) string {
	t.Helper()
	u, err := lib.NewURLWithFileURLWithPath(path)
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	v, err := u.PromisedItemResourceValues(promisedItemKeys)
	if err != nil {
		var thrown *swiftruntime.SwiftError
		if !errors.As(err, &thrown) {
			t.Fatal(err)
		}
		return "threw"
	}
	defer v.Close()
	name, err := v.Name()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := v.IsDirectory()
	if err != nil {
		t.Fatal(err)
	}
	reg, err := v.IsRegularFile()
	if err != nil {
		t.Fatal(err)
	}
	b := func(o OptionalBool) string {
		if !o.Some {
			return "nil"
		}
		return fmt.Sprint(o.Value)
	}
	n := "nil"
	if name.Some {
		n = name.Value
	}
	return "ok:" + n + "|" + b(dir) + "|" + b(reg)
}

// TestURLPromisedItemResourceValuesAgreesWithSwift compares
// URL.promisedItemResourceValues(forKeys:) against the same call compiled by
// Swift on this host, over a file, a directory and a missing path.
func TestURLPromisedItemResourceValuesAgreesWithSwift(t *testing.T) {
	paths := promisedItemPaths(t)
	want := promisedItemSwift(t, paths)
	threw := 0
	for i, path := range paths {
		got := promisedItemGo(t, path)
		if got != want[i] {
			t.Errorf("URL(fileURLWithPath: %q).promisedItemResourceValues = %q, Swift = %q", filepath.Base(path), got, want[i])
		}
		if want[i] == "threw" {
			threw++
		}
	}
	// Both branches are rows: a binding that never read the error
	// register would agree with an oracle that never threw.
	if threw == 0 || threw == len(paths) {
		t.Fatalf("Swift threw on %d of %d paths; the rows must cover both branches", threw, len(paths))
	}

	u, err := lib.NewURLWithFileURLWithPath(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := u.PromisedItemResourceValues(promisedItemKeys); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("closed receiver error = %v, want %v", err, swiftcall.ErrClosed)
	}
}
