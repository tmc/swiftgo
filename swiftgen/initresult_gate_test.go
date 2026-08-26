package swiftgen

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// This gate holds the initializer result-convention predicate (initresult.go)
// against COMPILED evidence rather than against an argument. The evidence is
// testdata/initresult/caller-decls.ll: the caller-side LLVM declarations swiftc
// emits for struct initializers of frozen and resilient structs at one, two,
// four and five words. The provenance note matters — these are the declarations
// a CALLER of the module sees, which is the position swiftgen occupies, and
// they are read as text, not re-derived from the same lowering the predicate
// encodes.
//
// The corpus is deliberately paired: FrozenOne and ResilientOne are the same
// eight bytes and have opposite conventions, so a predicate that decided on
// size cannot pass this gate.
//
// Three plants keep the gate from passing by finding nothing:
//   - a planted DECOY declaration the enumerator must find, so a run that
//     matched zero lines cannot report PASS;
//   - a planted VIOLATION record whose observed convention contradicts the
//     predicate, which the checker must report RED;
//   - a MUTATION TOOTH: initResultIsClassProxy is the categorical rule this
//     slice replaced, and the same checker over the same corpus must go RED
//     on it. A tooth that finds nothing is itself a failure.

// irRecord is one measured initializer declaration.
type irRecord struct {
	symbol string
	// indirect is the observed convention: the declaration returns void
	// and takes a leading `ptr noalias sret(...)` parameter.
	indirect bool
	// words is the number of result registers a direct return occupies.
	words int
}

var irDeclare = regexp.MustCompile(`^declare swiftcc (.*?) @"([^"]+)"\((.*)\)`)

// enumerateIR reads the declarations out of an LLVM IR text. It reports what
// the compiler said, and nothing about what the predicate believes.
func enumerateIR(t *testing.T, text string) []irRecord {
	t.Helper()
	var recs []irRecord
	for _, line := range strings.Split(text, "\n") {
		m := irDeclare.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		ret, sym, params := m[1], m[2], m[3]
		switch {
		case ret == "void":
			if !strings.Contains(params, "sret(") {
				t.Fatalf("%s: void return with no sret parameter: %q", sym, line)
			}
			recs = append(recs, irRecord{symbol: sym, indirect: true})
		case ret == "i64":
			recs = append(recs, irRecord{symbol: sym, words: 1})
		case strings.HasPrefix(ret, "{"):
			n := strings.Count(ret, "i64")
			if n == 0 {
				t.Fatalf("%s: aggregate return %q holds no i64", sym, ret)
			}
			recs = append(recs, irRecord{symbol: sym, words: n})
		default:
			t.Fatalf("%s: unclassified return type %q", sym, ret)
		}
	}
	return recs
}

// irSourceFact is the source-level fact about a corpus entry that the IR text
// does not carry: whether the struct is @frozen, and its initializer's Go
// parameter spellings as receiverParams would produce them.
type irSourceFact struct {
	frozen bool
	params []string
}

// irCorpus is the source side of testdata/initresult/caller-decls.ll. The
// Swift the declarations were compiled from:
//
//	@frozen public struct FrozenOne  { public var a: Int; public init(a: Int) }
//	@frozen public struct FrozenPair { public var a, b: Int; public init(a: Int, b: Int) }
//	@frozen public struct FrozenFour { public var a,b,c,d: Int; public init(a:b:c:d:) }
//	@frozen public struct FrozenFive { public var a,b,c,d,e: Int; public init(a:b:c:d:e:) }
//	public struct ResilientOne  { public var a: Int; public init(a: Int) }
//	public struct ResilientPair { public var a, b: Int; public init(a: Int, b: Int) }
//
// compiled with -enable-library-evolution and read from a separate client
// module.
var irCorpus = map[string]irSourceFact{
	`$s1m9FrozenOneV1aACSi_tcfC`:              {frozen: true, params: []string{"int"}},
	`$s1m10FrozenPairV1a1bACSi_SitcfC`:        {frozen: true, params: []string{"int", "int"}},
	`$s2m410FrozenFourV1a1b1c1dACSi_S3itcfC`:  {frozen: true, params: []string{"int", "int", "int", "int"}},
	`$s1m10FrozenFiveV1a1b1c1d1eACSi_S4itcfC`: {frozen: true, params: []string{"int", "int", "int", "int", "int"}},
	`$s1m12ResilientOneV1aACSi_tcfC`:          {frozen: false, params: []string{"int"}},
	`$s1m13ResilientPairV1a1bACSi_SitcfC`:     {frozen: false, params: []string{"int", "int"}},
}

