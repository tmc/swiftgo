package swiftgen

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"

	"github.com/tmc/swiftgo/swiftinterface"
)

// urlDataRepresentationInitIdentity is the one initializer whose Data
// parameter [Generator.urlDataRepresentationParam] admits.
const urlDataRepresentationInitIdentity = "Foundation.URL.init?(dataRepresentation: Foundation.Data, relativeTo: Foundation.URL?, isAbsolute: Swift.Bool)"

// urlDataRepresentationParam admits the Data parameter of
//
//	public init?(dataRepresentation: __shared Foundation.Data, relativeTo base: __shared Foundation.URL?, isAbsolute: Swift.Bool = false)
//
// on the recipe [Generator.bindBookmarkWrite] measured for
// URL.writeBookmarkData(_:to:): Data borrowed as two direct words. The recipe
// is reused for this one parameter and no other, because the convention was
// measured here too rather than inferred from the spelling. swiftc -emit-sil
// on a Swift caller of both declares
//
//	$s10Foundation3URLV18dataRepresentation10relativeTo10isAbsoluteACSgAA4DataVh_AGhSbtcfC
//	  (@guaranteed Data, @in_guaranteed Optional<URL>, Bool, @thin URL.Type) -> @out Optional<URL>
//	$s10Foundation3URLV17writeBookmarkData_2toyAA0E0V_ACtKFZ
//	  (@guaranteed Data, @in_guaranteed URL, @thin URL.Type) -> @error any Error
//
// so the __shared on the initializer and the bare spelling on the static
// function are the same @guaranteed convention. The -O caller of
// URL(dataRepresentation: d, relativeTo: nil, isAbsolute: true) places d's
// two words in x0 and x1 unretained, the Optional<URL> buffer's address in
// x2, the Bool in w3 and the result buffer in x8, and destroys the Optional
// buffer after the call. The Optional result in x8 is the one
// init?(string:relativeTo:) already measured; the Data words ahead of it are
// the only new placement, and they are the bookmark call's x0 and x1.
//
// It is the first parameter of an initializer of Foundation.URL, labelled
// dataRepresentation, and it requires the Data wrapper the samples build
// their arguments with. The identity itself is checked by
// [Generator.failableInitializerAdmitted].
func (g *Generator) urlDataRepresentationParam(nominal string, i int, p swiftinterface.Param) (string, bool) {
	if g.Module != "Foundation" || nominal != "URL" || i != 0 || p.Label != "dataRepresentation" ||
		g.resolveAlias(p.Type) != "Foundation.Data" || p.Ownership != "__shared" || p.InOut || p.Escaping {
		return "", false
	}
	if _, ok := g.cachedFoundationDataBinding(); !ok {
		return "", false
	}
	return "*Data", true
}

// urlDataRepresentationText is the URL string whose dataRepresentation is the
// Data argument at row row. The empty string stands for an empty Data, which
// no URL answers: measured with swiftc, URL(dataRepresentation: Data(),
// relativeTo:, isAbsolute:) is nil with and without a base and for both
// values of isAbsolute, so that row is the .none arm of the result.
//
// The rows are relative references, so the base the schedule pairs them with
// is read, and one absolute URL with every component, which the base does
// not change. Against the base schedule ([Generator.receiverBaseSample]: nil
// on row 2) and the Bool schedule (true on even rows), row 0 is relative with
// a base and isAbsolute, which answers baseURL nil and a relativeString that
// includes the base, and row 1 is the same with isAbsolute false, which keeps
// the base.
func urlDataRepresentationText(row int) string {
	switch row % 6 {
	case 0:
		return "swiftgo-v1"
	case 1:
		return "share/a%20long%20component%20name/file.txt"
	case 2:
		return "private/var/tmp/"
	case 3:
		return ""
	case 4:
		return "foo://jane:pw@example.com:8042/over/there?name=ferret#nose"
	default:
		return strconv.Itoa(1000+row) + "/leaf.dat"
	}
}

// urlDataSwiftExpr is the Swift spelling of the Data argument for text: the
// dataRepresentation of URL(string:), or an empty Data.
func urlDataSwiftExpr(text string) string {
	if text == "" {
		return "Data(count: 0)"
	}
	return "URL(string: " + swiftStringLiteral(text) + ")!.dataRepresentation"
}

