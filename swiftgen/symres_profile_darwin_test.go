package swiftgen

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// symresProfileRecord is one refused declaration of the two symbol-resolution
// families, with the cause of the refusal re-derived step by step and, for a
// property, the mangler's candidate checked against the SDK .tbd stub.
type symresProfileRecord struct {
	Module         string `json:"module"`
	Identity       string `json:"identity"`
	Reason         string `json:"reason"`
	Scope          string `json:"scope"`
	ScopeName      string `json:"scope_name,omitempty"`
	Parent         string `json:"parent,omitempty"`
	ParentKnd      string `json:"parent_kind,omitempty"`
	Name           string `json:"name"`
	Type           string `json:"type,omitempty"`
	Accessors      string `json:"accessors,omitempty"`
	IsLet          bool   `json:"is_let,omitempty"`
	ExtRaw         string `json:"ext_raw,omitempty"`
	ExtNom         string `json:"ext_nominal,omitempty"`
	ExtMod         string `json:"ext_module,omitempty"`
	ExtNested      bool   `json:"ext_nested,omitempty"`
	ExtWhy         string `json:"ext_why,omitempty"`
	ODI            string `json:"originally_defined_in,omitempty"`
	MangleMod      string `json:"mangling_module,omitempty"`
	ParentFrozen   bool   `json:"parent_frozen,omitempty"`
	ParentGeneric  bool   `json:"parent_generic,omitempty"`
	ParentInh      bool   `json:"parent_inh,omitempty"`
	ParentClassInh bool   `json:"parent_class_inh,omitempty"`
	ParentFinal    bool   `json:"parent_final,omitempty"`
	NestedInExt    bool   `json:"nested_in_ext,omitempty"`
	ReceiverBuilt  bool   `json:"receiver_built"`
	ValueChain     bool   `json:"value_chain"`
	DirectInit     bool   `json:"direct_init"`
	Available      bool   `json:"available"`

	Cause      string   `json:"cause"`
	Symbol     string   `json:"symbol,omitempty"`
	MangleErr  string   `json:"mangle_err,omitempty"`
	InTBD      bool     `json:"in_tbd"`
	Dlsym      bool     `json:"dlsym"`
	Candidates []string `json:"candidates,omitempty"`
	MissClass  string   `json:"miss_class,omitempty"`
}

var tbdSymbolRE = regexp.MustCompile(`'(_\$s[A-Za-z0-9_]+)'`)

func loadTBD(sdk, mod string) map[string]bool {
	data, err := os.ReadFile(filepath.Join(sdk, "System/Library/Frameworks", mod+".framework", mod+".tbd"))
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, m := range tbdSymbolRE.FindAllStringSubmatch(string(data), -1) {
		out[m[1]] = true
	}
	return out
}