// predicateFunc is the shape both the real predicate and the mutation tooth's
// proxy present to the checker.
type predicateFunc func(isClass, frozen bool, initParams []string) (swiftcall.ResultSpec, bool, string)

// initResultIsClassProxy is the MUTATION TOOTH: the categorical rule this
// slice replaced — class in x0, every non-class through x8. It is kept here,
// beside its refutation, so that reverting the predicate to it is a change
// this gate reports rather than a change nothing sees.
func initResultIsClassProxy(isClass, frozen bool, initParams []string) (swiftcall.ResultSpec, bool, string) {
	if isClass {
		return swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}, false, ""
	}
	return swiftcall.ResultSpec{Kind: swiftcall.ResultNone}, true, ""
}

// checkIR compares a predicate against the measured records and returns one
// message per disagreement. A refusal is accepted only where the measured
// convention is indirect: refusing to name a convention is conservative there
// (the resilient path already covers it), while refusing a type the compiler
// returns in registers would be a wrong answer, not a cautious one.
func checkIR(recs []irRecord, corpus map[string]irSourceFact, p predicateFunc) []string {
	var bad []string
	for _, r := range recs {
		fact, ok := corpus[r.symbol]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: no source fact recorded", r.symbol))
			continue
		}
		spec, indirect, refuse := p(false, fact.frozen, fact.params)
		if refuse != "" {
			if !r.indirect {
				bad = append(bad, fmt.Sprintf("%s: predicate refused (%s) but the compiler returns it directly in %d register(s)", r.symbol, refuse, r.words))
			}
			continue
		}
		if indirect != r.indirect {
			bad = append(bad, fmt.Sprintf("%s: predicate indirect=%t, compiled declaration indirect=%t", r.symbol, indirect, r.indirect))
			continue
		}
		if r.indirect {
			continue
		}
		got := spec.Count
		if got == 0 {
			got = 1
		}
		if spec.Kind != swiftcall.ResultInt || got != r.words {
			bad = append(bad, fmt.Sprintf("%s: predicate result %v count %d, compiled declaration returns %d i64 register(s)", r.symbol, spec.Kind, got, r.words))
		}
	}
	return bad
}

