package swiftgen

import (
	"bytes"
	"fmt"
	"strings"
)

func packageUsesIterator(res *Result) bool { return len(res.Iterators) != 0 }

func (g *Generator) emitIterators(b *bytes.Buffer, pkg string, res *Result) {
	for _, iterator := range res.Iterators {
		var receiver ReceiverBinding
		for _, candidate := range res.Receivers {
			if candidate.TypeName == iterator.Receiver {
				receiver = candidate
				break
			}
		}
		g.emitIterator(b, pkg, receiver, iterator, res.Receivers)
	}
}

func (g *Generator) emitIterator(b *bytes.Buffer, pkg string, receiver ReceiverBinding, iterator IteratorBinding, receivers []ReceiverBinding) {
	name := receiver.GoName
	result := name + "NextResult"
	cursor := name + "Cursor"

	fmt.Fprintf(b, "// Iterator returns the qualified IteratorProtocol witness for v.\n")
	fmt.Fprintf(b, "func (v *%s) Iterator() (*%s, error) {\n", name, cursor)
	b.WriteString("\tif err := v.check(nil); err != nil { return nil, err }\n")
	b.WriteString("\twitness, err := v.lib.runtime.IteratorProtocolWitness(v.value.Type())\n")
	b.WriteString("\truntime.KeepAlive(v)\n\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\treturn &%s{iterator: v, witness: witness}, nil\n}\n\n", cursor)

	fmt.Fprintf(b, "// %s advances one %s.\n", cursor, iterator.Element)
	fmt.Fprintf(b, "type %s struct {\n\titerator *%s\n\twitness swiftruntime.IteratorWitness\n}\n\n", cursor, name)
	fmt.Fprintf(b, "func (c *%s) Next() (*%s, error) {\n", cursor, result)
	b.WriteString("\tif c == nil || c.iterator == nil { return nil, fmt.Errorf(\"")
	fmt.Fprintf(b, "%s: iterator: %%w\", swiftcall.ErrClosed) }\n", pkg)
	b.WriteString("\tif err := c.iterator.check(nil); err != nil { return nil, err }\n")
	b.WriteString("\tvalue, err := c.witness.Next(c.iterator.value)\n\truntime.KeepAlive(c.iterator)\n\tif err != nil { return nil, err }\n")
	fmt.Fprintf(b, "\treturn &%s{lib: c.iterator.lib, gen: c.iterator.gen, witness: c.witness, value: value}, nil\n}\n\n", result)

	fmt.Fprintf(b, "// %s owns the Optional<Element> returned by next.\n", result)
	fmt.Fprintf(b, "type %s struct {\n\tlib *Handle\n\tgen uint64\n\twitness swiftruntime.IteratorWitness\n\tvalue *swiftruntime.ManagedValue\n}\n\n", result)
	fmt.Fprintf(b, "func (r *%s) check() error {\n", result)
	b.WriteString("\tif r == nil || r.lib == nil || r.value == nil { return fmt.Errorf(\"")
	fmt.Fprintf(b, "%s: iterator result: %%w\", swiftcall.ErrClosed) }\n", pkg)
	b.WriteString("\tif r.lib.gen == 0 || r.gen != r.lib.gen { return fmt.Errorf(\"")
	fmt.Fprintf(b, "%s: iterator result: %%w\", swiftcall.ErrClosed) }\n\treturn nil\n}\n\n", pkg)
	fmt.Fprintf(b, "func (r *%s) Present() (bool, error) {\n", result)
	b.WriteString("\tif err := r.check(); err != nil { return false, err }\n\tpresent, err := r.witness.Present(r.value)\n\truntime.KeepAlive(r)\n\treturn present, err\n}\n\n")

	switch iterator.Element {
	case "Swift.Int", "Int":
		fmt.Fprintf(b, "func (r *%s) Int() (int, error) {\n", result)
		b.WriteString("\tif err := r.check(); err != nil { return 0, err }\n\tv, err := r.witness.CopyElement(r.value)\n\tif err != nil { return 0, err }\n\tdefer v.Destroy()\n")
		b.WriteString("\tlayout := v.Type().Layout()\n\tif layout.Size != 8 || layout.Alignment > 8 { return 0, fmt.Errorf(\"iterator Int layout size=%d alignment=%d\", layout.Size, layout.Alignment) }\n")
		b.WriteString("\tn := int(*(*uintptr)(v.Pointer()))\n\truntime.KeepAlive(v)\n\treturn n, nil\n}\n\n")
	default:
		elementName := receiverGoName(strings.TrimPrefix(iterator.Element, g.Module+"."))
		class := false
		for _, candidate := range receivers {
			if candidate.GoName == elementName && candidate.IsClass {
				class = true
				break
			}
		}
		if class {
			fmt.Fprintf(b, "func (r *%s) %s() (*%s, error) {\n", result, elementName, elementName)
			b.WriteString("\tif err := r.check(); err != nil { return nil, err }\n\tv, err := r.witness.CopyElement(r.value)\n\tif err != nil { return nil, err }\n")
			b.WriteString("\tobject, err := v.TakeClassReference()\n\tif err != nil { _ = v.Destroy(); return nil, err }\n")
			fmt.Fprintf(b, "\treturn &%s{lib: r.lib, gen: r.gen, object: object}, nil\n}\n\n", elementName)
		}
	}

	fmt.Fprintf(b, "func (r *%s) Close() error {\n", result)
	b.WriteString("\tif r == nil || r.value == nil { return nil }\n\terr := r.value.Destroy()\n\tr.value = nil\n\treturn err\n}\n\n")
}
