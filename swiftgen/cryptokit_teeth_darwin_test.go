//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK1CryptoKitMutationTeeth is K1's gate over the first framework call in
// this repository whose target is on THIS host.
//
// The F0 and F1 CoreAI teeth build a mutated tree here and run it on a macOS 27
// host over ssh, because CoreAI exists nowhere else. These do not: CryptoKit
// ships with macOS, so every case below runs locally, against a tar copy of the
// working tree — never a checkout — with the null control first.
//
// The four cases are the four ways the K1 result could be wrong while every
// symbol still resolves and the package still compiles:
//
//   - the answer does not come from the callee at all,
//   - it comes from the callee, but the wrong one,
//   - it comes from an address nothing resolved,
//   - the enum's nominal letter is written as a struct's.
//
// Which are caught by an assertion on a number and which by a fault is logged
// per case by the runner, because it is a property of the runtime rather than
// of the mutation. The first two are assertions with numbers, which is what a
// differential is for; the last two cannot be, because a call that never
// resolves has no number to disagree about.
func TestK1CryptoKitMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			// The hazard the whole family exists against. byteCount
			// is a compile-time constant, so a binding that dropped
			// the call and returned 32 agrees with Swift about
			// SHA256Digest and is wrong about SHA384Digest. The
			// result is kept named -- multiplied by zero rather
			// than discarded -- because a mutant that fails to
			// build is rejected, not a red, and "declared and not
			// used: result" is exactly that.
			name: "a hardcoded byteCount that ignores the callee",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK1CryptoKitFamilyAgreesWithSwift",
			old: "\tresult, err := planSHA384DigestByteCount.Execute(lib.symSHA384DigestByteCount, m0.R1, 0, args)\n" +
				"\tif err != nil {\n\t\tpanic(fmt.Sprintf(\"cryptokit: SHA384DigestByteCount: %v\", err))\n\t}\n" +
				"\treturn int(result.R1), nil",
			new: "\tresult, err := planSHA384DigestByteCount.Execute(lib.symSHA384DigestByteCount, m0.R1, 0, args)\n" +
				"\tif err != nil {\n\t\tpanic(fmt.Sprintf(\"cryptokit: SHA384DigestByteCount: %v\", err))\n\t}\n" +
				"\treturn 32 + int(result.R1)*0, nil // the callee's answer discarded for a constant",
		},
		{
			// The wrong declaration of the right shape. Both
			// symbols exist, both resolve, and the call returns a
			// plausible integer -- 48 where 32 was meant. Nothing
			// but the differential separates them, and the plan's
			// own Symbol field is untouched so the symbol assertion
			// in the gate does not see it either.
			name: "the wrong digest's symbol resolved under the right name",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK1CryptoKitFamilyAgreesWithSwift",
			old:  "{\"$s9CryptoKit12SHA256DigestV9byteCountSivgZ\", &lib.symSHA256DigestByteCount},",
			new:  "{\"$s9CryptoKit12SHA384DigestV9byteCountSivgZ\", &lib.symSHA256DigestByteCount},",
		},
		{
			// Plan 013 admits SymmetricKeySize only with declaration-specific
			// valid samples. Mutate the newly sampled getter itself so the
			// generated differential must disagree on 128, 192, and 256; a
			// presence-only sample gate cannot catch this.
			name: "the sampled SymmetricKeySize getter returns the next bit count",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestDifferential",
			old:  "\treturn int(result.R1), nil\n}\n\n// Close ends this value's life, exactly once.",
			new:  "\treturn int(result.R1) + 1, nil\n}\n\n// Close ends this value's life, exactly once.",
		},
		{
			// Resolution failure demoted to nothing. Open still
			// dlopens the image and still succeeds, so the handle
			// is live and check() passes, but every symbol is left
			// null and called anyway. This is the shape a generated
			// package would have if it treated dlsym as advisory.
			name: "the resolution failure dropped, so a null symbol is called anyway",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK1CryptoKitFamilyAgreesWithSwift",
			old: "\t\t} else {\n\t\t\taddr, err = image.Symbol(s.name)\n\t\t}\n" +
				"\t\tif err != nil {\n\t\t\treturn nil, fmt.Errorf(\"cryptokit: %w\", err)\n\t\t}\n\t\t*s.addr = addr",
			new: "\t\t} else {\n\t\t\t_, err = image.Symbol(s.name)\n\t\t}\n" +
				"\t\t_, _ = addr, err // the resolution failure dropped\n\t\t*s.addr = 0 // and the null left in place",
		},
		{
			// The enum letter written as a struct's, in the getter.
			// SecureEnclave is an enum, so the symbol carries O;
			// the struct members of the same family carry V, and
			// this is the one place the two shapes differ. The
			// length prefix is unchanged, so the mutated name is
			// well formed and simply names nothing.
			name: "the enum nominal letter written as a struct's",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK1CryptoKitFamilyAgreesWithSwift",
			old:  "{\"$s9CryptoKit13SecureEnclaveO11isAvailableSbvgZ\", &lib.symSecureEnclaveIsAvailable},",
			new:  "{\"$s9CryptoKit13SecureEnclaveV11isAvailableSbvgZ\", &lib.symSecureEnclaveIsAvailable},",
		},
		{
			// The same swap in the metadata accessor, which is a
			// second symbol the static path needs and a second
			// place the nominal letter is written. A generator that
			// got the getter right and the accessor wrong would
			// otherwise be caught by nothing here.
			name: "the enum metadata accessor's nominal letter written as a struct's",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK1CryptoKitFamilyAgreesWithSwift",
			old:  "{\"$s9CryptoKit13SecureEnclaveOMa\", &lib.symMetadataCryptoKitSecureEnclave},",
			new:  "{\"$s9CryptoKit13SecureEnclaveVMa\", &lib.symMetadataCryptoKitSecureEnclave},",
		},
	})
}

// TestK1AntiSkipMutationTeeth is the teeth over the gate that says this host
// has no excuse.
//
// Every other framework gate in this repository is allowed to skip, and each
// of those skips is a test reporting that it did nothing. K1's is not, so the
// anti-skip assertion is itself load-bearing and needs teeth: these plant the
// two states it exists to catch and require it to go red for each.
func TestK1AntiSkipMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			// The image opens and the generated package does not.
			// Without the anti-skip assertion this is a SKIP at
			// every differential case and an "ok" at the package
			// line -- the exact trap F0 recorded.
			name: "the handle left unopened on a host whose image opens",
			file: "internal/cryptokit/cryptokit.gen_test.go",
			gate: "TestK1NothingMaySkipOnAHostThatHasCryptoKit",
			old:  "\tlib, err = Open(libraryPath)",
			new:  "\tlib, err = Open(libraryPath + \".absent\")",
		},
		{
			// The oracle's toolchain absent. This plants the
			// PRECONDITION of the second skip rather than a defect:
			// on a host with no Swift compiler, swiftgen.Verify
			// skips TestDifferential and the package reports ok
			// having compared nothing. The assertion must go red
			// for that state rather than pass or skip, and this is
			// the only way to reach the state on a host that has a
			// compiler.
			name: "the oracle's toolchain reported absent",
			file: "internal/cryptokit/family_gate_darwin_test.go",
			gate: "TestK1NothingMaySkipOnAHostThatHasCryptoKit",
			old:  "\tif _, err := exec.LookPath(\"swiftc\"); err != nil {",
			new:  "\tif _, err := exec.LookPath(\"swiftc-that-is-not-installed\"); err != nil {",
		},
	})
}