func TestInitResultAgainstCompiledDeclarations(t *testing.T) {
	const path = "testdata/initresult/caller-decls.ll"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)

	recs := enumerateIR(t, text)

	// Population: the gate is worthless over an empty or one-regime corpus.
	if len(recs) != len(irCorpus) {
		t.Fatalf("%s: enumerated %d declarations, recorded %d source facts", path, len(recs), len(irCorpus))
	}
	if len(recs) < 6 {
		t.Fatalf("%s: enumerated %d declarations; the corpus must hold at least 6", path, len(recs))
	}
	var frozen, resilient, direct, indirect int
	for _, r := range recs {
		if irCorpus[r.symbol].frozen {
			frozen++
		} else {
			resilient++
		}
		if r.indirect {
			indirect++
		} else {
			direct++
		}
	}
	if frozen == 0 || resilient == 0 {
		t.Fatalf("corpus is one-regime: %d frozen, %d resilient", frozen, resilient)
	}
	if direct == 0 || indirect == 0 {
		t.Fatalf("corpus is one-convention: %d direct, %d indirect", direct, indirect)
	}
	// The size counter-example must be present, or a size-based predicate
	// would pass this gate: two one-Int structs, opposite conventions.
	var one, oneR *irRecord
	for i := range recs {
		switch recs[i].symbol {
		case `$s1m9FrozenOneV1aACSi_tcfC`:
			one = &recs[i]
		case `$s1m12ResilientOneV1aACSi_tcfC`:
			oneR = &recs[i]
		}
	}
	if one == nil || oneR == nil {
		t.Fatal("corpus is missing the one-word frozen/resilient pair")
	}
	if one.indirect || !oneR.indirect {
		t.Fatalf("the one-word pair does not disagree: frozen indirect=%t, resilient indirect=%t", one.indirect, oneR.indirect)
	}

	// PLANTED DECOY. A declaration appended to the same text must be found
	// by the same enumerator in the same run. A run that matched nothing
	// cannot reach a PASS past this.
	const decoySym = `$s1m12PlantedDecoyV1aACSi_tcfC`
	decoyText := text + "\ndeclare swiftcc i64 @\"" + decoySym + "\"(i64) #0\n"
	withDecoy := enumerateIR(t, decoyText)
	if len(withDecoy) != len(recs)+1 {
		t.Fatalf("planted decoy: enumerator found %d declarations, want %d", len(withDecoy), len(recs)+1)
	}
	found := false
	for _, r := range withDecoy {
		if r.symbol == decoySym {
			found = true
			if r.indirect || r.words != 1 {
				t.Errorf("planted decoy classified indirect=%t words=%d; want direct in 1 register", r.indirect, r.words)
			}
		}
	}
	if !found {
		t.Fatal("planted decoy not found by the enumerator; the gate cannot report a pass")
	}

	// The real check.
	if bad := checkIR(recs, irCorpus, initResult); len(bad) != 0 {
		t.Errorf("predicate disagrees with the compiled declarations:\n\t%s", strings.Join(bad, "\n\t"))
	}

	// PLANTED VIOLATION. One record's observed convention is flipped; the
	// same checker must report it. A checker that stayed silent here would
	// be silent on a real disagreement too.
	violated := append([]irRecord(nil), recs...)
	for i := range violated {
		if violated[i].symbol == `$s1m9FrozenOneV1aACSi_tcfC` {
			violated[i].indirect = true
			violated[i].words = 0
		}
	}
	if bad := checkIR(violated, irCorpus, initResult); len(bad) == 0 {
		t.Error("planted violation: checker reported no disagreement on a record whose observed convention was flipped")
	}

	// MUTATION TOOTH. The categorical isClass proxy must go RED against the
	// same corpus, and it must go red on the FROZEN entries specifically —
	// a tooth that only fired on a resilient entry would not be measuring
	// the discrimination this slice added.
	toothed := checkIR(recs, irCorpus, initResultIsClassProxy)
	if len(toothed) == 0 {
		t.Error("mutation tooth is blunt: the categorical isClass proxy passed the compiled-declaration check")
	}
	frozenHits := 0
	for _, msg := range toothed {
		for sym, fact := range irCorpus {
			if fact.frozen && strings.HasPrefix(msg, sym+":") {
				frozenHits++
			}
		}
	}
	if frozenHits < 3 {
		t.Errorf("mutation tooth fired on %d frozen entries (%d messages); want at least 3\n\t%s", frozenHits, len(toothed), strings.Join(toothed, "\n\t"))
	}
}

// TestInitResultRefusesRatherThanGuesses pins the refusals: a frozen struct
// whose initializer signature does not determine the stored layout, and a
// frozen struct past the measured register limit, are refused BY NAME. The
// old categorical rule answered both with a confident x8.
func TestInitResultRefusesRatherThanGuesses(t *testing.T) {
	cases := []struct {
		name   string
		frozen bool
		params []string
		refuse bool
	}{
		{name: "frozen no parameters", frozen: true, params: nil, refuse: true},
		{name: "frozen non-Int parameter", frozen: true, params: []string{"int", "float64"}, refuse: true},
		{name: "frozen five words", frozen: true, params: []string{"int", "int", "int", "int", "int"}, refuse: true},
		{name: "frozen four words", frozen: true, params: []string{"int", "int", "int", "int"}, refuse: false},
		{name: "resilient non-Int parameter", frozen: false, params: []string{"float64"}, refuse: false},
		{name: "resilient no parameters", frozen: false, params: nil, refuse: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, refuse := initResult(false, c.frozen, c.params)
			if (refuse != "") != c.refuse {
				t.Fatalf("initResult(false, %t, %v) refuse = %q; want refusal %t", c.frozen, c.params, refuse, c.refuse)
			}
		})
	}
	// A class initializer returns in x0 whatever the parent's frozenness,
	// and is never refused.
	for _, frozen := range []bool{false, true} {
		spec, indirect, refuse := initResult(true, frozen, []string{"int"})
		if refuse != "" || indirect || spec.Kind != swiftcall.ResultInt || spec.Reg != 0 {
			t.Errorf("initResult(true, %t, [int]) = %v, indirect %t, refuse %q; want x0 direct", frozen, spec, indirect, refuse)
		}
	}
}
