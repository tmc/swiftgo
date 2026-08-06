package swiftinterface

import (
	"bufio"
	"io"
	"os"
	"strings"
)

type DeclKind string

const (
	KindStruct DeclKind = "struct"
	KindClass  DeclKind = "class"
	KindEnum   DeclKind = "enum"
	KindFunc   DeclKind = "func"
	KindVar    DeclKind = "var"
	KindInit   DeclKind = "init"
)

type Verdict string

const (
	VerdictDirect             Verdict = "direct"
	VerdictStub               Verdict = "stub"
	VerdictNoSymbol           Verdict = "no-symbol"
	VerdictDispatchUnmeasured Verdict = "dispatch-unmeasured"
	VerdictWitnessDispatch    Verdict = "witness-dispatch"
	VerdictClassDispatch      Verdict = "class-dispatch"
	VerdictAccessorCoroutine  Verdict = "accessor-coroutine"
	VerdictAmbiguousEntry     Verdict = "ambiguous-entry"
	VerdictInlinable          Verdict = "inlinable"
	VerdictGeneric            Verdict = "generic"
	VerdictGenericRuntime     Verdict = "generic-runtime"
	VerdictAsync              Verdict = "async"
	VerdictActorIsolated      Verdict = "actor-isolated"
	VerdictAsyncCompletion    Verdict = "async-completion"
	VerdictUnsupportedType    Verdict = "unsupported-type"
	VerdictUnsupportedShape   Verdict = "unsupported-shape"
	VerdictNeedsSwiftShim     Verdict = "needs-swift-shim"
	VerdictUnmeasured         Verdict = "unmeasured"
	VerdictCallbackC          Verdict = "callback-c"
	VerdictCallbackBlock      Verdict = "callback-block"
	VerdictCallbackSwift      Verdict = "callback-swift"
	VerdictCallbackEscaping   Verdict = "callback-escaping"
	VerdictClosureReturn      Verdict = "closure-return"
)

type Param struct {
	Label string
	Name  string
	Type  string
}

type Decl struct {
	Module     string
	ParentType string
	Name       string
	Kind       DeclKind
	Labels     []string
	Params     []Param
	Results    []string
	IsStatic   bool
	IsThrows   bool
	IsMutating bool
	Attributes []string
	Verdict    Verdict
	Reason     string
}

// Parse reads from r and parses .swiftinterface contents.
func Parse(r io.Reader, module string) ([]Decl, error) {
	scanner := bufio.NewScanner(r)
	var decls []Decl
	var currentAttributes []string

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}

		if strings.HasPrefix(line, "@") {
			parts := strings.Split(line, " ")
			for _, p := range parts {
				if strings.HasPrefix(p, "@") {
					currentAttributes = append(currentAttributes, p)
				}
			}
			if !strings.Contains(line, "func ") && !strings.Contains(line, "struct ") && !strings.Contains(line, "class ") && !strings.Contains(line, "var ") {
				continue
			}
		}

		words := strings.Fields(line)
		for _, w := range words {
			if strings.HasPrefix(w, "@") {
				currentAttributes = append(currentAttributes, w)
			}
		}

		var kind DeclKind
		if strings.Contains(line, "func ") {
			kind = KindFunc
		} else if strings.Contains(line, "struct ") {
			kind = KindStruct
		} else if strings.Contains(line, "class ") {
			kind = KindClass
		} else if strings.Contains(line, "var ") {
			kind = KindVar
		} else if strings.Contains(line, "init(") {
			kind = KindInit
		} else {
			currentAttributes = nil
			continue
		}

		d := Decl{
			Module:     module,
			Kind:       kind,
			Attributes: currentAttributes,
		}

		if strings.Contains(line, "static ") {
			d.IsStatic = true
		}
		if strings.Contains(line, "mutating ") {
			d.IsMutating = true
		}
		if strings.Contains(line, "throws") {
			d.IsThrows = true
		}

		if kind == KindFunc {
			idx := strings.Index(line, "func ")
			if idx != -1 {
				rest := line[idx+5:]
				parenIdx := strings.Index(rest, "(")
				if parenIdx != -1 {
					d.Name = strings.TrimSpace(rest[:parenIdx])
				}
			}
			
			parenStart := strings.Index(line, "(")
			parenEnd := strings.LastIndex(line, ")")
			if parenStart != -1 && parenEnd != -1 && parenStart < parenEnd {
				paramsStr := line[parenStart+1 : parenEnd]
				if strings.TrimSpace(paramsStr) != "" {
					parts := strings.Split(paramsStr, ",")
					for range parts {
						d.Params = append(d.Params, Param{})
					}
				}
			}
		} else if kind == KindStruct || kind == KindClass {
			kw := "struct "
			if kind == KindClass {
				kw = "class "
			}
			idx := strings.Index(line, kw)
			if idx != -1 {
				rest := line[idx+len(kw):]
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					d.Name = fields[0]
					if colonIdx := strings.Index(d.Name, ":"); colonIdx != -1 {
						d.Name = d.Name[:colonIdx]
					}
				}
			}
		}

		if strings.Contains(line, "<") && strings.Contains(line, ">") {
			d.Attributes = append(d.Attributes, "generic_sig")
		}

		if strings.Contains(line, "async") {
			d.Attributes = append(d.Attributes, "async_sig")
		}

		decls = append(decls, d)
		currentAttributes = nil
	}
	return decls, scanner.Err()
}

