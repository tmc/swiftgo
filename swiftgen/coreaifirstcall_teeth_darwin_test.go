//go:build darwin && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// coreAIHostEnv names the ssh destination of a macOS 27 host that has CoreAI.
// There is no such host to run against by default and there is no way to fake
// one, so the F0 teeth are the only ones in this package that need an address
// handed to them.
const coreAIHostEnv = "SWIFTGO_COREAI_HOST"

// firstCallGate is the gate every case below runs.
const firstCallGate = "TestF0CoreAIFirstCall"

// TestF0CoreAIMutationTeeth is F0's mutation gate over the first CoreAI call.
//
// It is split in two because the four axes the slice was asked to put teeth on
// do not all bite here, and pretending otherwise would be the worse outcome. The
// symbol axis bites hard: the extension-context component and the static Z are
// each load-bearing, and dropping either names a declaration that does not
// exist, which the image says so by refusing to resolve it. The self-register
// axis does not bite at all on this shape, and that is not a hole in the gate —
// it is the measurement the slice rests on, that a static member of a
// non-generic struct never reads the register. So those cases run as
// measurements: they must still PASS, and a case that suddenly reddened would
// mean the register had become live and the whole admission needed revisiting.
//
// The String-release axis is in the second list for a third reason, recorded in
// [internal/coreaidelegates] TestF0ResultStorageFormIsRecorded: the value comes
// back as a small-form String with no object at all, so the release is a no-op
// and deleting it changes nothing. The tooth with teeth over that axis is B3b's
// "release of the +1 result dropped", against a fixture String that is
// heap-allocated on purpose.
func TestF0CoreAIMutationTeeth(t *testing.T) {
	host := os.Getenv(coreAIHostEnv)
	if host == "" {
		t.Skipf("SKIPPED, which is not evidence: set %s=user@host to a macOS 27 host with CoreAI "+
			"on it, and re-run. Nothing below can be established on a host that has no CoreAI.", coreAIHostEnv)
	}
	runRemoteTreeMutationTeeth(t, host, firstCallGate,
		[]treeMutation{
			{
				// The extension-context component dropped. The
				// symbol stays well-formed and names
				// CoreAIRuntime.AIModel.deviceArchitectureName
				// as though it were written in AIModel's own
				// module, which is a declaration that does not
				// exist. This is the mutation a mangler that
				// keyed the component on "is an extension" or
				// spelled the module out in full would make.
				name: "the extension-context component dropped from the mangled name",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`,
				new:  `{"$s13CoreAIRuntime7AIModelV22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`,
			},
			{
				// The static Z dropped, which is the other half
				// of what this slice added to the mangler. What
				// remains names an instance getter of the same
				// property, on the same type, in the same
				// extension.
				name: "the static Z dropped from the mangled name",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`,
				new:  `{"$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvg", &lib.symAIModelDeviceArchitectureName},`,
			},
			{
				// The word substitution spelled out in full.
				// 0A11AIDelegates back-references Core from
				// CoreAIRuntime; 15CoreAIDelegates is the same
				// module written whole, and it resolves to
				// nothing.
				name: "the module written whole instead of word-substituted",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`,
				new:  `{"$s13CoreAIRuntime7AIModelV15CoreAIDelegatesE22deviceArchitectureNameSSvgZ", &lib.symAIModelDeviceArchitectureName},`,
			},
			{
				// The self kind changed. This one is caught by
				// the gate's assertion on the plan and not by a
				// wrong value -- the value is the same either
				// way, which is exactly what the measurements
				// below say -- and it is here so that the plan
				// cannot quietly stop describing a static call.
				name: "the call declared to write no self register",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				// Anchored on the plan's own Symbol line rather
				// than on the Self line alone: F1 added a second
				// static call to this package, so "Self:
				// swiftcall.SelfMetatype," now occurs twice and
				// the first occurrence is the other plan's. A
				// mutation that landed on the wrong plan would
				// leave this gate green and be credited as a
				// tooth with no teeth.
				old: `var planAIModelDeviceArchitectureName = swiftcall.Plan{
	Symbol: "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ",
	Self:   swiftcall.SelfMetatype,`,
				new: `var planAIModelDeviceArchitectureName = swiftcall.Plan{
	Symbol: "$s13CoreAIRuntime7AIModelV0A11AIDelegatesE22deviceArchitectureNameSSvgZ",
	Self:   swiftcall.SelfNone,`,
			},
		},
		[]treeMutation{
			{
				// Measured, not a tooth. The self register is
				// dead for a static member of a non-generic
				// struct, so a zero there changes nothing. The
				// case runs to say so on the real target rather
				// than to infer it from a fixture.
				name: "a zero metatype in the self register",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				// Written m0.R1*0 rather than 0 so that the
				// acquisition above it stays used and the copy
				// still compiles: a mutation that does not build
				// is a build error, not a result. The word in
				// the register is zero either way.
				old: "planAIModelDeviceArchitectureName.Execute(lib.symAIModelDeviceArchitectureName, m0.R1, 0, args)",
				new: "planAIModelDeviceArchitectureName.Execute(lib.symAIModelDeviceArchitectureName, m0.R1*0, 0, args)",
			},
			{
				// Measured, not a tooth. Another type's
				// metatype, obtained the same way this one is:
				// CoreAIDelegates.SpecializationOptions is a
				// struct of the same image whose metadata
				// accessor resolves there. If the register were
				// live this would answer with something else or
				// fault.
				name: "another type's metatype in the self register",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s13CoreAIRuntime7AIModelVMa", &lib.symMetadataCoreAIRuntimeAIModel},`,
				new:  `{"$s15CoreAIDelegates21SpecializationOptionsVMa", &lib.symMetadataCoreAIRuntimeAIModel},`,
			},
			{
				// Measured, not a tooth, and the reason is the
				// value rather than the code: a four-byte name
				// is a small-form String with no object, so the
				// release is a no-op. B3b holds this axis
				// against a heap-allocated fixture String.
				name: "the String release dropped",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old: `	if err := ret.Release(); err != nil {
		return "", fmt.Errorf("coreaidelegates: AIModelDeviceArchitectureName: release result: %w", err)
	}
`,
				new: "",
			},
		})
}

// runRemoteTreeMutationTeeth is [runTreeMutationTeeth] for a gate that cannot
// run on this host.
//
// The tree is copied and mutated here, on DEV, exactly as the local teeth do
// it: a tar copy, never a checkout, so nothing can reach the tree being
// shipped. What differs is where the gate runs. The macOS 27 host has no Go
// toolchain, so the copy is compiled here into a test binary -- darwin/arm64
// either way, and the packages are cgo-free -- and only the binary crosses.
// Nothing is edited there and no repository is checked out there.
//
// teeth must redden. measurements must not: each of those is a case whose
// outcome is the finding, and one that changed would mean a measurement this
// slice rests on had stopped holding.
func runRemoteTreeMutationTeeth(t *testing.T, host, gate string, teeth, measurements []treeMutation) {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Fatalf("ssh is not installed, so the gate cannot be run on %s and a skip here is not evidence", host)
	}

	control := copyRepoTree(t, root)
	out, ok := runRemoteGate(t, host, control, gate, "control")
	if !ok {
		t.Fatalf("null control RED: an unmutated copy of the tree does not pass %s on %s, "+
			"so no case below proves anything:\n%s", gate, host, out)
	}
	if !strings.Contains(out, "=== RUN   "+gate) {
		t.Fatalf("null control never ran %s on %s:\n%s", gate, host, out)
	}
	t.Logf("null control GREEN on %s", host)

	run := func(m treeMutation, tag string) string {
		dir := copyRepoTree(t, root)
		path := filepath.Join(dir, filepath.FromSlash(m.file))
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), m.old) {
			t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", m.file, m.old)
		}
		mutated := strings.Replace(string(src), m.old, m.new, 1)
		if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		// The artifact is re-read off disk before anything is believed:
		// a rewrite that never landed makes an untested decision look
		// tested. An empty replacement is checked by absence instead.
		check, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case m.new == "" && strings.Contains(string(check), m.old):
			t.Fatalf("the deletion of %q is not in the file on disk", m.old)
		case m.new != "" && !strings.Contains(string(check), m.new):
			t.Fatalf("mutation %q is not in the file on disk", m.new)
		}
		out, ok := runRemoteGate(t, host, dir, gate, tag)
		if treeGateNeverRan(out, gate) {
			t.Fatalf("the mutated tree never reached %s on %s, so this is a build or transport failure "+
				"rather than a result:\n%s", gate, host, out)
		}
		if ok {
			return "PASSED"
		}
		return "FAILED"
	}

	for i, m := range teeth {
		t.Run("tooth/"+m.name, func(t *testing.T) {
			verdict := run(m, fmt.Sprintf("tooth%d", i))
			if verdict == "PASSED" {
				t.Fatalf("%s still passed against the mutated tree, so it has no teeth", gate)
			}
			t.Log("caught, by an assertion or a refusal inside the gate")
		})
	}
	for i, m := range measurements {
		t.Run("measurement/"+m.name, func(t *testing.T) {
			verdict := run(m, fmt.Sprintf("measure%d", i))
			if verdict == "FAILED" {
				t.Fatalf("%s went RED under %q. This case is a measurement, not a tooth: it is here because "+
					"the mutated word is not read on this shape, and a red says it now is.", gate, m.name)
			}
			t.Logf("%s still passed, which is the measurement: the mutated word is not read on this call", gate)
		})
	}
}