// urlDataGoExpr is the Go spelling of the same argument.
func urlDataGoExpr(text string) string {
	return urlDataSampleName + "(" + strconv.Quote(text) + ")"
}

// hashRowIsNil reports whether row of receiver builds no value: the empty-Data
// row of the dataRepresentation arm. Its hash rows answer "nil" on both sides
// under every seed, so the unseeded negative control reads them as agreement,
// and the seeded run checks no hash. TestDifferential already compares the
// .none itself.
func hashRowIsNil(receiver ReceiverBinding, row int) bool {
	return slices.Contains(receiver.InitParams, "*Data") && urlDataRepresentationText(row) == ""
}

// urlDataSampleName is the generated helper that builds a Data argument.
const urlDataSampleName = "sampleURLDataRepresentation"

// emitURLDataSample writes the Go helper the Data rows call. It builds the
// argument the way urlDataSwiftExpr does: through URL(string:) and the
// dataRepresentation getter, both bound on receiver, or Data(count: 0).
func emitURLDataSample(b *bytes.Buffer, receiver ReceiverBinding) error {
	stringInit, getter := "", ""
	for _, in := range receiver.initializers() {
		if in.InitIdentity == urlStringInitIdentity {
			stringInit = in.GoName
		}
	}
	for _, p := range receiver.Properties {
		if p.Name == "dataRepresentation" && p.Type == "*Data" && !p.OptionalValue {
			getter = p.GoName
		}
	}
	if stringInit == "" || getter == "" {
		return fmt.Errorf("emit %s: URL.init?(dataRepresentation:) rows need URL(string:) and dataRepresentation bound; have %q and %q", urlDataSampleName, stringInit, getter)
	}
	fmt.Fprintf(b, "// %s builds the Data argument of a dataRepresentation row: the\n// dataRepresentation of URL(string: s), or an empty Data for \"\".\n", urlDataSampleName)
	fmt.Fprintf(b, "func %s(s string) *Data {\n", urlDataSampleName)
	b.WriteString("\tif s == \"\" {\n\t\td, err := lib.NewDataWithCount(0)\n\t\tif err != nil { panic(err) }\n\t\treturn d\n\t}\n")
	fmt.Fprintf(b, "\tu, err := lib.%s(s)\n\tif err != nil { panic(err) }\n\tif u == nil { panic(\"URL(string:) is nil for \" + s) }\n", stringInit)
	fmt.Fprintf(b, "\td, err := u.%s()\n\tif err != nil { panic(err) }\n", getter)
	b.WriteString("\tif err := u.Close(); err != nil { panic(err) }\n\treturn d\n}\n\n")
	return nil
}

// emitDataArg writes the two words of a borrowed Data argument. The copy is
// the bookmark recipe's: an independent value-witness copy whose words are
// passed, destroyed after the call because the callee borrowed it.
func emitDataArg(b *bytes.Buffer, name, handle string, i int, ret string) {
	fmt.Fprintf(b, "\tif err := %s.check(%s); err != nil { %s }\n", name, handle, ret)
	fmt.Fprintf(b, "\tdataType%d := %s.value.Type()\n", i, name)
	fmt.Fprintf(b, "\tif layout := dataType%d.Layout(); layout.Size != 16 || layout.Alignment > 8 { err := fmt.Errorf(\"data argument: unexpected layout %%+v\", layout); %s }\n", i, ret)
	fmt.Fprintf(b, "\tdataArg%d, err := swiftruntime.NewManagedValue(dataType%d)\n\tif err != nil { %s }\n", i, i, ret)
	fmt.Fprintf(b, "\tif err := dataType%d.Copy(dataArg%d.Pointer(), %s.value.Pointer()); err != nil { dataArg%d.Discard(); %s }\n", i, i, name, i, ret)
	fmt.Fprintf(b, "\truntime.KeepAlive(%s)\n\tdataArg%d.SetInitialized()\n", name, i)
	fmt.Fprintf(b, "\tdefer func() { _ = dataArg%d.Destroy() }()\n", i)
	fmt.Fprintf(b, "\tdataWords%d := *(*[2]uintptr)(dataArg%d.Pointer())\n", i, i)
	fmt.Fprintf(b, "\targs = append(args, swiftcall.Arg{Lo: dataWords%d[0], Hi: dataWords%d[1], Kind: swiftcall.KindInt})\n", i, i)
}