func ParseFile(path string) ([]Decl, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f, "")
}

func Classify(d *Decl, handle uintptr) {
	for _, attr := range d.Attributes {
		if strings.HasPrefix(attr, "@inlinable") || strings.HasPrefix(attr, "@_alwaysEmitIntoClient") {
			d.Verdict = VerdictInlinable
			d.Reason = "inlinable attribute"
			return
		}
		if attr == "async_sig" {
			d.Verdict = VerdictAsync
			d.Reason = "async signature"
			return
		}
		if attr == "generic_sig" {
			d.Verdict = VerdictGeneric
			d.Reason = "generic signature"
			return
		}
	}

	if len(d.Params) > 7 {
		d.Verdict = VerdictUnsupportedShape
		d.Reason = "stack arguments"
		return
	}

	// The trampoline populates general-purpose registers only. A float or
	// vector argument travels in v0 through v7, which nothing writes, so
	// the callee would read whatever the register last held. Refusing is
	// the whole point: a binding that reads a stale register returns a
	// plausible number rather than faulting.
	for _, p := range d.Params {
		if isFloatOrVector(p.Type) {
			d.Verdict = VerdictUnsupportedType
			d.Reason = "float or vector argument needs v0-v7 lowering"
			return
		}
	}
	for _, r := range d.Results {
		if isFloatOrVector(r) {
			d.Verdict = VerdictUnsupportedType
			d.Reason = "float or vector result needs v0-v7 lowering"
			return
		}
	}

	if handle != 0 {
		d.Verdict = VerdictStub
		d.Reason = "needs stub"
		return
	}

	d.Verdict = VerdictDirect
	d.Reason = "direct call"
}

// floatTypes are the Swift types lowered to the floating-point and vector
// register file rather than to general-purpose registers.
var floatTypes = map[string]bool{
	"Float":   true,
	"Double":  true,
	"Float16": true,
	"Float32": true,
	"Float64": true,
	"Float80": true,
	"CGFloat": true,
	"CFloat":  true,
	"CDouble": true,
}

// isFloatOrVector reports whether a parameter or result type travels in the
// floating-point and vector registers. Optional and module-qualified spellings
// are unwrapped; SIMD types are matched by name because they are generic over
// their scalar.
func isFloatOrVector(typ string) bool {
	t := strings.TrimSpace(typ)
	t = strings.TrimSuffix(t, "?")
	t = strings.TrimSuffix(t, "!")
	if i := strings.LastIndex(t, "."); i >= 0 {
		t = t[i+1:]
	}
	if floatTypes[t] {
		return true
	}
	return strings.HasPrefix(t, "SIMD") || strings.HasPrefix(t, "simd_")
}
