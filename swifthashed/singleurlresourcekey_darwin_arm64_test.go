//go:build darwin && arm64

package swifthashed_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftstring"
)

// TestURLResourceKeyRoundTrip measures the value-not-set constructor against
// Swift: one Foundation.URLResourceKey, built in Go, read back through a
// native function that answers its rawValue. A Set round trip cannot stand in
// for this. A Set travels as a bridge object and a bare key travels as the
// owned NSString the imported newtype wraps, so what this checks is that the
// single word Go hands over is the whole value and is at the ownership the
// callee expects.
func TestURLResourceKeyRoundTrip(t *testing.T) {
	dir, err := os.MkdirTemp(os.Getenv("TMPDIR"), "url-key-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	source := filepath.Join(dir, "probe.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
public func name(_ k: URLResourceKey) -> String { k.rawValue }
`), 0600); err != nil {
		t.Fatal(err)
	}
	dylib := filepath.Join(dir, "libkeyprobe.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-module-name", "keyprobe", source, "-o", dylib)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	h, err := dl.Dlopen(dylib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer dl.Dlclose(h)
	fn, err := dl.Dlsym(h, "$s8keyprobe4nameySSSo16NSURLResourceKeyaF")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"NSURLFileSizeKey", "NSURLIsDirectoryKey", "", "SwiftgoUnknownResourceKey", "unknown-世界-\x00-resource-key-long-string"} {
		k, err := swifthashed.NewURLResourceKey(key)
		if err != nil {
			t.Fatal(err)
		}
		if k.Word() == 0 {
			t.Fatalf("key %q built a nil word", key)
		}
		if k.String() != "Foundation.URLResourceKey" {
			t.Fatalf("key %q describes itself as %q", key, k.String())
		}
		args := [7]uintptr{k.Word()}
		lo, hi, _, _, err := swiftcall.Call(fn, 0, &args, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Close(); err != nil {
			t.Fatal(err)
		}
		text := swiftstring.String{CountAndFlags: uint64(lo), Object: hi}
		got, err := text.GoString()
		if err != nil {
			t.Fatal(err)
		}
		if err := text.Release(); err != nil {
			t.Fatal(err)
		}
		if got != key {
			t.Fatalf("round trip of %q answered %q", key, got)
		}
		t.Logf("round trip %q", got)
	}
	for i := 0; i < 8; i++ {
		v, err := swifthashed.NewURLResourceKey(string([]byte{0xff}))
		if err == nil || v.Word() != 0 {
			t.Fatal("invalid UTF-8 key accepted")
		}
	}

	// Ownership, measured the same way the Set constructor's is: a loop
	// that closes every key against the process-wide block count, with the
	// rejected key interleaved so a leak on the error path would show too.
	before, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 256; i++ {
		if _, err := swifthashed.NewURLResourceKey(string([]byte{0xff})); err == nil {
			t.Fatal("invalid key accepted")
		}
		k, err := swifthashed.NewURLResourceKey("unknown-世界-\x00-resource-key-long-string")
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Close(); err != nil {
			t.Fatal(err)
		}
	}
	after, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	if after-before > 64 {
		t.Fatalf("standalone key ownership leak: %d", after-before)
	}
	t.Logf("standalone key balanced malloc delta: %d", after-before)
}
