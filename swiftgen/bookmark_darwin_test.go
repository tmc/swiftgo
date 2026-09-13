//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFoundationBookmarkWriteABI(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "write.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func write(_ d: Data, _ u: URL) throws { try URL.writeBookmarkData(d, to: u) }
`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "@convention(method) (@guaranteed Data, @in_guaranteed URL, @thin URL.Type) -> @error any Error"},
		{"-emit-ir", `declare swiftcc void @"$s10Foundation3URLV17writeBookmarkData_2toyAA0E0V_ACtKFZ"(i64, i64, ptr noalias, ptr swiftself, ptr noalias swifterror`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), arm.want) {
			t.Fatalf("bookmark ABI %s: %v\n%s", arm.flag, err, out)
		}
	}
}
