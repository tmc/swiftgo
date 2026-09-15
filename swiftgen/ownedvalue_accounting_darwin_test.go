//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestOwnedValueGetterNotReportedRefused asserts that no declaration whose
// getter this generator emitted is also reported as refused.
//
// The two are not alternatives that a reader could reconcile: the emitted
// getter names a symbol in the generated file and the refusal says none was
// named. Before [Generator.acceptOwnedValueProperties] matched both blanket
// strings, seven extension properties across five frameworks were in both
// lists at once, among them Foundation's TimeZone.description, which the
// generated package reads through a resolved symbol and compares against
// Swift's own TimeZone.current.description in its emitted differential. The
// census counted every one of them as evidence that no accessor symbol is
// mangled or called.
//
// The walk is the SDK's own frameworks rather than a fixture because the
// accounting pass is only reachable with a real owned value in hand, and a
// fixture that supplied one would be asserting the shape this test is for
// detecting the absence of. A host that cannot answer for the SDK fails here
// rather than skipping: a skip on a missing xcrun or an unexpected framework
// layout is indistinguishable from a pass, and this test's whole value is
// that it looks at every framework.
func TestOwnedValueGetterNotReportedRefused(t *testing.T) {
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

	frameworks, emitted, contradictions := 0, 0, 0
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
		// The getters of an owned value no receiver wrapper stands for.
		// A value a wrapper stands for carries the wrapper's properties
		// and its members are accounted for with the wrapper.
		getters := make(map[string]string)
		for _, v := range res.OwnedValues {
			if receiverNamed(res.Receivers, v.GoName) {
				continue
			}
			for _, p := range v.Properties {
				getters[p.Identity] = p.Getter
			}
		}
		emitted += len(getters)
		for _, r := range res.Refused {
			d := &g.Decls[r.Index]
			symbol, ok := getters[declIdentity(d)]
			if !ok {
				continue
			}
			contradictions++
			t.Errorf("%s: emitted as an owned value getter through %s and reported refused: %q",
				declIdentity(d), symbol, r.Reason)
		}
	}

	// A walk that generated nothing, or one that emitted no owned value
	// getter at all, satisfies the assertion above for free.
	t.Logf("%d frameworks generated, %d owned value getters emitted, %d contradictions", frameworks, emitted, contradictions)
	if frameworks == 0 {
		t.Fatalf("empty population: no framework generated under %s", sdk)
	}
	if emitted == 0 {
		t.Fatalf("empty population: %d frameworks emitted no owned value getter, so nothing above was checked", frameworks)
	}
}
