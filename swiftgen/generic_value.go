package swiftgen

import (
	"bytes"
	"fmt"
)

// genericValueBinding is one concrete substituted type carried in a
// metadata-sized buffer. It is shared by every opted-in declaration using the
// same substitution, so a result of first<T> is directly usable by identity<T>.
type genericValueBinding struct {
	GoName   string
	Type     string
	Metadata MetadataBinding
	Shape    shape
}

func (g *Generator) genericValues(res *Result) []genericValueBinding {
	seen := make(map[string]bool)
	var out []genericValueBinding
	for _, bind := range res.Bound {
		if bind.GenericValue == "" || seen[bind.GenericValue] {
			continue
		}
		if bind.GenericValueMetadata < 0 || bind.GenericValueMetadata >= len(bind.Metadata) {
			continue
		}
		s, why := g.genericValueShape(bind.GenericValueType)
		if why != "" {
			continue
		}
		seen[bind.GenericValue] = true
		out = append(out, genericValueBinding{
			GoName: bind.GenericValue, Type: bind.GenericValueType,
			Metadata: bind.Metadata[bind.GenericValueMetadata], Shape: s,
		})
	}
	return out
}

func (g *Generator) emitGenericValues(b *bytes.Buffer, pkg string, res *Result) {
	for _, value := range g.genericValues(res) {
		g.emitGenericValue(b, pkg, value)
	}
}

func (g *Generator) emitGenericValue(b *bytes.Buffer, pkg string, value genericValueBinding) {
	name := value.GoName
	fmt.Fprintf(b, "// %s owns one %s value in storage sized by its value witness table.\n", name, value.Type)
	fmt.Fprintf(b, "// It may be passed to any generated managed generic call for the same substitution.\n")
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n\tvalue *swiftruntime.ManagedValue\n}\n\n", name)
	fmt.Fprintf(b, "func (v *%s) check(lib *Handle) error {\n", name)
	b.WriteString("\tif v == nil || v.lib == nil || v.value == nil { return fmt.Errorf(\"")
	fmt.Fprintf(b, "%s: %s: %%w\", swiftcall.ErrClosed) }\n", pkg, name)
	b.WriteString("\tif lib != nil && v.lib != lib { return fmt.Errorf(\"")
	fmt.Fprintf(b, "%s: %s: %%w\", swiftcall.ErrForeignHandle) }\n", pkg, name)
	b.WriteString("\tif v.lib.gen == 0 || v.gen != v.lib.gen { return fmt.Errorf(\"")
	fmt.Fprintf(b, "%s: %s: %%w\", swiftcall.ErrClosed) }\n", pkg, name)
	b.WriteString("\treturn nil\n}\n\n")

	// The public constructor is deliberately emitted only for the two source
	// forms whose ownership is already represented in this repository.
	param := "n int"
	if value.Shape.kind == shapeString {
		param = "text string"
	}
	fmt.Fprintf(b, "// New%s constructs one %s value owned by the returned handle.\n", name, value.Type)
	fmt.Fprintf(b, "func (lib *Handle) New%s(%s) (*%s, error) {\n", name, param, name)
	b.WriteString("\tif err := lib.check(); err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\tmeta, err := %s.Execute(lib.%s, 0, 0, nil)\n", planVar("Metadata"+value.Metadata.GoName), symbolVar("Metadata"+value.Metadata.GoName))
	b.WriteString("\tif err != nil { return nil, err }\n")
	b.WriteString("\ttyp, err := lib.runtime.TypeFromPointer(meta.R1)\n\tif err != nil { return nil, err }\n")
	b.WriteString("\tv, err := swiftruntime.NewManagedValue(typ)\n\tif err != nil { return nil, err }\n")
	if value.Shape.kind == shapeString {
		b.WriteString("\traw, err := swiftstring.FromUTF8(text)\n\tif err != nil { v.Discard(); return nil, err }\n")
		b.WriteString("\tvar pinner runtime.Pinner\n\tpinner.Pin(&raw)\n")
		b.WriteString("\terr = v.InitializeCopy(unsafe.Pointer(&raw))\n\tpinner.Unpin()\n\truntime.KeepAlive(raw)\n")
		b.WriteString("\tif err != nil { _ = raw.Release(); v.Discard(); return nil, err }\n")
		b.WriteString("\tif err := raw.Release(); err != nil { _ = v.Destroy(); return nil, err }\n")
	} else {
		b.WriteString("\t*(*uintptr)(v.Pointer()) = uintptr(n)\n")
		b.WriteString("\tv.SetInitialized()\n")
	}
	if value.Shape.kind == shapeString {
		// InitializeCopy recorded the initialized state before raw's ownership
		// was released, so every return below owns exactly the copied value.
	}
	fmt.Fprintf(b, "\treturn &%s{lib: lib, gen: lib.gen, value: v}, nil\n}\n\n", name)
	fmt.Fprintf(b, "// Close destroys this %s value through its value witness table.\n", value.Type)
	fmt.Fprintf(b, "func (v *%s) Close() error {\n", name)
	b.WriteString("\tif v == nil || v.value == nil { return nil }\n\terr := v.value.Destroy()\n\tv.value = nil\n\treturn err\n}\n\n")
}