// TestSymresProfile writes the symbol-resolution refusal population of the
// SDK to $SWIFTGO_SYMRES_PROFILE/profile.json. It is a measurement, not a
// gate, and runs only when asked.
func TestSymresProfile(t *testing.T) {
	outDir := os.Getenv("SWIFTGO_SYMRES_PROFILE")
	if outDir == "" {
		t.Skip("SWIFTGO_SYMRES_PROFILE not set")
	}
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	findOut, err := exec.Command("sh", "-c", "find "+sdk+"/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface").Output()
	if err != nil {
		t.Fatal(err)
	}
	ifaces := strings.Split(strings.TrimSpace(string(findOut)), "\n")
	sort.Strings(ifaces)

	var records []symresProfileRecord
	for _, iface := range ifaces {
		var mod string
		for _, p := range strings.Split(iface, "/") {
			if strings.HasSuffix(p, ".framework") {
				mod = strings.TrimSuffix(p, ".framework")
				break
			}
		}
		if mod == "" {
			continue
		}
		parsed, err := swiftinterface.ParseModuleFile(iface, mod)
		if err != nil {
			t.Logf("parse %s: %v", mod, err)
			continue
		}
		for i := range parsed.Decls {
			parsed.Decls[i].Module = mod
			swiftinterface.Classify(&parsed.Decls[i], 0)
		}
		dylib := "/System/Library/Frameworks/" + mod + ".framework/" + mod
		probe, err := ProbeImage(dylib)
		if err != nil {
			t.Logf("probe %s: %v", mod, err)
			continue
		}
		req, err := RequirementsFor(mod, "arm64e")
		if err != nil {
			req = Requirements(mod)
		}
		g := Generator{Module: mod, Library: dylib, Interface: iface, Header: parsed.Header, MinimumMacOS: "26.0",
			Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases, Probe: probe, Require: &req}
		res, err := g.Generate()
		if err != nil {
			t.Logf("generate %s: %v", mod, err)
			continue
		}
		var tbd map[string]bool
		for _, ref := range res.Refused {
			isProp := ref.Reason == "property accessor is unresolved or unsupported"
			isNested := strings.Contains(ref.Reason, "nested extension")
			if !isProp && !isNested {
				continue
			}
			d := &g.Decls[ref.Index]
			r := symresProfileRecord{Module: mod, Identity: ref.Identity, Reason: ref.Reason, Scope: string(d.Scope), ScopeName: d.ScopeName,
				Parent: d.ParentType, ParentKnd: string(d.ParentKind), Name: d.Name, Accessors: strings.Join(d.Accessors, ","), IsLet: d.IsLet,
				ExtRaw: d.ExtensionRawTarget, ExtNom: d.ExtensionNominal, ExtMod: d.ExtensionModule, ExtNested: d.ExtensionNested, ExtWhy: d.ExtensionResolutionWhy,
				MangleMod: d.ManglingModule}
			if len(d.Results) == 1 {
				r.Type = d.Results[0]
			}
			r.ParentFrozen, r.ParentGeneric, r.ParentInh, r.ParentClassInh, r.ParentFinal, r.NestedInExt = d.ParentFrozen, d.ParentGeneric, d.ParentHasInheritance, d.ParentHasClassInheritance, d.ParentFinal, d.NestedInExtension
			r.ValueChain = g.valueChain(d.ParentType)
			r.Available, _ = d.MacOSAvailability(g.MinimumMacOS)
			for _, rb := range res.Receivers {
				if rb.TypeName == d.ParentType {
					r.ReceiverBuilt = true
				}
			}
			for j := range g.Decls {
				e := &g.Decls[j]
				if e.Kind == swiftinterface.KindInit && e.ParentType == d.ParentType && e.Scope == swiftinterface.ScopeType && e.Verdict == swiftinterface.VerdictDirect {
					r.DirectInit = true
				}
			}
			for _, o := range d.OriginallyDefinedIn {
				r.ODI += o.Module + "@" + o.Platform + ";"
			}
			if isNested {
				r.Cause = "nested-extension"
				records = append(records, r)
				continue
			}
			if tbd == nil {
				tbd = loadTBD(sdk, mod)
			}
			r.Cause = symresPropertyCause(&g, d, probe, tbd, &r)
			records = append(records, r)
		}
	}
	data, _ := json.MarshalIndent(records, "", " ")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "profile.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d records", len(records))
}

