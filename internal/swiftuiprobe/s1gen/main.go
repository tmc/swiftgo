// Command s1gen generates the admitted SwiftUI leaf call plans.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"slices"

	"github.com/tmc/swiftgo/swiftcall"
)

type manifest struct {
	Lookups []lookup `json:"lookups"`
	Calls   []call   `json:"calls"`
}

type lookup struct {
	Name     string `json:"name"`
	Identity string `json:"identity"`
	Kind     string `json:"kind"`
	Value    string `json:"value"`
}

type call struct {
	Name           string        `json:"name"`
	Identity       string        `json:"identity"`
	MinimumMacOS   string        `json:"minimum_macos"`
	Symbol         string        `json:"symbol"`
	Descriptor     string        `json:"descriptor,omitempty"`
	Self           string        `json:"self"`
	IndirectResult bool          `json:"indirect_result,omitempty"`
	Args           []argument    `json:"args,omitempty"`
	Hidden         []hidden      `json:"hidden,omitempty"`
	Result         result        `json:"result"`
	Wrapper        *wrapperSpec  `json:"wrapper,omitempty"`
	Wrappers       []wrapperSpec `json:"wrappers,omitempty"`
}

// allWrappers returns every wrapper spec attached to the call.
func (c *call) allWrappers() []wrapperSpec {
	if c.Wrapper != nil {
		return append([]wrapperSpec{*c.Wrapper}, c.Wrappers...)
	}
	return c.Wrappers
}

type argument struct {
	Kind      string `json:"kind"`
	Width     int    `json:"width,omitempty"`
	Align     int    `json:"align,omitempty"`
	Reg       int    `json:"reg"`
	Count     int    `json:"count,omitempty"`
	Ownership string `json:"ownership,omitempty"`
}

type hidden struct {
	Name string `json:"name"`
	Reg  int    `json:"reg"`
}

type result struct {
	Kind      string `json:"kind"`
	Reg       int    `json:"reg,omitempty"`
	Count     int    `json:"count,omitempty"`
	Ownership string `json:"ownership,omitempty"`
}

// wrapperSpec optionally describes a Go composition method emitted for a
// call. kind "stack" renders a buildStack-based variadic container.
type wrapperSpec struct {
	Kind           string `json:"kind"`
	Name           string `json:"name"`
	Descriptor     string `json:"descriptor"`
	DescriptorName string `json:"descriptor_name"`
	Align          string `json:"align"`
	AlignGetter    string `json:"align_getter,omitempty"`
	AlignWords     int    `json:"align_words,omitempty"`
	Spacing        bool   `json:"spacing"`
	Helper         string `json:"helper,omitempty"`
	// Route selects the delegation target. Empty means buildStack (the
	// U5a/U5b shape). "stack" targets the pre-S1 a.stack helper; "stackS1"
	// targets a.stackS1 with optional-spacing support.
	Route                 string `json:"route,omitempty"`
	AlignSymbolName       string `json:"align_symbol_name,omitempty"`
	AlignSymbol           string `json:"align_symbol,omitempty"`
	InitializerSymbolName string `json:"initializer_symbol_name,omitempty"`
	AlignCall             string `json:"align_call,omitempty"`
	InitCall              string `json:"init_call,omitempty"`
	EnumType              string `json:"enum_type,omitempty"`
	EnumCase              string `json:"enum_case,omitempty"`
	Axis                  string `json:"axis,omitempty"`
	// ContainerName overrides the label passed to a.stack/a.stackS1 when it
	// differs from the method name (e.g. HStackAligned labels itself
	// "HStack").
	ContainerName string `json:"container_name,omitempty"`
}

func main() {
	manifestPath := flag.String("manifest", "", "call-plan manifest")
	out := flag.String("out", "", "output Go file")
	wrappersOut := flag.String("wrappers-out", "", "output Go file for composition wrappers (optional)")
	flag.Parse()
	if *manifestPath == "" || *out == "" {
		fatal(fmt.Errorf("usage: s1gen -manifest file -out file"))
	}
	b, err := os.ReadFile(*manifestPath)
	if err != nil {
		fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		fatal(err)
	}
	if err := validate(&m); err != nil {
		fatal(err)
	}
	output, err := render(m)
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(*out, output, 0o644); err != nil {
		fatal(err)
	}
	if *wrappersOut != "" {
		w, err := renderWrappers(m)
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(*wrappersOut, w, 0o644); err != nil {
			fatal(err)
		}
	}
}

