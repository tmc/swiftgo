//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFoundationURLQueryItemMutationTeeth(t *testing.T) {
	originals := generateURLQueryItem(t)
	for _, arm := range []struct{ name, file, old, new, gate, work, want string }{
		{"null control", "foundation.gen.go", "", "", "TestURLQueryItem", "query item rows=7 setters=14 closed guards=3", "PASS"},
		{"optional value becomes nil", "foundation.gen.go", "if a1.Some {", "if false && a1.Some {", "TestURLQueryItem", "query item rows=7 setters=14 closed guards=3", "SEMANTIC-FAIL"},
		{"optional value receives name words", "foundation.gen.go", "Lo: uintptr(swiftString1.CountAndFlags), Hi: swiftString1.Object", "Lo: uintptr(swiftString0.CountAndFlags), Hi: swiftString0.Object", "TestURLQueryItem", "query item rows=7 setters=14 closed guards=3", "SEMANTIC-FAIL"},
		{"borrowed optional value is not destroyed", "foundation.gen.go", "defer func() { _ = swiftString1.Release() }()", "// caller drops its borrowed String owner", "TestURLQueryItemOwnership", "query item ownership complete", "SEMANTIC-FAIL"},
		{"array element copies rotate order", "zz_queryitem_array_test.go", "item.value.Pointer()", "items[(i+1)%len(items)].value.Pointer()", "TestURLQueryItemArrayCopies", "query item array complete", "SEMANTIC-FAIL"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			files := make(map[string][]byte, len(originals))
			for name, data := range originals {
				files[name] = data
			}
			if arm.old != "" {
				s := string(files[arm.file])
				if !strings.Contains(s, arm.old) {
					t.Fatalf("missing anchor %q", arm.old)
				}
				files[arm.file] = []byte(strings.ReplaceAll(s, arm.old, arm.new))
			}
			dir := writeTempPackage(t, files)
			cmd := exec.Command("go", "test", "-timeout=900s", "-json", "-count=1", "-run", "^"+arm.gate+"$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
			out, err := cmd.CombinedOutput()
			got := mutationChildOutcome(out, err, arm.gate, arm.work)
			t.Logf("%s: %s", arm.name, got)
			if got != arm.want {
				t.Fatalf("got %s want %s:\n%s", got, arm.want, out)
			}
		})
	}
}