// runRemoteGate compiles one package's tests out of a copy of the tree and runs
// the resulting binary on host.
func runRemoteGate(t *testing.T, host, dir, gate, tag string) (string, bool) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "f0-"+tag+".test")
	build := exec.Command("go", "test", "-c", "-o", bin, "./internal/coreaidelegates/")
	build.Dir = dir
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=darwin", "GOARCH=arm64")
	if out, err := build.CombinedOutput(); err != nil {
		// Spelled the way the local runner spells it, so that
		// treeGateNeverRan rejects it rather than crediting it as a
		// caught mutation.
		return fmt.Sprintf("[build failed]\n%s\n%v", out, err), false
	}
	remote := "~/tmp/swiftgo-f0-teeth"
	if out, err := exec.Command("ssh", host, "mkdir -p "+remote).CombinedOutput(); err != nil {
		t.Fatalf("ssh %s: %v\n%s", host, err, out)
	}
	name := "f0-" + tag + ".test"
	if out, err := exec.Command("scp", "-q", bin, host+":"+remote+"/"+name).CombinedOutput(); err != nil {
		t.Fatalf("scp to %s: %v\n%s", host, err, out)
	}
	cmd := exec.Command("ssh", host,
		"cd "+remote+" && ./"+name+" -test.v -test.run '^"+gate+"$'; code=$?; rm -f "+name+"; exit $code")
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}