func validate(m *manifest) error {
	if len(m.Lookups) == 0 || len(m.Calls) == 0 {
		return fmt.Errorf("manifest needs lookups and calls")
	}
	seen := make(map[string]bool)
	for _, l := range m.Lookups {
		if !token.IsIdentifier(l.Name) || l.Identity == "" || l.Value == "" {
			return fmt.Errorf("incomplete lookup %q", l.Name)
		}
		switch l.Kind {
		case "type", "protocol":
		default:
			return fmt.Errorf("lookup %s: invalid kind %q", l.Name, l.Kind)
		}
		if seen[l.Name] {
			return fmt.Errorf("duplicate name %q", l.Name)
		}
		seen[l.Name] = true
	}
	for i := range m.Calls {
		c := &m.Calls[i]
		if !token.IsIdentifier(c.Name) || c.Identity == "" || c.MinimumMacOS == "" || c.Symbol == "" {
			return fmt.Errorf("incomplete call %q", c.Name)
		}
		if seen[c.Name] {
			return fmt.Errorf("duplicate name %q", c.Name)
		}
		seen[c.Name] = true
		plan, err := callPlan(*c)
		if err != nil {
			return fmt.Errorf("call %s: %w", c.Name, err)
		}
		if err := plan.Validate(); err != nil {
			return fmt.Errorf("call %s: %w", c.Name, err)
		}
		for i := range c.allWrappers() {
			w := &c.allWrappers()[i]
			if w.Kind != "stack" {
				return fmt.Errorf("call %s: wrapper kind %q must be \"stack\"", c.Name, w.Kind)
			}
			if !token.IsIdentifier(w.Name) || !token.IsIdentifier(w.DescriptorName) {
				return fmt.Errorf("call %s: incomplete wrapper name/descriptor_name", c.Name)
			}
			if w.Descriptor == "" {
				return fmt.Errorf("call %s: wrapper descriptor missing", c.Name)
			}
			switch w.Route {
			case "", "buildStack":
				switch w.Align {
				case "none":
				case "getter":
					found := false
					for _, c2 := range m.Calls {
						if c2.Name == w.AlignGetter {
							found = true
							break
						}
					}
					if !found {
						return fmt.Errorf("call %s: wrapper align_getter %q is not a manifest call", c.Name, w.AlignGetter)
					}
					if w.AlignWords < 1 || w.AlignWords > 2 {
						return fmt.Errorf("call %s: wrapper align_words must be 1 or 2", c.Name)
					}
				default:
					return fmt.Errorf("call %s: wrapper align %q unsupported", c.Name, w.Align)
				}
				if (w.Align == "getter") != (w.AlignWords > 0) {
					return fmt.Errorf("call %s: align_getter and align_words must be set together", c.Name)
				}
			case "stack":
				if !token.IsIdentifier(w.AlignSymbolName) || w.AlignSymbol == "" || !token.IsIdentifier(w.InitializerSymbolName) {
					return fmt.Errorf("call %s: stack route needs align_symbol_name, align_symbol, initializer_symbol_name", c.Name)
				}
			case "stackS1":
				if !token.IsIdentifier(w.AlignCall) || !token.IsIdentifier(w.InitCall) {
					return fmt.Errorf("call %s: stackS1 route needs align_call and init_call", c.Name)
				}
				if w.EnumType == "" || w.EnumCase == "" || w.Axis == "" {
					return fmt.Errorf("call %s: stackS1 route needs enum_type, enum_case, axis", c.Name)
				}
			default:
				return fmt.Errorf("call %s: wrapper route %q unsupported", c.Name, w.Route)
			}
			if w.Helper != "" && !token.IsIdentifier(w.Helper) {
				return fmt.Errorf("call %s: incomplete wrapper helper", c.Name)
			}
		}
	}
	return nil
}

func callPlan(c call) (swiftcall.Plan, error) {
	p := swiftcall.Plan{Symbol: c.Symbol, IndirectResult: c.IndirectResult}
	switch c.Self {
	case "none":
		p.Self = swiftcall.SelfNone
	case "pointer":
		p.Self = swiftcall.SelfPointer
	case "metatype":
		p.Self = swiftcall.SelfMetatype
	default:
		return p, fmt.Errorf("invalid self %q", c.Self)
	}
	for _, a := range c.Args {
		spec, err := argSpec(a)
		if err != nil {
			return p, err
		}
		p.Args = append(p.Args, spec)
	}
	for _, h := range c.Hidden {
		if h.Name == "" {
			return p, fmt.Errorf("hidden argument has no name")
		}
		p.Hidden = append(p.Hidden, swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: h.Reg, Stack: -1})
	}
	kind, err := resultKind(c.Result.Kind)
	if err != nil {
		return p, err
	}
	ownership, err := ownership(c.Result.Ownership)
	if err != nil {
		return p, err
	}
	p.Result = swiftcall.ResultSpec{Kind: kind, Reg: c.Result.Reg, Count: c.Result.Count, Ownership: ownership}
	return p, nil
}

