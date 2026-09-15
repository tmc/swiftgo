//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFoundationURLQueryMethodsMutationTeeth(t *testing.T) {
	originals := generateURLQueryMethods(t)
	for _, arm := range []struct{ name, file, old, new, gate, work, want string }{
		{"null control", "foundation.gen.go", "", "", "TestURLQueryMethods", "query methods rows=7 complete", "PASS"},
		{"arguments become empty", "foundation.gen.go", "makeQueryItems(a0)", "makeQueryItems(nil)", "TestURLQueryMethods", "query methods rows=7 complete", "SEMANTIC-FAIL"},
		{"borrowed arrays not released", "foundation.gen.go", "defer func() { _ = queryArray.Release() }()", "// borrowed array owner leaked", "TestURLQueryMethodsOwnership", "query methods ownership complete", "SEMANTIC-FAIL"},
		{"array copies rotate order", "foundation.gen.go", "item.value.Pointer())", "items[(i+1)%len(items)].value.Pointer()); runtime.KeepAlive(item)", "TestURLQueryMethods", "query methods rows=7 complete", "SEMANTIC-FAIL"},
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
