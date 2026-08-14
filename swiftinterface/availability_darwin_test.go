package swiftinterface_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// sdkInterface returns the path to a framework's macOS interface in the
// current SDK, or skips.
func sdkInterface(t *testing.T, framework string) string {
	t.Helper()
	out, err := exec.Command("xcrun", "--sdk", "macosx", "--show-sdk-path").Output()
	if err != nil {
		t.Skipf("no macOS SDK: %v", err)
	}
	path := filepath.Join(strings.TrimSpace(string(out)),
		"System/Library/Frameworks", framework+".framework/Versions/A/Modules",
		framework+".swiftmodule", "arm64e-apple-macos.swiftinterface")
	if _, err := exec.Command("test", "-f", path).Output(); err != nil {
		t.Skipf("no %s interface at %s", framework, path)
	}
	return path
}

// TestAvailabilityAgainstTheSDK reads availability out of a shipped framework
// rather than a fixture. The clause forms this parser has to survive are the
// ones Apple writes, and a hand-written case cannot show that they were all
// covered.
func TestAvailabilityAgainstTheSDK(t *testing.T) {
	path := sdkInterface(t, "CryptoKit")
	f, err := swiftinterface.ParseModuleFile(path, "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Decls) == 0 {
		t.Fatal("CryptoKit declared nothing")
	}

	var withMacOS, refusedAtOld int
	for i := range f.Decls {
		d := &f.Decls[i]
		for _, a := range d.Availability {
			if strings.EqualFold(a.Platform, "macOS") {
				withMacOS++
				break
			}
		}
		if ok, _ := d.MacOSAvailability("15.0"); !ok {
			refusedAtOld++
		}
	}
	if withMacOS == 0 {
		t.Fatal("no CryptoKit declaration carried a macOS availability clause")
	}
	// Every declaration must be available at the version it was built for,
	// and the SDK ships declarations newer than an old target, so the two
	// counts bracket the parser: neither may collapse to zero.
	if refusedAtOld == 0 {
		t.Error("no CryptoKit declaration is refused at a macOS 15.0 target")
	}
	for i := range f.Decls {
		if ok, why := f.Decls[i].MacOSAvailability("27.0"); !ok && !strings.Contains(why, "unavailable") {
			t.Errorf("%s is refused at the SDK's own target: %s", f.Decls[i].Name, why)
		}
	}
	t.Logf("CryptoKit: %d declarations, %d with a macOS clause, %d refused at macOS 15.0",
		len(f.Decls), withMacOS, refusedAtOld)
}

// TestSDKDeclarationIntroducedAfterTheTarget is the named case: one real
// declaration, introduced in a version this project can name, is refused at an
// earlier target and eligible at its own.
func TestSDKDeclarationIntroducedAfterTheTarget(t *testing.T) {
	path := sdkInterface(t, "CryptoKit")
	f, err := swiftinterface.ParseModuleFile(path, "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	var found *swiftinterface.Decl
	for i := range f.Decls {
		if f.Decls[i].Name == "SHA3_256" && f.Decls[i].Kind == swiftinterface.KindStruct {
			found = &f.Decls[i]
			break
		}
	}
	if found == nil {
		t.Skip("CryptoKit.SHA3_256 is not in this SDK")
	}
	want := []swiftinterface.Availability{{Platform: "macOS", Introduced: "26.0"}}
	var macOS []swiftinterface.Availability
	for _, a := range found.Availability {
		if strings.EqualFold(a.Platform, "macOS") {
			macOS = append(macOS, a)
		}
	}
	if len(macOS) != 1 || macOS[0] != want[0] {
		t.Fatalf("SHA3_256 macOS availability = %+v, want %+v", macOS, want)
	}
	if ok, why := found.MacOSAvailability("15.0"); ok {
		t.Error("SHA3_256 accepted at a macOS 15.0 target")
	} else if !strings.Contains(why, "introduced in macOS 26.0; the target is macOS 15.0") {
		t.Errorf("reason = %q", why)
	}
	if ok, why := found.MacOSAvailability("26.0"); !ok {
		t.Errorf("SHA3_256 refused at its own target: %s", why)
	}
}