func argSpec(a argument) (swiftcall.ArgSpec, error) {
	kind, err := argKind(a.Kind)
	if err != nil {
		return swiftcall.ArgSpec{}, err
	}
	width, align := a.Width, a.Align
	if width == 0 {
		width = 8
	}
	if align == 0 {
		align = width
	}
	ownership, err := ownership(a.Ownership)
	if err != nil {
		return swiftcall.ArgSpec{}, err
	}
	return swiftcall.ArgSpec{Kind: kind, Width: width, Align: align, Reg: a.Reg, Stack: -1, Count: a.Count, Ownership: ownership}, nil
}

func argKind(s string) (swiftcall.Kind, error) {
	switch s {
	case "int":
		return swiftcall.KindInt, nil
	case "float":
		return swiftcall.KindFloat, nil
	case "vector":
		return swiftcall.KindVector, nil
	default:
		return 0, fmt.Errorf("invalid argument kind %q", s)
	}
}

func resultKind(s string) (swiftcall.ResultKind, error) {
	switch s {
	case "none":
		return swiftcall.ResultNone, nil
	case "int":
		return swiftcall.ResultInt, nil
	case "float":
		return swiftcall.ResultFloat, nil
	case "vector":
		return swiftcall.ResultVector, nil
	default:
		return 0, fmt.Errorf("invalid result kind %q", s)
	}
}

func ownership(s string) (swiftcall.Ownership, error) {
	o := swiftcall.Ownership(s)
	switch o {
	case swiftcall.OwnershipNone, swiftcall.OwnershipBorrow, swiftcall.OwnershipCopy,
		swiftcall.OwnershipTake, swiftcall.OwnershipDestroy, swiftcall.OwnershipRetain,
		swiftcall.OwnershipRelease:
		return o, nil
	default:
		return "", fmt.Errorf("invalid ownership %q", s)
	}
}

func render(m manifest) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by s1gen; DO NOT EDIT.\n")
	b.WriteString("//go:build darwin && arm64\n\n")
	b.WriteString("package swiftui\n\n")
	b.WriteString("import \"github.com/tmc/swiftgo/swiftcall\"\n\n")
	for _, l := range m.Lookups {
		fmt.Fprintf(&b, "const s1%s = %q\n", l.Name, l.Value)
	}
	b.WriteByte('\n')
	for _, c := range m.Calls {
		fmt.Fprintf(&b, "const s1Symbol%s = %q\n", c.Name, c.Symbol)
		if c.Descriptor != "" {
			fmt.Fprintf(&b, "const s1Descriptor%s = %q\n", c.Name, c.Descriptor)
		}
	}
	b.WriteByte('\n')
	for _, c := range m.Calls {
		p, _ := callPlan(c)
		fmt.Fprintf(&b, "var s1%s = s1CallSpec{\n", c.Name)
		fmt.Fprintf(&b, "\tIdentity: %q,\n", c.Identity)
		fmt.Fprintf(&b, "\tMinimumMacOS: %q,\n", c.MinimumMacOS)
		if c.Descriptor != "" {
			fmt.Fprintf(&b, "\tDescriptor: s1Descriptor%s,\n", c.Name)
		}
		if len(c.Hidden) > 0 {
			b.WriteString("\tHidden: []string{")
			for i, h := range c.Hidden {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "%q", h.Name)
			}
			b.WriteString("},\n")
		}
		writePlan(&b, p, c.Name)
		b.WriteString("}\n\n")
	}
	b.WriteString("var s1CallPlans = []s1CallSpec{\n")
	for _, c := range m.Calls {
		fmt.Fprintf(&b, "\ts1%s,\n", c.Name)
	}
	b.WriteString("}\n\n")

	var identities []string
	for _, c := range m.Calls {
		identities = append(identities, c.Identity)
	}
	slices.Sort(identities)
	b.WriteString("var s1AcceptedIdentities = []string{\n")
	for _, identity := range identities {
		fmt.Fprintf(&b, "\t%q,\n", identity)
	}
	b.WriteString("}\n\n")
	identities = identities[:0]
	for _, l := range m.Lookups {
		identities = append(identities, l.Identity)
	}
	slices.Sort(identities)
	b.WriteString("var s1LookupIdentities = []string{\n")
	for _, identity := range identities {
		fmt.Fprintf(&b, "\t%q,\n", identity)
	}
	b.WriteString("}\n")
	return format.Source(b.Bytes())
}

