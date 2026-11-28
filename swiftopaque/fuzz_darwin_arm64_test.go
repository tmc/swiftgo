//go:build darwin && arm64

package swiftopaque_test

import (
	"errors"
	"strings"
	"testing"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftopaque"
	"github.com/tmc/swiftgo/swiftruntime"
)

type stubResolver struct {
	addr uintptr
	err  error
}

func (s stubResolver) Symbol(name string) (uintptr, error) {
	if s.err != nil {
		return 0, s.err
	}
	return s.addr, nil
}

func FuzzDescriptorSymbolAndValidation(f *testing.F) {
	image, err := swiftcall.Open(libPath)
	if err != nil {
		f.Fatalf("swiftcall.Open: %v", err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(libPath); err != nil {
		f.Fatalf("rt.Load: %v", err)
	}
	f.Cleanup(func() { _ = rt.Close() })

	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open (closed): %v", err)
	}
	closedRT.Close()

	directFn, err := swiftopaque.Open(rt, image, symOpaqueDirect, 1)
	if err != nil {
		f.Fatalf("Open(direct): %v", err)
	}
	pairFn, err := swiftopaque.Open(rt, image, symOpaquePair, 2)
	if err != nil {
		f.Fatalf("Open(pair): %v", err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		f.Fatalf("TypeByMangledName(Si): %v", err)
	}

	f.Add("", 1, 0)
	f.Add("QOMQ", 1, 0)
	f.Add(symOpaqueDirect, 1, 0)
	f.Add(symOpaqueDirect, 0, -1)
	f.Add(symOpaqueDirect+"QOMQ", 1, 1)
	f.Add(symOpaqueDirect+"\x00bad", 1, 2)
	f.Add(symEraseDirect, 1, 0)
	f.Add("$s12swiftfixture14t2bxOpaquePairyQr_QR_tSiF", 2, 2)
	f.Add(strings.Repeat("a", 512), -5, 100)

	f.Fuzz(func(t *testing.T, symbol string, results int, index int) {
		if len(symbol) > 2048 {
			symbol = symbol[:2048]
		}

		// 1. DescriptorSymbol invariants.
		desc := swiftopaque.DescriptorSymbol(symbol)
		if !strings.HasSuffix(desc, "QOMQ") {
			t.Fatalf("DescriptorSymbol(%q) = %q, missing QOMQ suffix", symbol, desc)
		}
		if strings.TrimSuffix(desc, "QOMQ") != symbol {
			t.Fatalf("DescriptorSymbol(%q) = %q, prefix mismatch", symbol, desc)
		}

		// 2. Open validation with arbitrary symbols, counts, nil/closed runtimes, and stub resolvers.
		if _, err := swiftopaque.Open(nil, image, symbol, results); err == nil {
			t.Fatal("Open(nil rt) succeeded")
		}
		if _, err := swiftopaque.Open(rt, nil, symbol, results); err == nil {
			t.Fatal("Open(nil resolver) succeeded")
		}
		if _, err := swiftopaque.Open(rt, stubResolver{addr: 0}, symbol, results); err == nil {
			t.Fatalf("Open(zero-addr resolver, %q, %d) succeeded", symbol, results)
		}
		if _, err := swiftopaque.Open(rt, stubResolver{err: errors.New("boom")}, symbol, results); err == nil {
			t.Fatalf("Open(err resolver, %q, %d) succeeded", symbol, results)
		}
		// Descriptor symbol itself must always be rejected by Open.
		if _, err := swiftopaque.Open(rt, image, desc, 1); err == nil {
			t.Fatalf("Open(%q) accepted a descriptor symbol", desc)
		}
		// Arbitrary symbol against real image.
		fn, err := swiftopaque.Open(rt, image, symbol, results)
		if symbol == "" || strings.IndexByte(symbol, 0) >= 0 || results < 1 || strings.HasSuffix(symbol, "QOMQ") {
			if err == nil {
				t.Fatalf("Open(%q, %d) succeeded, want error", symbol, results)
			}
		} else if err == nil && fn != nil {
			if _, err := fn.Underlying(nil, -1); err == nil {
				t.Fatal("Underlying(-1) succeeded")
			}
			if _, err := fn.Underlying(nil, results); err == nil {
				t.Fatalf("Underlying(%d) succeeded for %d results", results, results)
			}
		}

		// 3. Index bounds checking on real 1-result and 2-result descriptors.
		if index < 0 || index >= 1 {
			if _, err := directFn.Underlying(nil, index); err == nil {
				t.Fatalf("directFn.Underlying(%d) succeeded", index)
			}
		} else {
			if typ, err := directFn.Underlying(nil, index); err != nil || !typ.Valid() {
				t.Fatalf("directFn.Underlying(%d) = (%v, %v)", index, typ, err)
			}
		}
		if index < 0 || index >= 2 {
			if _, err := pairFn.Underlying(nil, index); err == nil {
				t.Fatalf("pairFn.Underlying(%d) succeeded", index)
			}
		}

		// 4. Closed runtime Open + Underlying guard.
		if closedFn, err := swiftopaque.Open(closedRT, image, symOpaqueDirect, 1); err == nil {
			if _, err := closedFn.Underlying(nil, 0); err == nil {
				t.Fatal("Underlying on closed runtime succeeded")
			}
			if _, err := closedFn.New(nil); err == nil {
				t.Fatal("New on closed runtime succeeded")
			}
		}

		// 5. Nil / zero guards on Arguments, Function, Value, Call.
		var nilArgs *swiftopaque.Arguments
		if nilArgs.Words() != nil {
			t.Fatal("nil Arguments.Words() != nil")
		}
		if err := nilArgs.AddType(intType); err == nil {
			t.Fatal("nil Arguments.AddType succeeded")
		}
		if err := nilArgs.AddWitness(0x1000); err == nil {
			t.Fatal("nil Arguments.AddWitness succeeded")
		}
		var args swiftopaque.Arguments
		if err := args.AddType(swiftruntime.Type{}); err == nil {
			t.Fatal("AddType(invalid) succeeded")
		}
		if err := args.AddWitness(0); err == nil {
			t.Fatal("AddWitness(0) succeeded")
		}
		if err := args.AddType(intType); err != nil {
			t.Fatalf("AddType(Int): %v", err)
		}
		if err := args.AddWitness(0x1234); err != nil {
			t.Fatalf("AddWitness: %v", err)
		}
		words := args.Words()
		if len(words) != 2 || words[0] != intType.Pointer() || words[1] != 0x1234 {
			t.Fatalf("Words() = %v, want [%#x 0x1234]", words, intType.Pointer())
		}

		if _, err := swiftopaque.Call(0, &args); err == nil {
			t.Fatal("Call(0) succeeded")
		}

		var nilFn *swiftopaque.Function
		if _, err := nilFn.Underlying(nil, 0); err == nil {
			t.Fatal("nil Function.Underlying succeeded")
		}
		if _, err := nilFn.New(nil); err == nil {
			t.Fatal("nil Function.New succeeded")
		}
		if _, err := nilFn.Call(nil); err == nil {
			t.Fatal("nil Function.Call succeeded")
		}
		var zeroFn swiftopaque.Function
		if _, err := zeroFn.Underlying(nil, 0); err == nil {
			t.Fatal("zero Function.Underlying succeeded")
		}
		if _, err := zeroFn.New(nil); err == nil {
			t.Fatal("zero Function.New succeeded")
		}

		var nilVal *swiftopaque.Value
		if nilVal.Type().Valid() || nilVal.Pointer() != nil {
			t.Fatal("nil Value getters non-zero")
		}
		nilVal.SetInitialized()
		if err := nilVal.Destroy(); err != nil {
			t.Fatalf("nil Value.Destroy: %v", err)
		}
		if _, err := nilVal.Arguments(swiftruntime.Protocol{}); err == nil {
			t.Fatal("nil Value.Arguments succeeded")
		}
	})
}

func TestOpaqueGuardsAndBalance(t *testing.T) {
	r := newRig(t)
	ownedFn := r.open(symOpaqueOwned, 1)

	// Invalid protocol on a live Value fails cleanly.
	v, err := ownedFn.Call(nil, swiftcall.Int(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Arguments(swiftruntime.Protocol{}); err == nil {
		t.Fatal("Value.Arguments(invalid protocol) succeeded")
	}
	if err := v.Destroy(); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Arguments(r.protocol(protoCustomValue)); err == nil {
		t.Fatal("Value.Arguments after Destroy succeeded")
	}

	// Malloc-zone balance for t2bxOpaqueOwned calls.
	r.call0(symResetCount)
	fixturebuild.Balance(t, 400,
		func(n int) {
			before := r.call0(symGoneCount)
			for i := 0; i < n; i++ {
				val, err := ownedFn.Call(nil, swiftcall.Int(uintptr(i)))
				if err != nil {
					t.Fatal(err)
				}
				if err := val.Destroy(); err != nil {
					t.Fatal(err)
				}
				if err := val.Destroy(); err != nil {
					t.Fatal(err)
				}
			}
			if got := r.call0(symGoneCount); got != before+n {
				t.Fatalf("t2axGoneCount = %d, want %d", got, before+n)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				val, err := ownedFn.New(nil)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := swiftcall.Invoke(r.symbol(symOpaqueOwned), 0, uintptr(val.Pointer()),
					[]swiftcall.Arg{swiftcall.Int(uintptr(i))}); err != nil {
					t.Fatal(err)
				}
				// Intentionally do not mark initialized so Destroy unpins Go memory
				// while leaking the Swift Tracker object as the control.
				_ = val.Destroy()
			}
		},
	)
}
