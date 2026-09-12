//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"testing"
)

// The F1 gates every case below runs.
const (
	classStaticGate          = "TestF1CoreAIClassStatic"
	classStaticOwnershipGate = "TestF1ClassStaticOwnershipIsObservable"
)

// TestF1CoreAIMutationTeeth is F1's mutation gate over the class-static call.
//
// The symbol axis is the one with teeth here, and it has one component F0's did
// not: the nominal letter. F0's target is a struct and mangles V; this one is a
// class and mangles C, and the two symbols are otherwise the same shape, so a
// mangler that wrote the wrong letter would produce a well-formed name for a
// declaration that does not exist. The third case is the backquote: swiftc
// prints the property as `default` because default is a Swift keyword, and a
// parser that kept the quotes mangles a nine-character identifier.
//
// The self-register axis runs as measurements, not teeth, for the same reason
// F0's did and with the same evidence: on this host the getter of
// AIModelCache.default answered identically with the class's own metatype, with
// zero, and with another type's metatype, and its disassembly never reads x20.
// A case here that reddened would mean the register had become live and the
// admission of the class-static shape needed revisiting.
func TestF1CoreAIMutationTeeth(t *testing.T) {
	host := os.Getenv(coreAIHostEnv)
	if host == "" {
		t.Skipf("SKIPPED, which is not evidence: set %s=user@host to a macOS 27 host with CoreAI "+
			"on it, and re-run. Nothing below can be established on a host that has no CoreAI.", coreAIHostEnv)
	}
	runRemoteTreeMutationTeeth(t, host, classStaticGate,
		[]treeMutation{
			{
				// The nominal letter. C is class and V is
				// struct, and this is the component the F0
				// slice never had to get right because its
				// target was a struct.
				name: "the class nominal letter written as a struct's",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ", &lib.symAIModelCacheDefault},`,
				new:  `{"$s15CoreAIDelegates12AIModelCacheV7defaultACvgZ", &lib.symAIModelCacheDefault},`,
			},
			{
				// The static Z dropped. What remains names an
				// instance getter of the same property of the
				// same class.
				name: "the static Z dropped from the class-static name",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ", &lib.symAIModelCacheDefault},`,
				new:  `{"$s15CoreAIDelegates12AIModelCacheC7defaultACvg", &lib.symAIModelCacheDefault},`,
			},
			{
				// The backquotes kept. This is the symbol a
				// parser that did not unquote the identifier
				// produces: the quoting is source syntax and
				// the identifier is seven characters, not nine.
				name: "the keyword name mangled with its backquotes",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ", &lib.symAIModelCacheDefault},`,
				new:  "{\"$s15CoreAIDelegates12AIModelCacheC9`default`ACvgZ\", &lib.symAIModelCacheDefault},",
			},
			{
				// The metadata accessor's nominal letter. The
				// accessor is a second symbol this call needs,
				// and a host that exports the getter and not
				// the accessor must be a refusal at Open rather
				// than a call made with a zero self register.
				name: "the metadata accessor's nominal letter written as a struct's",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s15CoreAIDelegates12AIModelCacheCMa", &lib.symMetadataCoreAIDelegatesAIModelCache},`,
				new:  `{"$s15CoreAIDelegates12AIModelCacheVMa", &lib.symMetadataCoreAIDelegatesAIModelCache},`,
			},
			{
				// The self kind. Caught by the gate's assertion
				// on the plan and not by a wrong value, which
				// is what the measurements below say it would
				// be: the plan must not quietly stop describing
				// a static call.
				name: "the class-static call declared to write no self register",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old: `var planAIModelCacheDefault = swiftcall.Plan{
	Symbol: "$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ",
	Self:   swiftcall.SelfMetatype,`,
				new: `var planAIModelCacheDefault = swiftcall.Plan{
	Symbol: "$s15CoreAIDelegates12AIModelCacheC7defaultACvgZ",
	Self:   swiftcall.SelfNone,`,
			},
			{
				// The dynamic type read the wrong way. The
				// differential compares the instance's type
				// name against Swift's reflection, so a wrapper
				// that named the wrong type would agree with
				// nothing. AIModel is a type of the same
				// process whose metadata this package already
				// resolves.
				name: "the instance's type named from the wrong metadata",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  "\tty, err := v.lib.runtime.ObjectType(v.object)",
				new:  "\tty, err := v.lib.runtime.TypeFromPointer(v.lib.symMetadataCoreAIRuntimeAIModel)",
			},
		},
		[]treeMutation{
			{
				// Measured, not a tooth. Written m0.R1*0 rather
				// than 0 so the acquisition above stays used and
				// the copy still compiles: a mutation that does
				// not build is a build error, not a result.
				name: "a zero metatype in the class's self register",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  "planAIModelCacheDefault.Execute(lib.symAIModelCacheDefault, m0.R1, 0, args)",
				new:  "planAIModelCacheDefault.Execute(lib.symAIModelCacheDefault, m0.R1*0, 0, args)",
			},
			{
				// Measured, not a tooth. Another type's
				// metatype, obtained the same way: a struct of
				// the same image whose accessor resolves there.
				// The plan's own Symbol field is left alone, so
				// the gate's assertion on it still passes and
				// what varies is only the word in the register.
				name: "another type's metatype in the class's self register",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  `{"$s15CoreAIDelegates12AIModelCacheCMa", &lib.symMetadataCoreAIDelegatesAIModelCache},`,
				new:  `{"$s15CoreAIDelegates21SpecializationOptionsVMa", &lib.symMetadataCoreAIDelegatesAIModelCache},`,
			},
		})
}

