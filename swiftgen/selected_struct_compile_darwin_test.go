//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os/exec"
	"strings"
	"testing"
)

func TestSelectedNonfrozenStructGeneratedSourceBuilds(t *testing.T) {
	g := selectedStructGenerator(false)
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	buildGeneratedTestPackage(t, res.Files)

	mutate := func(old, new string) map[string][]byte {
		t.Helper()
		files := make(map[string][]byte, len(res.Files))
		for name, data := range res.Files {
			files[name] = append([]byte(nil), data...)
		}
		src := string(files["demo.gen.go"])
		if !strings.Contains(src, old) {
			t.Fatalf("generated source missing mutation site %q", old)
		}
		files["demo.gen.go"] = []byte(strings.Replace(src, old, new, 1))
		return files
	}
	for _, tt := range []struct {
		name string
		old  string
		new  string
	}{
		{"class storage mutation", "value *swiftruntime.ManagedValue", "object uintptr"},
		{"property bridge mutation", "func (v *ActionIdentifier) RawValue()", "func (v *ActionIdentifier) rawValueOmitted()"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeGeneratedPackage(t, mutate(tt.old, tt.new))
			cmd := exec.Command("go", "test", "-c", "-o", "/dev/null", ".")
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err == nil {
				t.Fatalf("mutant compiled:\n%s", out)
			}
		})
	}
}
