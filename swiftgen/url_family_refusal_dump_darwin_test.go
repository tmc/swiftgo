//go:build darwin && arm64

package swiftgen

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// TestURLFamilyRefusalDump writes the refused URL-family rows to the file
// named by SWIFTGEN_REFUSAL_DUMP, one per line: identity, first-reported
// reason, receiver reasons (joined by " | "), and the boilerplate entry if
// the row is conformance boilerplate. It is the triage input for a dispatch.
//
// The population is urlFamilyDecl under blockerGenerator, the default policy
// url-family.json pins; the shipped package's failableinits are not applied.
// The second column is the first refusal the row hit, not necessarily the
// one that blocks it.
func TestURLFamilyRefusalDump(t *testing.T) {
	out := os.Getenv("SWIFTGEN_REFUSAL_DUMP")
	if out == "" {
		t.Skip("SWIFTGEN_REFUSAL_DUMP not set")
	}
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		fixture.SkipOrFail(t, "building the Foundation generator")
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generating Foundation: %v", err)
	}
	var b bytes.Buffer
	b.WriteString("# identity\tfirst reported reason\treceiver reasons\tboilerplate\n")
	n := 0
	for _, r := range res.Refused {
		d := &g.Decls[r.Index]
		if !urlFamilyDecl(d) {
			continue
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", declIdentity(d), r.Reason,
			strings.Join(r.ReceiverReasons, " | "), urlFamilyBoilerplateEntry(d))
		n++
	}
	if n == 0 {
		t.Fatal("no refused URL-family rows; the scope matched nothing")
	}
	if err := os.WriteFile(out, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d refused URL-family rows to %s", n, out)
}
