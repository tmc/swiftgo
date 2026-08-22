//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK3CryptoKitFamilyMutationTeeth is K3's gate over the three ways a FAMILY
// of value chains can be wrong while a single one is right.
//
// K2's teeth are about one chain: the accumulation, the buffer's end pointer,
// the read of the answer. Every one of them would still catch its defect if
// SHA256 were the only type swiftgo bound. These are the defects that need a
// second and a third type to exist at all:
//
//   - a size taken from the first type the generator happened to bind, rather
//     than from the type in hand — invisible with one type, because there the
//     two are the same number;
//   - a chain driven by a SIBLING's symbols, which for SHA-384 and SHA-512 is
//     not a crash and not nonsense but a plausible digest of the right length,
//     since SHA-384 is a truncated SHA-512 under a different initial vector;
//   - a symbol name that is a sibling's, caught before any call is made.
//
// The fourth is K2's simplest defect restated on the type K2 never touched,
// and it is here so that the family gate is proved to have teeth for SHA512
// and not only for SHA384.
func TestK3CryptoKitFamilyMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			// THE BAKED-IN SIZE DEFECT, which cannot exist in a
			// package that binds one hash function.
			//
			// SHA384's finalize sizes its result buffer from
			// SHA384Digest's own metadata. Here it sizes it from
			// SHA256Digest's, which is a defect a generator that
			// resolved the Digest alias once and reused it would
			// have. Every symbol still resolves, the call still
			// happens, and 48 bytes of digest are written into 32
			// bytes of storage — so the value witness table then
			// reports size 32 for a type whose byteCount is 48,
			// which is the disagreement this gate is named for.
			name: "SHA384's answer sized from SHA256Digest's metadata rather than its own",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK3EachDigestStorageIsTheSizeItsOwnFrameworkTypeReports",
			old:  "\tmeta, err := planOwnedMetadataSHA384Digest.Execute(v.lib.symOwnedMetadataSHA384Digest, 0, 0, nil)",
			new:  "\tmeta, err := planOwnedMetadataSHA256Digest.Execute(v.lib.symOwnedMetadataSHA256Digest, 0, 0, nil)",
		},
		{
			// THE COPY-AND-RENAME DEFECT, in the one shape where it
			// does not announce itself.
			//
			// The rewrite is in the RESOLUTION TABLE and not in the
			// plans, and the difference is not cosmetic. The first
			// draft of this case rewrote all four planSHA384* Symbol
			// fields and the gate stayed green: Plan.Symbol is
			// documentation, and the address every call actually
			// jumps to comes from the table Open fills in. So a
			// tooth aimed at the plan literal would have measured
			// nothing about which function runs — which is the
			// reason this case exists in the form it does, and the
			// reason the case below is separate rather than
			// redundant.
			//
			// With the table rewritten, SHA384's chain constructs,
			// updates and finalizes a SHA-512 state, while the
			// result buffer is still sized from SHA384Digest — so
			// what comes back is the first 48 bytes of the SHA-512
			// digest. That is a well-formed 48-byte answer that
			// changes with the message and is stable across runs,
			// and it is what a reviewer reading the digest would
			// have no way to reject.
			//
			// The gate rejects it by a property of the standard
			// rather than of this host: SHA-384 is SHA-512's
			// compression function under a DIFFERENT initial
			// vector, so its digest is not the SHA-512 digest's
			// prefix for any message.
			name: "SHA384's whole chain driven by SHA512's symbols, so the answer is a truncated SHA-512",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK3SHA384IsNotATruncatedSHA512",
			old: "\t\t{\"$s9CryptoKit6SHA384VMa\", &lib.symSHA384Metadata},\n" +
				"\t\t{\"$s9CryptoKit6SHA384VACycfC\", &lib.symSHA384Init},\n" +
				"\t\t{\"$s9CryptoKit6SHA384V8finalizeAA0C6DigestVyF\", &lib.symSHA384Finalize},\n" +
				"\t\t{\"$s9CryptoKit6SHA384V6update13bufferPointerySW_tF\", &lib.symSHA384Update},\n",
			new: "\t\t{\"$s9CryptoKit6SHA512VMa\", &lib.symSHA384Metadata},\n" +
				"\t\t{\"$s9CryptoKit6SHA512VACycfC\", &lib.symSHA384Init},\n" +
				"\t\t{\"$s9CryptoKit6SHA512V8finalizeAA0C6DigestVyF\", &lib.symSHA384Finalize},\n" +
				"\t\t{\"$s9CryptoKit6SHA512V6update13bufferPointerySW_tF\", &lib.symSHA384Update},\n",
		},
		{
			// The same defect in the PLAN rather than in the
			// table, which is a different thing to catch and is
			// why this case is not the one above with a smaller
			// span. A plan naming a sibling's symbol does not
			// change which function runs — the case above
			// established that — so no digest moves and no fault
			// occurs; what it corrupts is the package's own
			// account of what it calls. The gate catches it
			// without making a single call, on a host with no
			// CryptoKit at all.
			name: "SHA512's metadata symbol is SHA384's",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK3EachChainCallsItsOwnSymbols",
			old: "var planSHA512Metadata = swiftcall.Plan{\n" +
				"\tSymbol: \"$s9CryptoKit6SHA512VMa\",\n",
			new: "var planSHA512Metadata = swiftcall.Plan{\n" +
				"\tSymbol: \"$s9CryptoKit6SHA384VMa\",\n",
		},
		{
			// K2's simplest defect, on the type K2 does not bind.
			// The message is never handed to the hasher, so every
			// SHA512 digest is the digest of the empty message —
			// which is a published constant this gate carries, so
			// the failure names a number rather than a crash.
			name: "SHA512's update never makes its call, so every digest is the empty message's",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK3TheFamilyAgreesWithNISTAndWithSwift",
			old:  "\t_, err := planSHA512Update.Execute(v.lib.symSHA512Update, uintptr(v.value.Pointer()), 0, args)",
			new:  "\t_ = args\n\tvar err error",
		},
	})
}
