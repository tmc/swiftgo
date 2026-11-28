//go:build darwin

package fixture

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestSelectedSDKMatchesActiveToolchain is the live check: the SDK the
// resolver binds must belong to the same developer directory as the swiftc
// that compiles the fixtures. A mismatch means the parsed interface and the
// compiled fixture come from different toolchains, and any difference between
// them would be reported as a swiftgo result.
func TestSelectedSDKMatchesActiveToolchain(t *testing.T) {
	if os.Getenv(SDKPreferenceEnv) != "" {
		t.Skipf("%s overrides SDK selection", SDKPreferenceEnv)
	}
	dev := activeDeveloperDir()
	if dev == "" {
		SkipOrFail(t, "xcode-select -p reported no developer directory")
	}
	p, searched, ok := FindInterface("CryptoKit")
	if !ok {
		t.Fatalf("CryptoKit.swiftinterface unavailable; searched %v", searched)
	}
	t.Logf("active developer dir: %s", dev)
	t.Logf("selected SDK interface: %s", p)
	if !strings.HasPrefix(p, dev+"/") {
		t.Errorf("selected SDK %q is outside the active developer directory %q", p, dev)
	}
	if !strings.HasSuffix(p, "arm64e-apple-macos.swiftinterface") {
		t.Errorf("selected path %q is not an arm64e macOS interface", p)
	}
}

// TestActiveDeveloperDirMatchesXcrun cross-checks the toolchain hint against
// the SDK xcrun itself reports, so the preference cannot drift from the
// compiler without a test noticing.
func TestActiveDeveloperDirMatchesXcrun(t *testing.T) {
	out, err := exec.Command("xcrun", "--sdk", "macosx", "--show-sdk-path").Output()
	if err != nil {
		SkipOrFail(t, "xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(out))
	dev := activeDeveloperDir()
	if dev == "" {
		t.Fatal("xcode-select -p reported no developer directory")
	}
	if !strings.HasPrefix(sdk, dev+"/") {
		t.Errorf("xcrun SDK %q is outside the developer directory %q reported by xcode-select", sdk, dev)
	}
}
