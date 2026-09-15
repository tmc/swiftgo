//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFoundationURLTextSetterMutationTeeth(t *testing.T) {
	files := generateURLTextSetters(t)
	original := string(files["foundation.gen.go"])
	for _, arm := range []struct{ name, old, new, want string }{
		{"null control", "", "", "PASS"},
		{"optional Int nil becomes zero", "tag := uintptr(1)", "tag := uintptr(0)", "SEMANTIC-FAIL"},
		{"optional String some becomes nil", "if x.Some {\n\t\tvar err error", "if false && x.Some {\n\t\tvar err error", "SEMANTIC-FAIL"},
		{"path setter receives empty String", "swiftstring.FromUTF8(x)", "swiftstring.FromUTF8(\"\")", "SEMANTIC-FAIL"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			mutated := original
			if arm.old != "" {
				if !strings.Contains(original, arm.old) {
					t.Fatalf("missing mutation %q", arm.old)
				}
				mutated = strings.ReplaceAll(original, arm.old, arm.new)
			}
			files["foundation.gen.go"] = []byte(mutated)
			dir := writeTempPackage(t, files)
			cmd := exec.Command("go", "test", "-timeout=900s", "-json", "-count=1", "-run", "^TestURLTextSetters$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
			out, err := cmd.CombinedOutput()
			got := mutationChildOutcome(out, err, "TestURLTextSetters", "setter comparisons=110 closed guards=18")
			t.Logf("%s: %s", arm.name, got)
			if got != arm.want {
				t.Fatalf("outcome=%s, want %s:\n%s", got, arm.want, out)
			}
		})
	}
}
