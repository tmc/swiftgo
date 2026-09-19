package swiftgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	// Imports replaces Module as what the Swift program imports, when the
	// module the interface describes is not the module a client may import.
	// CoreAIDelegates is such a module: swiftc refuses "import
	// CoreAIDelegates" with "module 'CoreAIDelegates' is an implementation
	// detail of 'CoreAI'; import 'CoreAI' instead", and the declaration is
	// reached through the umbrella that re-exports it. Empty means Module.
	Imports []string
	// Flags are extra swiftc flags, such as -I, -L and -l for a library
	// outside the SDK.
	Flags []string
	// Env are extra environment entries for the compiled program, such as
	// DYLD_LIBRARY_PATH.
	Env []string
	// Preamble is Swift source placed after the imports and before the
	// expectations. It exists for one shape: a value of @objc protocol
	// type has no literal, and the Swift side of such a row needs a TYPE
	// that conforms, which no expression can declare. Every other shape
	// spells its value inline and leaves this empty.
	//
	// It is part of the oracle program and so part of what the oracle
	// binary is cached under.
	Preamble string
	// Disagree inverts the comparison: every case must DIFFER from its
	// Swift expectation. It exists for one negative control. A bound
	// hash(into:) answers Hasher.finalize(), and Hasher is seeded per
	// process from random bytes unless SWIFT_DETERMINISTIC_HASHING was set
	// when libswiftCore loaded; the generated hash differential runs with
	// Disagree when that variable is absent, so that agreement — which
	// then means the Go side is not reading a hash at all — is the
	// failure. A collision between two 128-bit seeds is not a case this
	// reads as a defect.
	Disagree bool
	// DisagreeReason names, in a failure message, why the two sides were
	// required to differ. Disagreement was the hash contract before it was
	// anything else, so an empty value keeps that wording rather than
	// making every generated hash differential carry a literal saying what
	// it already said.
	DisagreeReason string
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
	imports := cfg.Imports
	if len(imports) == 0 {
		imports = []string{cfg.Module}
	}
	for _, m := range imports {
		fmt.Fprintf(&src, "import %s\n", m)
	}
	if cfg.Preamble != "" {
		src.WriteString(cfg.Preamble)
		if !strings.HasSuffix(cfg.Preamble, "\n") {
			src.WriteString("\n")
		}
	}
	// One case is one output line even when its value is a multiline String,
	// and an empty value still has a non-empty frame. Hex is deliberately
	// implemented in the Swift standard library: importing another module
	// here would make the oracle depend on more than the package under test.
	src.WriteString(`
func swiftgoVerifyFrame<T>(_ value: T) -> String {
    let body = String(describing: value).utf8.map { byte in
        let digits = String(byte, radix: 16)
        return byte < 16 ? "0" + digits : digits
    }.joined()
    return "swiftgo:" + body
}
`)
	for _, c := range cases {
		fmt.Fprintf(&src, "print(swiftgoVerifyFrame(%s))\n", c.Swift)
	}
	// Top-level code is accepted only in a file named main.swift.
	prog := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(prog, []byte(src.String()), 0o644); err != nil {
		r.Fatalf("write swift program: %v", err)
		return
	}

	// The oracle is compiled once per (program, flags, compiler) and kept.
	// A mutation tooth rewrites the GO binding and leaves this program
	// untouched, so the tagged suite otherwise recompiles an identical
	// Swift file for every case. The binary is cached; it is still RUN
	// every time, so the oracle executes against the live library rather
	// than against a remembered answer. Caching the OUTPUT would be
	// faster and would be wrong: it would let a stale expectation pass
	// for a measurement.
	bin, err := oracleBinary(swiftc, src.String(), cfg.Flags, prog, dir)
	if err != nil {
		r.Fatalf("%v\n--- program ---\n%s", err, src.String())
		return
	}

	// Read the frames from stdout alone. The oracle links Foundation, and
	// CoreFoundation writes to stderr on its own account: a URL with no
	// scheme makes it log "CFURLResourceIsReachable failed because it was
	// passed a URL which has no scheme" once per call. CombinedOutput
	// interleaved those lines into the frame stream, and because the two
	// streams are buffered independently one of them landed inside a
	// frame -- so the count guard below fired on 26 extra lines, and a
	// splice that had happened to keep the count would have shifted every
	// expectation after it onto the wrong case. Measured 2026-09-19, when
	// the differential began building URLs from strings.
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), cfg.Env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		r.Fatalf("run swift expectations: %v\n%s%s", err, stdout.Bytes(), stderr.Bytes())
		return
	}
	out := stdout.Bytes()

	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != len(cases) {
		r.Fatalf("swift printed %d lines for %d cases; the expectations and the "+
			"cases are not aligned, so no comparison below is trustworthy\n%s",
			len(lines), len(cases), out)
		return
	}
	for i, c := range cases {
		const prefix = "swiftgo:"
		if !strings.HasPrefix(lines[i], prefix) {
			r.Fatalf("swift expectation %d has invalid frame %q", i, lines[i])
			return
		}
		wantBytes, err := hex.DecodeString(strings.TrimPrefix(lines[i], prefix))
		if err != nil {
			r.Fatalf("swift expectation %d has invalid hex frame %q: %v", i, lines[i], err)
			return
		}
		got := c.Go()
		want := string(wantBytes)
		if cfg.Disagree {
			if got == want {
				reason := cfg.DisagreeReason
				if reason == "" {
					reason = "two processes that were not given one Hasher seed"
				}
				r.Errorf("%s: Go = %s equals Swift = %s in %s", c.Name, got, want, reason)
			}
			continue
		}
		if got != want {
			r.Errorf("%s: Go = %s, Swift = %s", c.Name, got, want)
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

// sampleString is the String argument used at parameter position i in row r.
//
// The rows are chosen for the two facts a String argument turns on. Storage:
// a String of at most fifteen UTF-8 bytes lives inline in the sixteen-byte
// value and owns nothing, and a longer one lives on the heap and is reference
// counted, so rows 1 and 2 sit on either side of that boundary and row 5 is
// far past it. Text: Go strings are UTF-8 bytes and Swift's String is not a
// byte sequence, so rows 3 and 4 carry a combining mark and an astral-plane
// scalar, which a round trip that truncates at a byte boundary cannot
// reproduce.
//
// The position is spelled as a trailing digit so that two String arguments
// delivered to the wrong registers are different text, and so that it does not
// move a row off its byte-count boundary.
func sampleString(r, i int) string {
	d := strconv.Itoa(i)
	switch r {
	case 0:
		// Empty at position 0: sixteen bytes with no text at all.
		return strings.Repeat(d, i)
	case 1:
		return "small-" + d + "-inlines" // 15 bytes, the inline maximum
	case 2:
		return "large-" + d + "-heapishh" // 16 bytes, the first heap-backed size
	case 3:
		// A combining acute after e, twice, landing on 15 bytes: the
		// inline form carrying scalars that are not one byte each.
		return "e\u0301cole-cafe\u0301" + d
	case 4:
		// Two astral-plane scalars, four UTF-8 bytes each.
		return "\U0001F600\U0001D11E" + d
	default:
		// Long, and multi-byte throughout, so a heap-backed String is
		// read back scalar for scalar rather than prefix for prefix.
		return strings.Repeat("héllo-\U0001F600-", 8) + d
	}
}

// swiftStringLiteral renders a Go string as a Swift string literal. Swift
// source is UTF-8, so every printable scalar is written out as itself; control
// characters and the characters that would end the literal are escaped.
func swiftStringLiteral(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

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
		// Swift's Double.nan is the quiet NaN 0x7ff8000000000000, while
		// Go's math.NaN() is 0x7ff8000000000001. Both print as NaN and
		// both compare unequal to themselves, so every equality row
		// agreed and the difference stayed invisible -- until a row
		// hashed the value. Double.hash(into:) hashes the bit pattern,
		// so the two spellings must disagree. Name the same NaN Swift
		// names.
		return "math.Float64frombits(0x7ff8000000000000)"
	}
}

// Balance runs a loop that owns nothing when it finishes and a deliberately
// leaking control of the same size, and requires the first to leave far fewer
// malloc blocks behind than the second.
//
// The control is not decoration. A correct value comes back whether or not the
// call released what it borrowed, so nothing a differential compares can see a
// missing release; only the footprint can. And a footprint measurement that
// cannot see a leak it was handed cannot vouch for the absence of one it was
// not, so the leaking loop runs first as the calibration and the balanced loop
// is judged against it.
//
// An absolute threshold does not work: the process allocates for its own
// reasons while the loops run, and that ambient growth is large enough to
// swamp a small leak. The comparison is what is stable.
//
// Neither does a single window, and that is what [balanceWindows] is for. The
// ambient growth does not arrive smoothly. On a host whose allocator carves in
// chunks it arrives as one to five steps of 512 or 1536 blocks, flat on both
// sides, at offsets that move from run to run — measured, and larger than a
// tenth of the cycle count it was being compared against. What separates it
// from a leak is not its size but its shape: a leak is paid for by the cycles,
// so it is present in every window, while a chunk is present in a few. So each
// loop is measured in several consecutive windows and judged on the smallest,
// which is the growth the cycles actually cost.
func Balance(r Reporter, n int, balanced, leaking func(n int)) {
	r.Helper()
	if n < balanceWindows {
		r.Fatalf("balance loop of %d cycles measures nothing in %d windows", n, balanceWindows)
		return
	}
	if _, err := LiveBlocks(); err != nil {
		r.Skipf("live block count unavailable: %v", err)
		return
	}
	window := n / balanceWindows
	// The first pass warms whatever the allocator and the runtime grow on
	// the way in, so the baseline is a steady state rather than start-up.
	balanced(window)
	balancedGrowth, balancedPer := floorGrowth(r, window, balanced)
	leakedGrowth, leakedPer := floorGrowth(r, window, leaking)

	if leakedGrowth-balancedGrowth < window/2 {
		r.Fatalf("leaking %d values grew the heap by %d blocks against %d balanced, "+
			"over %d windows: leaking=%v balanced=%v; "+
			"the measurement cannot see a leak it was handed, so it cannot see one it was not",
			window, leakedGrowth, balancedGrowth, balanceWindows, leakedPer, balancedPer)
		return
	}
	if balancedGrowth > footprintBound(window) {
		r.Errorf("balanced loop grew the heap by %d blocks in every one of %d windows of %d cycles, "+
			"want under %d; per-window growth was %v, and deliberately leaking grew it by %d",
			balancedGrowth, balanceWindows, window, footprintBound(window), balancedPer, leakedGrowth)
	}
}

// Footprint requires that loop, run for a total of n cycles, leaves behind no
// more malloc blocks than its own cycles can account for, and reports the
// growth it measured: the floor over the windows, and every window's growth.
//
// It is [Balance] without the leaking control, for a caller that calibrates
// its instrument some other way -- typically by building a deliberate leak of
// its own and checking that the same counter sees it. Such a caller still
// needs a discriminator for the balanced side, and the thing that separates
// ambient growth from a leak is not a fixed bound on one window. Ambient
// growth arrives in chunks of 512 or 1536 blocks at offsets that move from run
// to run, measured on this repository's hosts at up to 5634 blocks in a single
// window -- larger than a tenth of every cycle count these gates use, so a
// bound of n/10 on one window reports a chunk as a leak whenever the host is
// busy enough to grow one. What a leak cannot do is miss a window: the cycles
// pay for it every time. So the judgment is the floor, and the bound scales
// with the window rather than with whatever the machine was doing.
//
// Warming is part of the measurement, not a courtesy: the first pass grows
// whatever the allocator and the runtime grow on the way in, and a baseline
// taken before it measures start-up.
func Footprint(r Reporter, n int, loop func(n int)) (floor int, per []int) {
	r.Helper()
	if n < balanceWindows {
		r.Fatalf("footprint loop of %d cycles measures nothing in %d windows", n, balanceWindows)
		return 0, nil
	}
	if _, err := LiveBlocks(); err != nil {
		r.Skipf("live block count unavailable: %v", err)
		return 0, nil
	}
	window := n / balanceWindows
	loop(window)
	floor, per = floorGrowth(r, window, loop)
	if floor > footprintBound(window) {
		r.Errorf("loop grew the heap by %d blocks in every one of %d windows of %d cycles, "+
			"want under %d; per-window growth was %v",
			floor, balanceWindows, window, footprintBound(window), per)
	}
	return floor, per
}

// footprintBound is the largest floor growth a loop that owns nothing when it
// finishes may show over a window of the given size.
//
// A twentieth is not a tolerance for noise -- the floor has already removed
// the noise this measurement knows about. It is the resolution: a leak of one
// block per cycle grows the window by the whole window, so anything this gate
// is built to catch clears the bound by more than an order of magnitude, and
// the room left under it is for the block or two a loop may legitimately
// retain per window without retaining them per cycle.
func footprintBound(window int) int { return window / 20 }

// balanceWindows is how many consecutive windows each loop is measured in.
//
// It is a floor over windows, so one clean window is enough to establish that
// the cycles cost nothing, and the number only has to be large enough that a
// clean window occurs. Eight is what the measured chunk behaviour asks for:
// twelve consecutive windows on the host that grows chunks at all held six
// zeros, and windows a twentieth of that size held twelve.
const balanceWindows = 8

// floorGrowth measures loop in [balanceWindows] consecutive windows of the
// given size and reports the smallest growth and every growth it saw.
//
// The smallest is the answer because growth the cycles pay for cannot be
// absent from a window; anything a window escapes was not bought by its
// cycles. Returning the whole list too is not decoration: a floor alone cannot
// be told from a run where nothing happened, and the failure messages are read
// on hosts nobody can attach to.
func floorGrowth(r Reporter, window int, loop func(n int)) (int, []int) {
	r.Helper()
	per := make([]int, 0, balanceWindows)
	floor := 0
	for w := 0; w < balanceWindows; w++ {
		g := blockGrowth(r, func() { loop(window) })
		per = append(per, g)
		if w == 0 || g < floor {
			floor = g
		}
	}
	return floor, per
}

// blockGrowth reports how many malloc blocks f leaves behind.
func blockGrowth(r Reporter, f func()) int {
	r.Helper()
	runtime.GC()
	before, err := LiveBlocks()
	if err != nil {
		r.Fatalf("live blocks: %v", err)
		return 0
	}
	f()
	runtime.GC()
	after, err := LiveBlocks()
	if err != nil {
		r.Fatalf("live blocks: %v", err)
		return 0
	}
	return after - before
}

// oracleBinary compiles prog and returns the executable, reusing a cached
// build of the same program, flags and compiler.
//
// The key includes the flags verbatim, which is what makes this sound for the
// fixture: internal/fixture publishes its build into a directory named for the
// hash of fixture.swift, so a changed fixture changes the -I/-L paths and
// therefore the key. For a caller pointing at a system framework the key does
// not track the library, only the compiler; that is the same exposure the
// uncached code had, since a framework that changed under a running suite
// would have been picked up mid-run either way.
func oracleBinary(swiftc, program string, flags []string, prog, dir string) (string, error) {
	version, err := exec.Command(swiftc, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("swiftc --version: %w", err)
	}
	sum := sha256.New()
	sum.Write([]byte(program))
	for _, f := range flags {
		sum.Write([]byte(f))
		sum.Write([]byte{0})
	}
	sum.Write(version)
	key := hex.EncodeToString(sum.Sum(nil))[:24]

	cached := filepath.Join(os.TempDir(), "swiftgo-oracle-"+key)
	bin := filepath.Join(cached, "expect")
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}

	tmp, err := os.MkdirTemp(os.TempDir(), "swiftgo-oracle-building-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	built := filepath.Join(tmp, "expect")
	args := append(append([]string{}, flags...), "-o", built, prog)
	if out, err := exec.Command(swiftc, args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("swiftc %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	if err := os.Rename(tmp, cached); err != nil {
		if _, statErr := os.Stat(bin); statErr == nil {
			return bin, nil
		}
		return "", fmt.Errorf("publish oracle: %w", err)
	}
	return bin, nil
}

// nonFiniteGoArgs reports whether args, the Go argument text the sample table
// emits for one row, names an infinity or a NaN.
//
// It is keyed to the spellings [sampleGoFloat] and [sampleFloatLane] produce
// and to nothing else, so a new non-finite spelling must be added here too.
// The liveness test below is what needs the answer: it decides that a value
// did not come back by rendering it and looking for "", "nan", "inf" or
// "-inf", and that inference holds only while no input can produce one of
// those. A receiver built from math.Inf(1) answers inf correctly.
func nonFiniteGoArgs(args string) bool {
	for _, spelling := range []string{
		"math.Inf(",
		"math.NaN()",
		// Swift's own quiet NaN, which sampleGoFloat names by bits.
		"math.Float64frombits(0x7ff8",
	} {
		if strings.Contains(args, spelling) {
			return true
		}
	}
	return false
}
