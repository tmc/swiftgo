//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// An unwrappedAdmission is one owned-value getter this generator emitted on a
// value whose receiver group declared initializers the receiver path refused.
// It is the population the hand-written allowlist in
// [Generator.ownedValueProperties] used to bound, recorded by identity rather
// than by count so that a change to it names which rows moved.
type unwrappedAdmission struct {
	Framework string `json:"framework"`
	Identity  string `json:"identity"`
	Nominal   string `json:"nominal"`
	Scope     string `json:"scope"`
	GoName    string `json:"goName"`
	Result    string `json:"result"`
	Getter    string `json:"getter"`
	Inits     int    `json:"inits"`
}

// walkUnwrappedAdmissions generates every SDK framework the census generates
// and returns, sorted by identity, every owned-value getter emitted on a value
// whose group is an unwrapped group rather than an init-less one -- that is,
// every row the allowlist decides.
//
// It fails rather than skips on a host that cannot answer for the SDK: a skip
// on a missing xcrun is indistinguishable from an empty admission set, and an
// empty set satisfies every assertion built on this walk for free.
func walkUnwrappedAdmissions(t *testing.T) []unwrappedAdmission {
	t.Helper()
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	found, err := exec.Command("sh", "-c",
		"find "+sdk+"/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface").Output()
	if err != nil {
		t.Fatalf("finding swiftinterfaces under %s: %v", sdk, err)
	}
	interfaces := strings.Split(strings.TrimSpace(string(found)), "\n")
	sort.Strings(interfaces)

	var out []unwrappedAdmission
	frameworks := 0
	for _, iface := range interfaces {
		if iface == "" {
			continue
		}
		module := strings.TrimSuffix(filepath.Base(filepath.Dir(iface)), ".swiftmodule")
		g, ok := blockerGenerator(iface, module)
		if !ok {
			continue
		}
		res, err := g.Generate()
		if err != nil {
			continue
		}
		frameworks++
		byIdentity := make(map[string]*swiftinterface.Decl)
		for i := range g.Decls {
			byIdentity[declIdentity(&g.Decls[i])] = &g.Decls[i]
		}
		for _, v := range res.OwnedValues {
			if receiverNamed(res.Receivers, v.GoName) || g.initlessGroups[v.TypeName] != nil {
				continue
			}
			gr := g.unwrappedGroups[v.TypeName]
			if gr == nil {
				continue
			}
			for _, p := range v.Properties {
				scope := "body"
				result := ""
				if d := byIdentity[p.Identity]; d != nil {
					if d.Scope == swiftinterface.ScopeExtension {
						scope = "extension"
					}
					if len(d.Results) == 1 {
						result = d.Results[0]
					}
				}
				out = append(out, unwrappedAdmission{
					Framework: module, Identity: p.Identity, Nominal: v.TypeName,
					Scope: scope, GoName: p.GoName, Result: result,
					Getter: p.Getter, Inits: len(gr.inits),
				})
			}
		}
	}
	if frameworks == 0 {
		t.Fatalf("empty population: no framework generated under %s", sdk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Identity < out[j].Identity })
	t.Logf("%d frameworks generated, %d owned-value getters admitted through an unwrapped group", frameworks, len(out))
	return out
}

// TestOwnedValueUnwrappedAdmissions pins, by identity, every owned-value
// getter this generator emits on a value whose group is an unwrapped one.
//
// That population used to be a two-name allowlist in
// [Generator.ownedValueProperties] and is now decided by
// [Generator.ownedValueResultMeasured]. It is pinned rather than counted: a
// count would be satisfied by any 56 rows, and what a reader of this path
// needs to know is WHICH declarations a refused initializer no longer hides.
//
// Re-pin with SWIFTGO_UNWRAPPED_DUMP set to the testdata path.
func TestOwnedValueUnwrappedAdmissions(t *testing.T) {
	got := walkUnwrappedAdmissions(t)
	if path := os.Getenv("SWIFTGO_UNWRAPPED_DUMP"); path != "" {
		data, err := json.MarshalIndent(got, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("re-pinned %d admissions to %s; unset SWIFTGO_UNWRAPPED_DUMP to assert", len(got), path)
	}
	const pinned = "testdata/owned-value-unwrapped-admissions.json"
	raw, err := os.ReadFile(pinned)
	if err != nil {
		t.Fatalf("reading %s: %v", pinned, err)
	}
	var want []unwrappedAdmission
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("decoding %s: %v", pinned, err)
	}
	if len(want) == 0 {
		t.Fatalf("empty population: %s pins no admission, so this gate asserts nothing", pinned)
	}
	index := func(list []unwrappedAdmission) map[string]unwrappedAdmission {
		m := make(map[string]unwrappedAdmission, len(list))
		for _, a := range list {
			m[a.Identity] = a
		}
		return m
	}
	gotByID, wantByID := index(got), index(want)
	for id, w := range wantByID {
		g, ok := gotByID[id]
		if !ok {
			t.Errorf("%s: pinned as an owned-value getter on an unwrapped group, not emitted", id)
			continue
		}
		if g.Getter != w.Getter || g.GoName != w.GoName || g.Result != w.Result {
			t.Errorf("%s: emitted as %s %s through %s, pinned as %s %s through %s",
				id, g.GoName, g.Result, g.Getter, w.GoName, w.Result, w.Getter)
		}
	}
	for id, g := range gotByID {
		if _, ok := wantByID[id]; !ok {
			t.Errorf("%s: emitted as an owned-value getter on unwrapped group %s through %s, not pinned in %s",
				id, g.Nominal, g.Getter, pinned)
		}
	}
	t.Logf("%d admissions pinned in %s, %d emitted", len(want), pinned, len(got))
}
