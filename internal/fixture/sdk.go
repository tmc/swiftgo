package fixture

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// sdkSearchGlobs are the installed-SDK roots searched for a framework's
// .swiftinterface. Globbing rather than naming exact roots is what makes a
// host with only a versioned SDK directory (MacOSX26.5.sdk) or an Xcode-beta
// find one instead of silently skipping.
//
// The order here is a tie-breaker only; rankSDKs decides which SDK wins.
var sdkSearchGlobs = []string{
	"/Applications/Xcode*.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/*.sdk",
	"/Library/Developer/CommandLineTools/SDKs/*.sdk",
}

// sdkFrameworkDirs are the per-SDK directories holding framework bundles. An
// umbrella framework re-exports modules that live under SubFrameworks, so both
// must be searched.
var sdkFrameworkDirs = []string{
	"System/Library/Frameworks",
	"System/Library/SubFrameworks",
}

// SDKPreferenceEnv names the environment variable that overrides SDK
// selection. Its value is matched as a substring against each candidate SDK
// path, so either a full path or a fragment such as "Xcode-beta" or
// "MacOSX26.5" selects deliberately.
const SDKPreferenceEnv = "SWIFTGO_SDK"

// prereleaseMarkers are the Xcode bundle suffixes that mark a toolchain as
// something other than the shipping one. A host can carry several at once:
// DEV has Xcode.app beside Xcode-beta, Xcode-rc, Xcode-old, and Xcode-rc-old,
// and "Xcode-old" sorts before "Xcode.app" just as "Xcode-beta" does, so
// excluding betas alone still leaves the choice to alphabetical accident.
var prereleaseMarkers = []string{"beta", "-rc", "old", "preview"}

// isPrereleaseSDK reports whether an SDK path belongs to a non-shipping
// toolchain. The marker is the enclosing .app, not the .sdk name, because the
// SDK inside a beta Xcode is usually still called MacOSX.sdk.
func isPrereleaseSDK(path string) bool {
	lower := strings.ToLower(path)
	for _, m := range prereleaseMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

// activeDeveloperDir returns the developer directory of the toolchain xcrun
// resolves, or "" if none can be determined. It is the output of
// `xcode-select -p`, so it names the toolchain whose swiftc actually compiles
// the fixtures.
var activeDeveloperDir = sync.OnceValue(func() string {
	out, err := exec.Command("xcode-select", "-p").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
})

// sdkRank scores an SDK path; lower is better. The tiers, in order:
//
//  0. the operator's SWIFTGO_SDK override
//  1. an SDK under the active developer directory
//  2. any other shipping SDK
//  3. a prerelease or superseded toolchain's SDK
//
// Tier 1 is the one that matters. The differential suite compiles fixture.swift
// with whatever swiftc is on PATH, which is the active toolchain's; binding
// .swiftinterface declarations from a *different* SDK than the compiler that
// builds the fixtures compares two toolchains and reports the difference as a
// swiftgo result. Preferring the active developer directory keeps the parsed
// interface and the compiled fixture on the same toolchain.
func sdkRank(path, prefer, active string) int {
	if prefer != "" && strings.Contains(path, prefer) {
		return 0
	}
	if active != "" && strings.HasPrefix(path, active+string(filepath.Separator)) {
		return 1
	}
	if !isPrereleaseSDK(path) {
		return 2
	}
	return 3
}

// rankSDKs orders candidate SDK roots best-first, by sdkRank.
//
// Ordering is total and deterministic: rank first, then the original discovery
// order (Xcode roots before CommandLineTools), then the path itself. It never
// depends on the order filepath.Glob happened to return, which is why the
// caller must not rely on that order either. An incidental ordering is not a
// decision, and the SDK this suite measures against is a decision.
//
// prefer is the SWIFTGO_SDK override and active the active developer
// directory; either may be empty to disable its tier.
func rankSDKs(candidates []string, prefer, active string) []string {
	ranked := append([]string(nil), candidates...)
	index := make(map[string]int, len(candidates))
	for i, c := range candidates {
		if _, dup := index[c]; !dup {
			index[c] = i
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		ra, rb := sdkRank(a, prefer, active), sdkRank(b, prefer, active)
		if ra != rb {
			return ra < rb
		}
		if index[a] != index[b] {
			return index[a] < index[b]
		}
		return a < b
	})
	return ranked
}

// sdkRoots returns every installed SDK root, best-first per rankSDKs.
func sdkRoots() []string {
	var candidates []string
	for _, glob := range sdkSearchGlobs {
		sdks, err := filepath.Glob(glob)
		if err != nil {
			// The globs are constants, so the only error filepath.Glob
			// reports (bad pattern) cannot happen; ignore it rather than
			// failing discovery on an unreachable branch.
			continue
		}
		sort.Strings(sdks)
		candidates = append(candidates, sdks...)
	}
	return rankSDKs(candidates, os.Getenv(SDKPreferenceEnv), activeDeveloperDir())
}

// sdkFrameworkVersions are the versioned-bundle directories a framework's
// Modules directory is reached through, in the order they are tried. Most
// frameworks ship Versions/A, but not all: Foundation ships Versions/C, so a
// search that knows only about A reports Foundation as unavailable and every
// caller skips it.
var sdkFrameworkVersions = []string{"Versions/A", "Versions/Current"}

// FindInterface returns the path of module's macOS .swiftinterface inside any
// installed SDK, searching every Xcode and CommandLineTools SDK root. The bool
// reports whether one was found; searched lists the roots tried, in the order
// they were tried, so a caller can report both which SDK won and where it
// looked.
//
// SDKs are ranked by rankSDKs: the active toolchain's SDK wins, then a
// shipping one, and a beta or superseded Xcode is used only as a last resort
// or when SWIFTGO_SDK says otherwise. The returned path names the selected
// SDK; log it rather than re-deriving the search.
func FindInterface(module string) (path string, searched []string, ok bool) {
	for _, sdk := range sdkRoots() {
		for _, dir := range sdkFrameworkDirs {
			root := filepath.Join(sdk, dir)
			searched = append(searched, root)
			for _, version := range sdkFrameworkVersions {
				p := filepath.Join(root, module+".framework", version, "Modules", module+".swiftmodule", "arm64e-apple-macos.swiftinterface")
				if _, err := os.Stat(p); err == nil {
					return p, searched, true
				}
			}
		}
	}
	return "", searched, false
}