func writePlan(b *bytes.Buffer, p swiftcall.Plan, name string) {
	b.WriteString("\tPlan: swiftcall.Plan{\n")
	fmt.Fprintf(b, "\t\tSymbol: s1Symbol%s,\n", name)
	if p.Self != swiftcall.SelfNone {
		fmt.Fprintf(b, "\t\tSelf: %s,\n", selfName(p.Self))
	}
	if p.IndirectResult {
		b.WriteString("\t\tIndirectResult: true,\n")
	}
	writeArgs(b, "Args", p.Args)
	writeArgs(b, "Hidden", p.Hidden)
	if p.Result.Kind != swiftcall.ResultNone || p.Result.Ownership != swiftcall.OwnershipNone {
		fmt.Fprintf(b, "\t\tResult: swiftcall.ResultSpec{Kind: %s, Reg: %d", resultName(p.Result.Kind), p.Result.Reg)
		if p.Result.Count != 0 {
			fmt.Fprintf(b, ", Count: %d", p.Result.Count)
		}
		if p.Result.Ownership != swiftcall.OwnershipNone {
			fmt.Fprintf(b, ", Ownership: %q", p.Result.Ownership)
		}
		b.WriteString("},\n")
	}
	b.WriteString("\t},\n")
}

func writeArgs(b *bytes.Buffer, label string, args []swiftcall.ArgSpec) {
	if len(args) == 0 {
		return
	}
	fmt.Fprintf(b, "\t\t%s: []swiftcall.ArgSpec{\n", label)
	for _, a := range args {
		fmt.Fprintf(b, "\t\t\t{Kind: %s, Width: %d, Align: %d, Reg: %d, Stack: -1", kindName(a.Kind), a.Width, a.Align, a.Reg)
		if a.Count != 0 {
			fmt.Fprintf(b, ", Count: %d", a.Count)
		}
		if a.Ownership != swiftcall.OwnershipNone {
			fmt.Fprintf(b, ", Ownership: %q", a.Ownership)
		}
		b.WriteString("},\n")
	}
	b.WriteString("\t\t},\n")
}

func kindName(k swiftcall.Kind) string {
	switch k {
	case swiftcall.KindInt:
		return "swiftcall.KindInt"
	case swiftcall.KindFloat:
		return "swiftcall.KindFloat"
	default:
		return "swiftcall.KindVector"
	}
}

func resultName(k swiftcall.ResultKind) string {
	switch k {
	case swiftcall.ResultInt:
		return "swiftcall.ResultInt"
	case swiftcall.ResultFloat:
		return "swiftcall.ResultFloat"
	case swiftcall.ResultVector:
		return "swiftcall.ResultVector"
	default:
		return "swiftcall.ResultNone"
	}
}

func selfName(k swiftcall.SelfKind) string {
	if k == swiftcall.SelfPointer {
		return "swiftcall.SelfPointer"
	}
	return "swiftcall.SelfMetatype"
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "s1gen:", err)
	os.Exit(1)
}

