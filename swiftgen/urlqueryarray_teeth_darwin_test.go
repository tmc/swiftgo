//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFoundationURLQueryArrayMutationTeeth(t *testing.T) {
	originals := generateURLQueryArray(t)
	for _, arm := range []struct{ name, file, old, new, gate, work, want string }{
		{"null control", "foundation.gen.go", "", "", "TestURLQueryArray", "query array rows=7 independent results=7 guards=6", "PASS"},
		{"encoded nil becomes empty", "foundation.gen.go", "if items != nil {", "if true {", "TestURLQueryArrayEncoded", "query array rows=7 independent results=7 guards=6", "SEMANTIC-FAIL"},
		{"nil becomes empty", "foundation.gen.go", "if items != nil {", "if true {", "TestURLQueryArray", "query array rows=7 independent results=7 guards=6", "SEMANTIC-FAIL"},
		{"copies rotate order", "foundation.gen.go", "item.value.Pointer())", "items[(i+1)%len(items)].value.Pointer()); runtime.KeepAlive(item)", "TestURLQueryArray", "query array rows=7 independent results=7 guards=6", "SEMANTIC-FAIL"},
		{"getter array not released", "foundation.gen.go", "err = errors.Join(err, array.Release())", "err = errors.Join(err, nil)", "TestURLQueryArrayOwnership", "query array ownership complete", "SEMANTIC-FAIL"},
		{"rejected setter array not released", "foundation.gen.go", "return errors.Join(err, array.Release())", "return err", "TestURLQueryArrayOwnership", "query array ownership complete", "SEMANTIC-FAIL"},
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
