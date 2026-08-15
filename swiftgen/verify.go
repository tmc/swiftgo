package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// A Reporter is the part of *testing.T that [Verify] uses. Taking an interface
// keeps this package out of the testing import graph while letting a generated
// test pass its *testing.T straight through.
type Reporter interface {
	Helper()
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
	Skipf(format string, args ...any)
}

// A Config says how to compile and run a Swift program that imports the bound
// module.
type Config struct {
	// Module is the Swift module to import.
	Module string
	// Flags are extra swiftc flags, such as -I, -L and -l for a library
	// outside the SDK.
	Flags []string
	// Env are extra environment entries for the compiled program, such as
	// DYLD_LIBRARY_PATH.
	Env []string
}

// A Case is one differential comparison: a Swift expression and the Go binding
// that is supposed to compute the same value.
type Case struct {
	// Name identifies the case in a failure message.
	Name string
	// Swift is an expression whose printed value is the expectation.
	Swift string
	// Go returns the Go binding's result, formatted as Swift prints it.
	Go func() string
}

// Verify runs every case's Swift expression in one compiled Swift program and
// requires each Go result to equal the Swift one.
//
// The Swift side is the expectation on purpose. A generated binding checked
// against a number written into the test by the same process that generated the
// binding proves only that the process is self-consistent, which is the
// specification's section 3.2: a wrong ABI decision returns a plausible integer
// rather than faulting.
func Verify(r Reporter, cfg Config, cases []Case) {
	r.Helper()
	if len(cases) == 0 {
		r.Fatalf("no differential cases; a test that compares nothing cannot fail")
	}
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		r.Skipf("swiftc not installed")
		return
	}

	dir, err := os.MkdirTemp("", "swiftgen-verify")
	if err != nil {
		r.Fatalf("temp dir: %v", err)
		return
	}
	defer os.RemoveAll(dir)

	var src strings.Builder
	fmt.Fprintf(&src, "import %s\n", cfg.Module)
	for _, c := range cases {
		fmt.Fprintf(&src, "print(%s)\n", c.Swift)
	}
	// Top-level code is accepted only in a file named main.swift.
	prog := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(prog, []byte(src.String()), 0o644); err != nil {
		r.Fatalf("write swift program: %v", err)
		return
	}

	bin := filepath.Join(dir, "expect")
	args := append(append([]string{}, cfg.Flags...), "-o", bin, prog)
	if out, err := exec.Command(swiftc, args...).CombinedOutput(); err != nil {
		r.Fatalf("swiftc %s: %v\n%s\n--- program ---\n%s",
			strings.Join(args, " "), err, out, src.String())
		return
	}

	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), cfg.Env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("run swift expectations: %v\n%s", err, out)
		return
	}

	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		r.Fatalf("swift printed %d lines for %d cases; the expectations and the "+
			"cases are not aligned, so no comparison below is trustworthy\n%s",
			len(lines), len(cases), out)
		return
	}
	for i, c := range cases {
		got := c.Go()
		if got != lines[i] {
			r.Errorf("%s: Go = %s, Swift = %s", c.Name, got, lines[i])
		}
	}
}

// sampleInt is the Int argument used at parameter position i in row r. The
// positions differ from each other so that two arguments delivered to the wrong
// registers produce a wrong number rather than the right one, and row 1 negates
// row 0 so that a sign-extension mistake is visible.
func sampleInt(r, i int) int {
	v := 3 + 7*i
	if r == 1 {
		return -v
	}
	return v
}

// sampleBool is the Bool argument used at parameter position i in row r. It
// alternates by position so that swapped arguments change the result, and the
// two rows disagree at every position.
func sampleBool(r, i int) bool {
	return (r+i)%2 == 0
}

// sampleRows is how many argument rows each binding is compared on.
const sampleRows = 6

func sampleFloat(row, i int) string {
	switch row {
	case 0:
		return strconv.FormatFloat(1.25+float64(i)/2, 'f', -1, 64)
	case 1:
		return strconv.FormatFloat(-2.5-float64(i)/2, 'f', -1, 64)
	case 2:
		return "0.0"
	case 3:
		return "-0.0"
	case 4:
		return "Double.infinity"
	default:
		return "Double.nan"
	}
}

// sampleFloatLane is the Float sample for one vector lane, spelled for Swift
// and for Go. It follows sampleFloat's rows so the edge cases a scalar Float is
// compared on reach a lane too, spelled at Float rather than Double width.
func sampleFloatLane(row, i int) (swift, goLit string) {
	switch row {
	case 4:
		return "Float.infinity", "float32(math.Inf(1))"
	case 5:
		return "Float.nan", "float32(math.NaN())"
	case 3:
		return "-0.0", "float32(math.Copysign(0, -1))"
	default:
		return sampleFloat(row, i), "float32(" + sampleGoFloat(row, i) + ")"
	}
}

func sampleGoFloat(row, i int) string {
	switch row {
	case 0:
		return strconv.FormatFloat(1.25+float64(i)/2, 'f', -1, 64)
	case 1:
		return strconv.FormatFloat(-2.5-float64(i)/2, 'f', -1, 64)
	case 2:
		return "0.0"
	case 3:
		return "math.Copysign(0, -1)"
	case 4:
		return "math.Inf(1)"
	default:
		return "math.NaN()"
	}
}