// renderWrappers emits the Go composition methods for calls carrying a
// wrapper spec. The output mirrors the hand-written bodies it replaces:
// each method delegates to buildStack with the call's plan and a no-word
// alignment callback (align "none").
func renderWrappers(m manifest) ([]byte, error) {
	var b bytes.Buffer
	needsFmt := false
	var body bytes.Buffer
	emittedDesc := map[string]bool{}
	for _, c := range m.Calls {
		for i := range c.allWrappers() {
			w := &c.allWrappers()[i]
			if !emittedDesc[w.DescriptorName] {
				emittedDesc[w.DescriptorName] = true
				fmt.Fprintf(&body, "const %s = %q\n\n", w.DescriptorName, w.Descriptor)
			}
			label := w.ContainerName
			if label == "" {
				label = w.Name
			}
			doc := fmt.Sprintf("// %s consumes children as a passthrough container; its initializer is the\n// measured %s plan.\n", w.Name, c.Name)
			switch w.Route {
			case "", "buildStack":
				if w.Helper == "" {
					writeStackBody(&body, w, c.Name, w.Name, "children ...*View", w.DescriptorName, doc)
					continue
				}
				// Public variadic method delegating through the helper's
				// descriptor parameter, then the descriptor-parameterized
				// helper carrying the buildStack body (required by the
				// wrong-descriptor refusal tests).
				fmt.Fprintf(&body, "%sfunc (a *App) %s(children ...*View) (*View, error) {\n", doc, w.Name)
				fmt.Fprintf(&body, "\treturn a.%s(%s, children)\n}\n\n", w.Helper, w.DescriptorName)
				writeStackBody(&body, w, c.Name, w.Helper, "descriptor string, children []*View", "descriptor", "")
			case "stack":
				fmt.Fprintf(&body, "%sfunc (a *App) %s(children ...*View) (*View, error) {\n", doc, w.Name)
				fmt.Fprintf(&body, "\treturn a.stack(%q, %s, %s, %s, children)\n}\n\n", label, w.DescriptorName, w.AlignSymbolName, w.InitializerSymbolName)
			case "stackS1":
				needsFmt = true
				params := fmt.Sprintf("alignment %s, children ...*View", w.EnumType)
				spacingArg := "nil"
				if w.Spacing {
					params = fmt.Sprintf("alignment %s, spacing float64, children ...*View", w.EnumType)
					spacingArg = "&spacing"
				}
				fmt.Fprintf(&body, "func (a *App) %s(%s) (*View, error) {\n", w.Name, params)
				b := &body
				fmt.Fprintf(b, "\tswitch alignment {\n")
				fmt.Fprintf(b, "\tcase %s:\n", w.EnumCase)
				fmt.Fprintf(b, "\t\treturn a.stackS1(%q, %s, %s, %s, %s, children)\n", label, w.DescriptorName, w.AlignCall, w.InitCall, spacingArg)
				fmt.Fprintf(b, "\tdefault:\n")
				fmt.Fprintf(b, "\t\treturn nil, fmt.Errorf(\"swiftui: unsupported %s alignment %%d\", alignment)\n", w.Axis)
				b.WriteString("\t}\n}\n\n")
			}
		}
	}
	b.WriteString("// Code generated by s1gen; DO NOT EDIT.\n")
	b.WriteString("//go:build darwin && arm64\n\n")
	b.WriteString("package swiftui\n\n")
	if needsFmt {
		b.WriteString("import (\n\t\"fmt\"\n\n")
	}
	b.WriteString("\t\"github.com/tmc/swiftgo/swiftcall\"\n")
	if needsFmt {
		b.WriteString(")\n")
	} else {
		b.WriteString("\n")
	}
	b.Write(body.Bytes())
	return format.Source(b.Bytes())
}

func writeStackBody(b *bytes.Buffer, w *wrapperSpec, callName, name, params, descExpr, doc string) {
	if doc != "" {
		b.WriteString(doc)
	}
	fmt.Fprintf(b, "func (a *App) %s(%s) (*View, error) {\n", name, params)
	fmt.Fprintf(b, "\treturn a.buildStack(%q, %s, children, nil,\n", w.Name, descExpr)
	switch w.Align {
	case "none":
		b.WriteString("\t\tfunc() ([]uintptr, error) { return nil, nil },\n")
	case "getter":
		b.WriteString("\t\tfunc() ([]uintptr, error) {\n")
		fmt.Fprintf(b, "\t\t\tr, err := a.executeS1(s1%s, 0, 0, nil, nil)\n", w.AlignGetter)
		b.WriteString("\t\t\tif err != nil {\n\t\t\t\treturn nil, err\n\t\t\t}\n")
		if w.AlignWords == 1 {
			b.WriteString("\t\t\treturn []uintptr{r.R1}, nil\n")
		} else {
			b.WriteString("\t\t\treturn []uintptr{r.R1, r.R2}, nil\n")
		}
		b.WriteString("\t\t},\n")
	}
	b.WriteString("\t\tfunc(result uintptr, args []swiftcall.Arg, hidden map[string]uintptr) error {\n")
	fmt.Fprintf(b, "\t\t\t_, err := a.executeS1(s1%s, 0, result, args, hidden)\n", callName)
	b.WriteString("\t\t\treturn err\n")
	b.WriteString("\t\t})\n}\n\n")
}
