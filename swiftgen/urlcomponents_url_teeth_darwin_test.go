//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestURLComponentsURLMutationTeeth(t *testing.T) {
	files := generateURLComponentsURLFiles(t)
	original := string(files["foundation.gen.go"])
	for _, arm := range []struct{ name, old, new, want string }{
		{"null control", "", "", "PASS"},
		{"base dropped (pass none for base)", "optArg, err = v.lib.runtime.NewOptionalSome(base.value)", "optArg, err = v.lib.runtime.NewOptionalNone(typ)", "SEMANTIC-FAIL"},
		{"foreign handle check dropped", "base.check(v.lib)", "base.check(nil)", "SEMANTIC-FAIL"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			mutated := original
			if arm.old != "" {
				if !strings.Contains(original, arm.old) {
					t.Fatalf("missing mutation anchor %q", arm.old)
				}
				mutated = strings.ReplaceAll(original, arm.old, arm.new)
			}
			files["foundation.gen.go"] = []byte(mutated)
			dir := writeTempPackage(t, files)
			cmd := exec.Command("go", "test", "-timeout=900s", "-json", "-count=1", "-run", "^TestURLComponentsURL$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
			out, err := cmd.CombinedOutput()
			got := mutationChildOutcome(out, err, "TestURLComponentsURL", "url(relativeTo:) complete")
			t.Logf("%s: %s", arm.name, got)
			if got != arm.want {
				t.Fatalf("outcome=%s, want %s:\n%s", got, arm.want, out)
			}
		})
	}
}
