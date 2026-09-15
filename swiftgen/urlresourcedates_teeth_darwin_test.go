//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFoundationURLResourceDatesMutationTeeth(t *testing.T) {
	originals := generateResourceDates(t)
	for _, arm := range []struct{ name, file, old, new, gate, work, want string }{
		{"null control", "foundation.gen.go", "", "", "TestResourceDates", "resource dates rows=21 complete", "PASS"},
		{"creation setter targets access", "foundation.gen.go", "planURLResourceValuesCreationDateSetter.Execute(v.lib.symURLResourceValuesCreationDateSetter", "planURLResourceValuesCreationDateSetter.Execute(v.lib.symURLResourceValuesContentAccessDateSetter", "TestResourceDates", "resource dates rows=21 complete", "SEMANTIC-FAIL"},
		{"input consumed instead of copied", "foundation.gen.go", "NewOptionalSome(date.value)", "NewOptionalSomeTake(date.value)", "TestResourceDates", "resource dates rows=21 complete", "SEMANTIC-FAIL"},
		{"payload copy becomes nil", "foundation.gen.go", "NewOptionalSome(date.value)", "NewOptionalNone(typ)", "TestResourceDates", "resource dates rows=21 complete", "SEMANTIC-FAIL"},
		{"resource owner not destroyed", "zz_resource_dates_balance_test.go", "if err:=v.Close();err!=nil {t.Fatal(err)}", "v.value.Discard()", "TestResourceDatesOwnership", "resource date ownership complete", "SEMANTIC-FAIL"},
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
