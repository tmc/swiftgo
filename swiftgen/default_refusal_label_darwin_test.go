//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// defaultRefusalLabel matches the sentences a refusal path falls back on when
// it has not been told why a member was turned down. Each names a shape, not
// a cause. The mutating-self verdict is among them because the receiver pass
// binds a Void mutation of a value-chain type that carries it, so the verdict
// alone refuses nothing.
var defaultRefusalLabel = regexp.MustCompile(`^(initializer is ambiguous or unsupported|` +
	`receiver method is ambiguous or unsupported|` +
	`method of extension \S+ is ambiguous or unsupported|` +
	`mutating method of extension \S+ is unsupported|` +
	`mutating-self: mutating method; self is inout and its storage is unmeasured)$`)

// TestDefaultRefusalNamesDeclinedCause fails, per identity, when a member the
// receiver pass turned down for a recorded reason is reported under a default
// sentence instead.
//
// The receiver pass asks each member its own questions -- parameter lowering,
// symbol resolution, whether the group could construct its storage at all --
// and records the first that refused it in g.declined. Before the refusal
// paths read that record they fell through to the defaults above, so a row
// whose cause was already known was sized under a name that described none of
// it. Measured 2026-09-18: 12 of 14 URL rows labelled "method of extension URL
// is ambiguous or unsupported" had a parameter refusal available at the moment
// the default was chosen.
func TestDefaultRefusalNamesDeclinedCause(t *testing.T) {
	for _, module := range []string{"Foundation", "CryptoKit"} {
		t.Run(module, func(t *testing.T) {
			iface := foundationInterface(t)
			if module != "Foundation" {
				iface = cryptoKitInterface(t)
			}
			g, ok := blockerGenerator(iface, module)
			if !ok {
				fixture.SkipOrFail(t, "building the %s generator", module)
			}
			res, err := g.Generate()
			if err != nil {
				t.Fatalf("generating %s: %v", module, err)
			}
			byIdentity := make(map[string]string)
			recorded, named := 0, 0
			for _, r := range res.Refused {
				d := &g.Decls[r.Index]
				why := g.declined[d]
				id := declIdentity(d)
				byIdentity[id] = r.Reason
				if why == "" {
					continue
				}
				recorded++
				if r.Reason == why {
					named++
				}
				if defaultRefusalLabel.MatchString(r.Reason) {
					t.Errorf("%s: reason %q, but the receiver pass recorded %q", id, r.Reason, why)
				}
				for _, rr := range r.ReceiverReasons {
					if defaultRefusalLabel.MatchString(rr) {
						t.Errorf("%s: receiver reason %q, but the receiver pass recorded %q", id, rr, why)
					}
				}
			}
			t.Logf("%s: %d refused, %d with a recorded cause, %d reported by it", module, len(res.Refused), recorded, named)
			// A recorder that recorded nothing, or a refusal path that
			// never reads it, passes the loop above on every row.
			if recorded == 0 || named == 0 {
				t.Fatalf("%s: %d recorded causes, %d reported: the check measured nothing", module, recorded, named)
			}
			for id, want := range defaultRefusalPins[module] {
				got, ok := byIdentity[id]
				if !ok {
					t.Errorf("%s: pinned row is not refused", id)
					continue
				}
				if got != want {
					t.Errorf("%s: reason %q, want %q", id, got, want)
				}
			}
		})
	}
}

// cryptoKitInterface is the arm64e CryptoKit interface of this host's SDK.
func cryptoKitInterface(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		fixture.SkipOrFail(t, "xcrun --show-sdk-path: %v", err)
	}
	return strings.TrimSpace(string(out)) + "/System/Library/Frameworks/CryptoKit.framework/" +
		"Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface"
}

// defaultRefusalPins are rows whose default label was measured to hide a
// nameable cause, each pinned to the cause it now reports.
var defaultRefusalPins = map[string]map[string]string{
	// Measured 2026-09-24 by dumping blockerGenerator's refusals at
	// 1376d176 and after: each was "receiver method is ambiguous or
	// unsupported", "initializer is ambiguous or unsupported" or, for
	// setTemporaryResourceValue, the mutating-self verdict.
	"Foundation": {
		"Foundation.URL.setTemporaryResourceValue:=any Swift.Sendable#false:forKey=Foundation.URLResourceKey#false":                                                                                                     `value chain: parameter 0 has type "any Swift.Sendable": no value-chain lowering`,
		"Foundation.URL.bookmarkData:options=Foundation.URL.BookmarkCreationOptions#false:includingResourceValuesForKeys=Swift.Set<Foundation.URLResourceKey>?#false:relativeTo=Foundation.URL?#false->Foundation.Data": `parameter 0 has type "Foundation.URL.BookmarkCreationOptions": parameter type nominal Foundation.URL.BookmarkCreationOptions`,
		"Foundation.URL.init(resolvingAliasFileAt: Foundation.URL, options: Foundation.URL.BookmarkResolutionOptions)":                                                                                                  `parameter 0 has type "Foundation.URL": parameter type nominal Foundation.URL`,
		"Foundation.URL.AsyncBytes.makeAsyncIterator->Foundation.URL.AsyncBytes.AsyncIterator":                                                                                                                          "receiver URL.AsyncBytes has no initializer the wrapper can construct its storage with",
		"Foundation.URL.ParseStrategy.encode:to=any Swift.Encoder#false":                                                                                                                                                "receiver URL.ParseStrategy has no initializer whose parameters and symbol the wrapper can call",
	},
	// Measured 2026-09-24 against internal/cryptokit/conformance.json at
	// 1376d176: each was "initializer is ambiguous or unsupported" or
	// "receiver method is ambiguous or unsupported".
	"CryptoKit": {
		"CryptoKit.SymmetricKey.init(size: CryptoKit.SymmetricKeySize)":               `parameter 0 has type "CryptoKit.SymmetricKeySize": parameter type nominal CryptoKit.SymmetricKeySize`,
		"CryptoKit.MLKEM768.PublicKey.encapsulate->CryptoKit.KEM.EncapsulationResult": "receiver MLKEM768.PublicKey has no initializer the wrapper can construct its storage with",
		"CryptoKit.AES.GCM.Nonce.init()":                                              "receiver AES.GCM.Nonce binds no member, so no wrapper is built",
	},
}
