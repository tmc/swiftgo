//go:build darwin && arm64

package swiftcall

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNamedPlatformRefusal is the compatibility C5 tooth. Building a consumer
// of the carrier for an unsupported platform must fail with a message naming
// the required platform instead of undefined carrier symbols, and the refusal
// must be absent from the native darwin/arm64 build.
//
// The consumer is swiftruntime, a package that imports swiftcall and calls
// its functions. Cross-building it is the fixture-consumer build the
// compatibility contract names: a generated package imports swiftcall in the
// same way.
func TestNamedPlatformRefusal(t *testing.T) {
	root := moduleRoot(t)
	for _, tt := range []struct{ goos, goarch string }{
		{"darwin", "amd64"},
		{"linux", "arm64"},
	} {
		t.Run(tt.goos+"/"+tt.goarch, func(t *testing.T) {
			cmd := exec.Command("go", "build", "./swiftruntime")
			cmd.Dir = root
			cmd.Env = append(stripEnv(os.Environ(), "GOOS", "GOARCH", "CGO_ENABLED"),
				"GOOS="+tt.goos, "GOARCH="+tt.goarch, "CGO_ENABLED=0")
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("cross-build for %s/%s succeeded; the carrier must refuse unsupported platforms", tt.goos, tt.goarch)
			}
			if !strings.Contains(string(out), "requires darwin/arm64") {
				t.Fatalf("cross-build for %s/%s failed without naming the required platform:\n%s", tt.goos, tt.goarch, out)
			}
		})
	}

	// The refusal must be absent on darwin/arm64: the native build is green
	// and the refusal text is not part of it.
	cmd := exec.Command("go", "build", "./swiftruntime")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native darwin/arm64 build failed: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "requires darwin/arm64") {
		t.Fatalf("native build output contains the refusal:\n%s", out)
	}
	// The compiled package archive must not carry the refusal text either.
	// go build -x writes the archive under the build cache; the output file
	// here is a throwaway binary that links the carrier and its consumer.
	bin := filepath.Join(t.TempDir(), "consumer")
	cmd = exec.Command("go", "build", "-o", bin, "./swiftruntime")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native build to binary failed: %v\n%s", err, out)
	}
	if data, err := os.ReadFile(bin); err != nil {
		t.Fatal(err)
	} else if strings.Contains(string(data), "requires darwin/arm64") {
		t.Fatal("the darwin/arm64 consumer binary contains the platform refusal")
	}
}

// moduleRoot returns the swiftgo module root, the parent of this package's
// directory.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(dir)
}

// stripEnv removes every named variable from env.
func stripEnv(env []string, names ...string) []string {
	drop := make(map[string]bool, len(names))
	for _, n := range names {
		drop[n] = true
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		name := entry
		if i := strings.Index(entry, "="); i >= 0 {
			name = entry[:i]
		}
		if !drop[name] {
			out = append(out, entry)
		}
	}
	return out
}