// symresPropertyCause walks propertyBinding's decisions in order and names the
// first one that refused.
func symresPropertyCause(g *Generator, d *swiftinterface.Decl, probe func(string) error, tbd map[string]bool, r *symresProfileRecord) string {
	if d.Name == "" || d.IsStatic || len(d.Results) != 1 {
		return "shape"
	}
	goResult, ok := receiverGoType(d.Results[0])
	if !ok {
		return "unsupported-type"
	}
	switch goResult {
	case "int", "int64", "int32", "int16", "int8", "uint", "uint64", "uint32", "uint16", "uint8", "string", "bool", "float64", "float32":
	default:
		return "unsupported-type"
	}
	for _, a := range d.Accessors {
		if a == "_read" || a == "_modify" || a == "unsafeAddress" || a == "unsafeMutableAddress" {
			return "coroutine-accessor"
		}
	}
	hasGetter := len(d.Accessors) == 0
	hasSetter := len(d.Accessors) == 0 && !d.IsLet
	for _, a := range d.Accessors {
		if a == "get" {
			hasGetter = true
		}
		if a == "set" {
			hasSetter = true
		}
	}
	if !hasGetter {
		return "no-getter"
	}
	var module, nominal string
	var kind swiftmangle.Nominal
	var nominalModule string
	if d.Scope == swiftinterface.ScopeExtension {
		if !d.ExtensionResolved {
			return "extension-unresolved: " + d.ExtensionResolutionWhy
		}
		module = g.extensionManglingModuleOf(d)
		nominal = d.ExtensionNominal
		nominalModule = d.ExtensionModule
		switch d.ExtensionNominalKind {
		case swiftinterface.KindStruct:
			kind = swiftmangle.Struct
		case swiftinterface.KindClass:
			kind = swiftmangle.Class
		case swiftinterface.KindEnum:
			kind = swiftmangle.Enum
		default:
			return "extension-kind"
		}
		r.Cause = "extension"
	} else {
		module = g.manglingModuleOf(d)
		nominal = d.ParentType
		k, ok := g.nominalKind(d.ParentType)
		if !ok {
			return "parent-kind-unread"
		}
		kind = k
	}
	if module == "" {
		return "mangling-module-unread"
	}
	kinds := g.manglingTypeKinds(module, nominal, d.Results)
	if nominalModule != "" && nominalModule != module {
		for k, v := range g.manglingTypeKinds(nominalModule, nominal, nil) {
			kinds[k] = v
		}
	}
	p := swiftmangle.Property{Module: module, Nominal: nominal, NominalKind: kind, NominalModule: nominalModule, Name: d.Name, Type: d.Results[0], TypeKinds: kinds}
	getter, err := swiftmangle.MangleAccessor(p, swiftmangle.Get)
	if err != nil {
		r.MangleErr = err.Error()
		return "mangle-error"
	}
	r.Symbol = getter
	r.InTBD = tbd["_"+getter]
	r.Dlsym = probe(getter) == nil
	setterWidth := (goResult != "int" && goResult != "bool" && goResult != "float64") && hasSetter
	if !r.Dlsym {
		r.MissClass = symresMissClass(getter, nominal, d.Name, tbd, r)
		if r.InTBD {
			return "getter-in-tbd-dlsym-fails"
		}
		return "getter-unresolved"
	}
	if setterWidth {
		return "setter-width"
	}
	if d.Scope == swiftinterface.ScopeExtension {
		return "extension-scope-refused"
	}
	if hasSetter {
		setter, err := swiftmangle.MangleAccessor(p, swiftmangle.Set)
		if err != nil {
			r.MangleErr = err.Error()
			return "setter-mangle-error"
		}
		if probe(setter) != nil {
			r.Symbol = setter
			r.InTBD = tbd["_"+setter]
			return "setter-unresolved"
		}
	}
	return "unknown"
}

// symresMissClass looks in the .tbd for symbols carrying the property's name
// and the nominal's last identifier, and classifies the miss from what it
// finds.
func symresMissClass(want, nominal, name string, tbd map[string]bool, r *symresProfileRecord) string {
	last := nominal
	if i := strings.LastIndex(nominal, "."); i >= 0 {
		last = nominal[i+1:]
	}
	nameTok := itoa(len(name)) + name
	nomTok := itoa(len(last)) + last
	var cands []string
	for s := range tbd {
		if strings.HasSuffix(s, "vg") && strings.Contains(s, nameTok) && strings.Contains(s, nomTok) {
			cands = append(cands, s)
		}
	}
	sort.Strings(cands)
	if len(cands) > 8 {
		cands = cands[:8]
	}
	r.Candidates = cands
	if len(cands) == 0 {
		return "absent"
	}
	for _, c := range cands {
		if strings.Contains(c, "LL") || strings.Contains(c, "33_") {
			return "private-discriminator"
		}
	}
	for _, c := range cands {
		if strings.Contains(c, "E"+nameTok) || strings.Contains(c, "0A") || strings.Contains(c, "E") && !strings.Contains(want, "E") {
			return "context-or-module"
		}
	}
	return "other"
}

func itoa(n int) string {
	return strings.TrimSpace(strings.Repeat(" ", 0) + intToString(n))
}

func intToString(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
