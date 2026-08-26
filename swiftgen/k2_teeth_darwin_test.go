//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK2CryptoKitChainMutationTeeth is K2's gate over the first swiftgo call
// that COMPUTES rather than reads.
//
// K1's teeth are about resolving the right symbol. These are about the five
// ways the answer could be wrong while every symbol still resolves, the
// package still compiles, and the digest that comes back is still thirty-two
// well-formed bytes:
//
//   - the receiver is copied between calls, so the accumulation is lost;
//   - the answer is read one byte short of the value's own size;
//   - the buffer's second word is the LENGTH where the callee wants the END
//     POINTER — the one fact in this slice that nothing in the declaration,
//     the demangled name or the mangled SW says;
//   - the end pointer is right in kind and wrong by one byte;
//   - the update never happens at all, so finalize answers the state before
//     any update.
//
// Each is caught by the same gate, [TestK2SHA256FromGoAgreesWithNISTAndWithSwift],
// and four of the five are caught by an assertion carrying a number: a
// published NIST vector against what the mutant produced. The runner logs which
// of assertion or fault caught each, because that is the difference between
// evidence a reader can quote and evidence that is only a crash.
//
// The two buffer cases are deliberately both here. The third dies rather than
// disagreeing, which establishes that the second word is not a length but says
// nothing about its VALUE; the fourth moves it by one byte and requires the
// digest of the message minus its last byte, which pins the word by a number.
func TestK2CryptoKitChainMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			// THE COPY-BETWEEN-CALLS DEFECT, in the shape the
			// measurements found on the shipped framework rather
			// than in a shape invented for the test.
			//
			// SHA256's storage is ONE WORD holding a class
			// reference, and the box behind it is copy-on-write.
			// So a binding that copies the receiver by value —
			// which for a COW struct means retaining the box —
			// hands the callee a non-uniquely-referenced box, the
			// callee copies it, and the caller's own word is left
			// pointing at the state as it was BEFORE the update.
			//
			// A bitwise copy with no retain would NOT do this: the
			// box would still be uniquely referenced and the
			// callee would mutate it in place, so the receiver
			// would see the update through the alias. That is why
			// the retain is here and is not decoration — it is
			// what makes this the value-copy defect rather than an
			// aliasing one.
			name: "the receiver copied by value between calls, so the second update is lost",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift",
			old:  "\t_, err := planSHA256Update.Execute(v.lib.symSHA256Update, uintptr(v.value.Pointer()), 0, args)",
			new: "\tword := *(*uintptr)(v.value.Pointer())\n" +
				"\tif _, rerr := v.lib.runtime.Retain(word); rerr != nil {\n\t\treturn rerr\n\t}\n" +
				"\tshadow := [1]uintptr{word} // the receiver copied by value: a retain, which is what a COW copy is\n" +
				"\tpinner.Pin(&shadow)\n" +
				"\t_, err := planSHA256Update.Execute(v.lib.symSHA256Update, uintptr(unsafe.Pointer(&shadow)), 0, args)",
		},
		{
			// The digest read one byte short. The value witness
			// table says the value is thirty-two bytes and the
			// framework's own byteCount says the digest is
			// thirty-two bytes; this reads thirty-one. Every
			// digest is then a 62-character prefix of the right
			// answer, which is exactly the failure a length taken
			// from the wrong place produces — and Insecure.SHA1
			// in this same framework is a type where the two
			// lengths genuinely differ.
			name: "the digest read one byte short of the value's own size",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift",
			old: "func (v *SHA256Digest) StorageBytes() ([]byte, error) {\n" +
				"\tif err := v.check(nil); err != nil {\n\t\treturn nil, err\n\t}\n" +
				"\tlayout := v.value.Type().Layout()\n" +
				"\tif !layout.Trivial {\n\t\treturn nil, fmt.Errorf(\"cryptokit: SHA256Digest: StorageBytes is refused for a non-trivial type: its storage holds a reference, not bytes\")\n\t}\n" +
				"\tif layout.Size == 0 {\n\t\treturn nil, fmt.Errorf(\"cryptokit: SHA256Digest: the value witness table reports size 0\")\n\t}\n" +
				"\tout := make([]byte, layout.Size)\n" +
				"\tcopy(out, unsafe.Slice((*byte)(v.value.Pointer()), layout.Size))",
			new: "func (v *SHA256Digest) StorageBytes() ([]byte, error) {\n" +
				"\tif err := v.check(nil); err != nil {\n\t\treturn nil, err\n\t}\n" +
				"\tlayout := v.value.Type().Layout()\n" +
				"\tif !layout.Trivial {\n\t\treturn nil, fmt.Errorf(\"cryptokit: SHA256Digest: StorageBytes is refused for a non-trivial type: its storage holds a reference, not bytes\")\n\t}\n" +
				"\tif layout.Size == 0 {\n\t\treturn nil, fmt.Errorf(\"cryptokit: SHA256Digest: the value witness table reports size 0\")\n\t}\n" +
				"\tout := make([]byte, layout.Size-1)\n" +
				"\tcopy(out, unsafe.Slice((*byte)(v.value.Pointer()), layout.Size-1))",
		},
		{
			// THE BURIED FACT. UnsafeRawBufferPointer is (start,
			// END POINTER). Passing the count is the binding a
			// reader of the declaration would write — the type is
			// documented as a pointer and a count, and the
			// mangled SW says nothing — and it is silently wrong:
			// the callee computes end-start, which for a small
			// count is an enormous unsigned length, and reads off
			// the end of the mapping.
			//
			// This one is expected to be caught by a FAULT rather
			// than by an assertion. That is disclosed rather than
			// dressed up: it is weaker evidence than the other
			// three, and the runner says which happened.
			name: "the buffer's second word passed as the length rather than the end pointer",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift",
			old:  "func (v *SHA256) Update(a0 []byte) error {\n\tif err := v.check(nil); err != nil {\n\t\treturn err\n\t}\n\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n\targs := make([]swiftcall.Arg, 0, 2)\n\tif len(a0) == 0 {\n\t\targs = append(args, swiftcall.Int(0), swiftcall.Int(0))\n\t} else {\n\t\tpinner.Pin(&a0[0])\n\t\tstart := uintptr(unsafe.Pointer(&a0[0]))\n\t\targs = append(args, swiftcall.Int(start), swiftcall.Int(start+uintptr(len(a0))))",
			new:  "func (v *SHA256) Update(a0 []byte) error {\n\tif err := v.check(nil); err != nil {\n\t\treturn err\n\t}\n\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n\targs := make([]swiftcall.Arg, 0, 2)\n\tif len(a0) == 0 {\n\t\targs = append(args, swiftcall.Int(0), swiftcall.Int(0))\n\t} else {\n\t\tpinner.Pin(&a0[0])\n\t\tstart := uintptr(unsafe.Pointer(&a0[0]))\n\t\targs = append(args, swiftcall.Int(start), swiftcall.Int(uintptr(len(a0))))",
		},
		{
			// The same word, pinned by an assertion rather than by
			// a fault. M3 above establishes that the second word
			// is not a length, but it does it by dying, which says
			// nothing about the word's VALUE. This moves the end
			// pointer one byte and requires the digest to be the
			// one of the message minus its last byte — so the word
			// is byte-for-byte load-bearing, and the evidence is a
			// number.
			//
			// It is the same discriminator the measurement used:
			// holding the base fixed and varying the second word
			// by one gives SHA256("a"), SHA256("ab"), SHA256("abc")
			// over the message "abc".
			name: "the buffer's end pointer one byte short of the slice",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift",
			old:  "func (v *SHA256) Update(a0 []byte) error {\n\tif err := v.check(nil); err != nil {\n\t\treturn err\n\t}\n\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n\targs := make([]swiftcall.Arg, 0, 2)\n\tif len(a0) == 0 {\n\t\targs = append(args, swiftcall.Int(0), swiftcall.Int(0))\n\t} else {\n\t\tpinner.Pin(&a0[0])\n\t\tstart := uintptr(unsafe.Pointer(&a0[0]))\n\t\targs = append(args, swiftcall.Int(start), swiftcall.Int(start+uintptr(len(a0))))",
			new:  "func (v *SHA256) Update(a0 []byte) error {\n\tif err := v.check(nil); err != nil {\n\t\treturn err\n\t}\n\tvar pinner runtime.Pinner\n\tdefer pinner.Unpin()\n\targs := make([]swiftcall.Arg, 0, 2)\n\tif len(a0) == 0 {\n\t\targs = append(args, swiftcall.Int(0), swiftcall.Int(0))\n\t} else {\n\t\tpinner.Pin(&a0[0])\n\t\tstart := uintptr(unsafe.Pointer(&a0[0]))\n\t\targs = append(args, swiftcall.Int(start), swiftcall.Int(start+uintptr(len(a0))-1))",
		},
		{
			// finalize called before any update ever reached the
			// framework. The call is dropped and the method still
			// reports success, so the chain runs to completion and
			// answers the digest of the EMPTY message for every
			// case — a well-formed thirty-two byte digest that is
			// the same one every time.
			name: "the update never made, so finalize answers the state before any update",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK2SHA256FromGoAgreesWithNISTAndWithSwift",
			old: "\t_, err := planSHA256Update.Execute(v.lib.symSHA256Update, uintptr(v.value.Pointer()), 0, args)\n" +
				"\truntime.KeepAlive(v)\n\treturn err",
			new: "\t_ = args // the update dropped, and success reported anyway\n" +
				"\truntime.KeepAlive(v)\n\treturn nil",
		},
	})
}
