package swiftgen

import (
	"bytes"
	"fmt"
)

// emitOwnedValueStorage preserves the storage observations of an owned value
// when its initializer becomes callable and it uses a receiver wrapper.
func (g *Generator) emitOwnedValueStorage(b *bytes.Buffer, pkg string, v OwnedValue) {
	name := v.GoName
	// The doc comment is the disclosure. It says what the bytes ARE — the
	// value's own storage — and refuses to say what they MEAN, because the
	// interface does not say and this generator did not measure it.
	fmt.Fprintf(b, "// Size reports the byte count the type's value witness table declares for\n")
	fmt.Fprintf(b, "// this value on this host, read at run time and never a constant.\n")
	fmt.Fprintf(b, "func (v *%s) Size() (int, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return 0, err }\n")
	b.WriteString("\treturn int(v.value.Type().Layout().Size), nil\n}\n\n")

	fmt.Fprintf(b, "// StorageBytes copies this value's own storage — the Size bytes at its\n")
	fmt.Fprintf(b, "// address — and returns the copy.\n//\n")
	fmt.Fprintf(b, "// IT IS NOT A LAYOUT GUARANTEE. %s is a resilient type in a module built\n", v.TypeName)
	fmt.Fprintf(b, "// with library evolution, so the interface promises nothing about what is\n")
	fmt.Fprintf(b, "// at which offset inside those bytes, and a later build of the framework\n")
	fmt.Fprintf(b, "// may put something else there. What this method promises is exactly two\n")
	fmt.Fprintf(b, "// things: the byte count is the one the value witness table reports on\n")
	fmt.Fprintf(b, "// this host at this moment, and copying the storage is sound, which is\n")
	fmt.Fprintf(b, "// why it is refused for a non-trivial type — a value holding a reference\n")
	fmt.Fprintf(b, "// cannot be copied by reading its bytes.\n//\n")
	fmt.Fprintf(b, "// A caller that needs the value's MEANING must check these bytes against\n")
	fmt.Fprintf(b, "// something outside this package. The K2 gate does: it checks them\n")
	fmt.Fprintf(b, "// against a published NIST vector and against a Swift program run on the\n")
	fmt.Fprintf(b, "// same host.\n")
	fmt.Fprintf(b, "func (v *%s) StorageBytes() ([]byte, error) {\n", name)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	b.WriteString("\tlayout := v.value.Type().Layout()\n")
	b.WriteString("\tif !layout.Trivial {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n\t}\n",
		pkg+": "+name+": StorageBytes is refused for a non-trivial type: its storage holds a reference, not bytes")
	b.WriteString("\tif layout.Size == 0 {\n")
	fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(%q)\n\t}\n", pkg+": "+name+": the value witness table reports size 0")
	b.WriteString("\tout := make([]byte, layout.Size)\n")
	b.WriteString("\tcopy(out, unsafe.Slice((*byte)(v.value.Pointer()), layout.Size))\n")
	b.WriteString("\truntime.KeepAlive(v)\n\treturn out, nil\n}\n\n")

}
