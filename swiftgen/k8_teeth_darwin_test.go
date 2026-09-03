//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK8OwnedValueGetterMutationTeeth is K8's gate over the generated getter
// of an owned value: the call is a receiver-property getter made on storage
// the value owns, so the defects are a self pointer that is not the storage,
// and they are proved on the fixture's OvxReport, whose fields are weighted so
// that a read one word off (pad = seed*1000+7 rather than seed) is a wrong
// number, a wrong String and a wrong Double rather than plausible ones.
func TestK8OwnedValueGetterMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			name: "K8: an owned value's Int getter handed the word after its storage as self",
			old:  "planOvxReportTotalGetter.Execute(v.lib.symOvxReportTotalGetter, uintptr(v.value.Pointer()), 0, nil)",
			new:  "planOvxReportTotalGetter.Execute(v.lib.symOvxReportTotalGetter, uintptr(v.value.Pointer())+8, 0, nil)",
		},
		{
			name: "K8: an owned value's String getter handed the word after its storage as self",
			old:  "planOvxReportLabelGetter.Execute(v.lib.symOvxReportLabelGetter, uintptr(v.value.Pointer()), 0, nil)",
			new:  "planOvxReportLabelGetter.Execute(v.lib.symOvxReportLabelGetter, uintptr(v.value.Pointer())+8, 0, nil)",
		},
		{
			name: "K8: an owned value's Double getter handed the word after its storage as self",
			old:  "planOvxReportScaledGetter.Execute(v.lib.symOvxReportScaledGetter, uintptr(v.value.Pointer()), 0, nil)",
			new:  "planOvxReportScaledGetter.Execute(v.lib.symOvxReportScaledGetter, uintptr(v.value.Pointer())+8, 0, nil)",
		},
	})
}

// TestK8OwnedValueMechanismMutationTeeth is the arm the analyst asked for by
// name: the GENERATOR hard-wired to bind no getter on an owned value, and
// hard-wired to keep the setter it is supposed to drop. Each is a rewrite of
// swiftgen/valuechain.go in a copy of the tree, and the gate is the fixture
// test that pins the owned value's properties, which regenerates from the
// mutated source in-process.
func TestK8OwnedValueMechanismMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "K8: ownedValues hard-wired to bind no properties",
			file: "swiftgen/valuechain.go",
			gate: "TestK8OwnedValueBindsItsGetters",
			old:  "\t\tout[i].Properties = g.ownedValueProperties(out[i])\n",
			new:  "\t\tout[i].Properties = nil\n",
		},
		{
			name: "K8: an owned value property keeps a setter it has no route to call",
			file: "swiftgen/valuechain.go",
			gate: "TestK8OwnedValueBindsItsGetters",
			old:  "\t\tpb.HasSetter, pb.Setter, pb.SetterPlan = false, \"\", swiftcall.Plan{}\n",
			new:  "\t\tpb.HasSetter = true\n",
		},
	})
}

// TestK8CryptoKitDescriptionMutationTeeth proves the K8 gate on the committed
// CryptoKit package has teeth: a description getter driven by a SIBLING
// type's symbol answers a well-formed String of the wrong family, and a
// getter never called answers the empty String. MD5Digest is the sibling on
// purpose — its 16-byte read of a 32-byte storage stays inside the storage,
// so the mutation is a wrong answer and not a fault.
func TestK8CryptoKitDescriptionMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			name: "K8: SHA256Digest's description getter resolved to MD5Digest's",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK8OwnedDescriptionAgreesWithSwiftAndCarriesTheVector",
			old:  "\t\t{\"$s9CryptoKit12SHA256DigestV11descriptionSSvg\", &lib.symSHA256DigestDescriptionGetter},\n",
			new:  "\t\t{\"$s9CryptoKit8InsecureO9MD5DigestV11descriptionSSvg\", &lib.symSHA256DigestDescriptionGetter},\n",
		},
		{
			name: "K8: SHA256Digest's description getter never called, so the answer is the empty String",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK8OwnedDescriptionAgreesWithSwiftAndCarriesTheVector",
			old:  "\tresult, err := planSHA256DigestDescriptionGetter.Execute(v.lib.symSHA256DigestDescriptionGetter, uintptr(v.value.Pointer()), 0, nil)\n",
			new:  "\tresult, err := swiftcall.Result{}, error(nil)\n\t_ = planSHA256DigestDescriptionGetter\n",
		},
	})
}
