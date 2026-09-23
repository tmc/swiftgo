//go:build darwin && arm64

package swifthashed_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftgen"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftstring"
)

func TestURLResourceKeySetRoundTrip(t *testing.T) {
	dir, err := os.MkdirTemp(os.Getenv("TMPDIR"), "url-key-set-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	source := filepath.Join(dir, "probe.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
public func facts(_ keys: Set<URLResourceKey>) -> String { keys.map { $0.rawValue }.sorted().joined(separator: "|") }
`), 0600); err != nil {
		t.Fatal(err)
	}
	dylib := filepath.Join(dir, "libkeysetprobe.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-module-name", "keysetprobe", source, "-o", dylib)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	h, err := dl.Dlopen(dylib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	defer dl.Dlclose(h)
	fn, err := dl.Dlsym(h, "$s11keysetprobe5factsySSShySo16NSURLResourceKeyaGF")
	if err != nil {
		t.Fatal(err)
	}
	for _, keys := range [][]string{nil, {"NSURLIsDirectoryKey"}, {"NSURLIsRegularFileKey", "NSURLIsDirectoryKey", "NSURLIsDirectoryKey"}, {"unknown-世界-\x00-resource-key-long-string", "", "unknown-世界-\x00-resource-key-long-string"}} {
		set, err := swifthashed.NewURLResourceKeySet(keys)
		if err != nil {
			t.Fatal(err)
		}
		args := [7]uintptr{set.Word()}
		lo, hi, _, _, err := swiftcall.Call(fn, 0, &args, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := set.Close(); err != nil {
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
		unique := append([]string(nil), keys...)
		slices.Sort(unique)
		unique = slices.Compact(unique)
		if want := strings.Join(unique, "|"); got != want {
			t.Fatalf("keys=%q: Swift round trip=%q, want %q", keys, got, want)
		}
		t.Logf("%d input keys, %d distinct, round trip %q", len(keys), len(unique), got)
	}
	keys := []string{"unknown-世界-\x00-resource-key-long-string"}
	for i := 0; i < 8; i++ {
		set, err := swifthashed.NewURLResourceKeySet(keys)
		if err != nil {
			t.Fatal(err)
		}
		set.Close()
	}
	for i := 0; i < 8; i++ {
		v, err := swifthashed.NewURLResourceKeySet([]string{keys[0], string([]byte{0xff})})
		if err == nil || v.Word() != 0 {
			t.Fatal("invalid UTF-8 key accepted")
		}
	}

	// The leaking control keeps each set instead of closing it: a Swift
	// allocation left alive, which is what a dropped release would leave.
	cycles := func(n int, close bool) {
		for range n {
			if _, err := swifthashed.NewURLResourceKeySet([]string{keys[0], string([]byte{0xff})}); err == nil {
				t.Fatal("invalid key accepted")
			}
			set, err := swifthashed.NewURLResourceKeySet(keys)
			if err != nil {
				t.Fatal(err)
			}
			if !close {
				continue
			}
			if err := set.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	swiftgen.Balance(t, 4096, func(n int) { cycles(n, true) }, func(n int) { cycles(n, false) })
}