// TestF1CoreAIOwnershipMutationTeeth is the ownership gate F0 could not have.
//
// F0's result was a small-form String whose release was a no-op, so F0's
// release tooth was a measurement and F0 said so. This result is a class
// reference at +1 and swift_retainCount reports it, so both directions of the
// mistake are visible and both are teeth here: a dropped release leaves the
// count high, and a treat-the-result-as-+0 retain leaves it higher still.
//
// Each is caught by an assertion carrying the two numbers, not by a fault. That
// is deliberate: the gate proves the instrument moves before it credits the
// balanced case, so a mutation that stopped the count moving would redden the
// gate's own control rather than pass unnoticed.
func TestF1CoreAIOwnershipMutationTeeth(t *testing.T) {
	host := os.Getenv(coreAIHostEnv)
	if host == "" {
		t.Skipf("SKIPPED, which is not evidence: set %s=user@host to a macOS 27 host with CoreAI "+
			"on it, and re-run. Nothing below can be established on a host that has no CoreAI.", coreAIHostEnv)
	}
	runRemoteTreeMutationTeeth(t, host, classStaticOwnershipGate,
		[]treeMutation{
			{
				// The release the wrapper owes, dropped. The
				// count does not come back down and the gate
				// says by how much.
				name: "the release of the +1 class reference dropped",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  "\tv.lib.runtime.Release(v.object)\n\tv.object = 0\n\treturn nil\n}",
				new:  "\tv.object = 0 // the release the wrapper owes, dropped\n\treturn nil\n}",
			},
			{
				// The result treated as +0 and retained. This
				// is the mistake a binding makes when it assumes
				// a getter hands back a borrowed reference; the
				// count climbs at twice the rate.
				name: "the +1 result retained again as though it were +0",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  "\treturn &AIModelCache{lib: lib, gen: lib.gen, object: result.R1}, nil",
				new:  "\t_, _ = lib.runtime.Retain(result.R1)\n\treturn &AIModelCache{lib: lib, gen: lib.gen, object: result.R1}, nil",
			},
			{
				// The idempotence of Close. Without the zeroing
				// the second Close releases a second time, and
				// the gate's own second-Close check reads the
				// count going below where it started.
				name: "Close left repeatable, so a second one releases again",
				file: "internal/coreaidelegates/coreaidelegates.gen.go",
				old:  "\tv.lib.runtime.Release(v.object)\n\tv.object = 0\n\treturn nil\n}",
				new:  "\tv.lib.runtime.Release(v.object) // and no zeroing, so Close is repeatable\n\treturn nil\n}",
			},
		},
		nil)
}
