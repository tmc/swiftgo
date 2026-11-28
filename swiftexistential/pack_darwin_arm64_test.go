//go:build darwin && arm64

package swiftexistential_test

import (
	"errors"
	"runtime"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	protoT2axValue     = "$s12swiftfixture9T2axValueMp"
	protoT2axClassOnly = "$s12swiftfixture13T2axClassOnlyMp"
	protoCustomValue   = "$s12swiftfixture19CustomValueProtocolMp"
)

func TestNewBuilderForProtocol(t *testing.T) {
	rt := open(t)
	if _, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL); err != nil {
		t.Fatalf("Dlopen: %v", err)
	}

	protoAddr := fixtureSymbol(t, protoT2axValue)
	proto := swiftruntime.ProtocolFromPointer(protoAddr)

	byProto, err := swiftexistential.NewBuilderForProtocol(rt, proto)
	if err != nil {
		t.Fatalf("NewBuilderForProtocol(T2axValue): %v", err)
	}
	byMangled, err := swiftexistential.NewBuilder(rt, anyT2axValue)
	if err != nil {
		t.Fatalf("NewBuilder(%s): %v", anyT2axValue, err)
	}
	if byProto.Type().Pointer() != byMangled.Type().Pointer() {
		t.Fatalf("NewBuilderForProtocol metadata = %#x, want canonical %#x",
			byProto.Type().Pointer(), byMangled.Type().Pointer())
	}

	// Class-constrained protocol resolves to 16-byte container and must be refused.
	classOnlyProto := swiftruntime.ProtocolFromPointer(fixtureSymbol(t, protoT2axClassOnly))
	if _, err := swiftexistential.NewBuilderForProtocol(rt, classOnlyProto); err == nil {
		t.Fatal("NewBuilderForProtocol(T2axClassOnly) succeeded, want 16-byte refusal")
	}

	// Nil runtime, closed runtime, invalid protocol must all be refused.
	if _, err := swiftexistential.NewBuilderForProtocol(nil, proto); err == nil {
		t.Fatal("NewBuilderForProtocol(nil, proto) succeeded")
	}
	if _, err := swiftexistential.NewBuilderForProtocol(rt, swiftruntime.Protocol{}); err == nil {
		t.Fatal("NewBuilderForProtocol(rt, zero proto) succeeded")
	}
	closedRT, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	closedRT.Close()
	if _, err := swiftexistential.NewBuilderForProtocol(closedRT, proto); err == nil {
		t.Fatal("NewBuilderForProtocol(closedRT, proto) succeeded")
	}
}

func TestPackUnpackWordsRoundTrip(t *testing.T) {
	h := newHarness(t)
	rt := open(t)
	proto := swiftruntime.ProtocolFromPointer(fixtureSymbol(t, protoT2axValue))
	builder, err := swiftexistential.NewBuilderForProtocol(rt, proto)
	if err != nil {
		t.Fatalf("NewBuilderForProtocol: %v", err)
	}

	// Verify Pack -> Swift call -> Words -> Unpack -> Destroy -> unpacked still alive -> Destroy
	// across all three residencies: inline tracked (16B), boxed tracked (40B), and weak boxed (16B !Inline).
	for i, tc := range residencies {
		t.Run(tc.name, func(t *testing.T) {
			h.resetGone()
			code := 10 + i*7

			// 1. Obtain a real Swift container, Unpack it into an independent ManagedValue,
			//    then destroy the original container and verify unpacked stays alive.
			orig := h.make(tc.symbol, code)
			wantResult := h.swiftCall(orig)

			unpacked, concreteType, err := orig.Unpack()
			if err != nil {
				_ = orig.Destroy()
				t.Fatalf("Unpack: %v", err)
			}
			if concreteType.Name() != tc.payload {
				_ = unpacked.Destroy()
				_ = orig.Destroy()
				t.Fatalf("Unpack type = %q, want %q", concreteType.Name(), tc.payload)
			}
			if unpacked.Type().Pointer() != concreteType.Pointer() {
				_ = unpacked.Destroy()
				_ = orig.Destroy()
				t.Fatal("unpacked ManagedValue type does not match returned Type")
			}

			// Destroy original existential; unpacked still holds a +1 copy of the tracker.
			if err := orig.Destroy(); err != nil {
				_ = unpacked.Destroy()
				t.Fatalf("orig.Destroy: %v", err)
			}
			if tc.tracked && h.goneCount() != 0 {
				_ = unpacked.Destroy()
				t.Fatalf("tracker died when original existential destroyed (gone=%d); unpacked did not hold independent +1", h.goneCount())
			}

			// 2. Go Pack the concrete ManagedValue back into a 5-word existential container.
			packed, err := builder.Pack(unpacked, proto)
			if err != nil {
				_ = unpacked.Destroy()
				t.Fatalf("Pack: %v", err)
			}

			// Destroy unpacked; packed must hold its own +1 copy.
			if err := unpacked.Destroy(); err != nil {
				_ = packed.Destroy()
				t.Fatalf("unpacked.Destroy: %v", err)
			}
			if tc.tracked && h.goneCount() != 0 {
				_ = packed.Destroy()
				t.Fatalf("tracker died when source ManagedValue destroyed (gone=%d); packed did not hold independent +1", h.goneCount())
			}

			// Verify residency, Words(), and dynamic dispatch through Swift's `any T2axValue`.
			gotBoxed, err := packed.Boxed()
			if err != nil || gotBoxed != tc.boxed {
				_ = packed.Destroy()
				t.Fatalf("packed.Boxed() = (%v, %v), want (%v, nil)", gotBoxed, err, tc.boxed)
			}
			words, err := packed.Words()
			if err != nil {
				_ = packed.Destroy()
				t.Fatalf("packed.Words(): %v", err)
			}
			wt, err := packed.WitnessTable()
			if err != nil {
				_ = packed.Destroy()
				t.Fatalf("packed.WitnessTable(): %v", err)
			}
			if words[3] != concreteType.Pointer() || words[4] != wt || wt == 0 {
				_ = packed.Destroy()
				t.Fatalf("Words metadata/witness = (%#x, %#x), want (%#x, %#x)", words[3], words[4], concreteType.Pointer(), wt)
			}
			if tc.boxed && words[0] == 0 {
				_ = packed.Destroy()
				t.Fatal("boxed container word 0 (box pointer) is 0")
			}

			// Pass the Go-packed container to Swift `t2axCall(_ x: any T2axValue) -> Int`.
			if got := h.swiftCall(packed); got != wantResult {
				_ = packed.Destroy()
				t.Fatalf("Swift t2axCall(Go-packed) = %d, want %d", got, wantResult)
			}

			// Round-trip Copy + Unpack on Go-packed container.
			copied, err := packed.Copy()
			if err != nil {
				_ = packed.Destroy()
				t.Fatalf("packed.Copy: %v", err)
			}
			if got := h.swiftCall(copied); got != wantResult {
				_ = copied.Destroy()
				_ = packed.Destroy()
				t.Fatalf("Swift t2axCall(copied Go-packed) = %d, want %d", got, wantResult)
			}
			unpacked2, concreteType2, err := copied.Unpack()
			if err != nil {
				_ = copied.Destroy()
				_ = packed.Destroy()
				t.Fatalf("copied.Unpack: %v", err)
			}
			if concreteType2.Pointer() != concreteType.Pointer() {
				_ = unpacked2.Destroy()
				_ = copied.Destroy()
				_ = packed.Destroy()
				t.Fatal("copied.Unpack type mismatch")
			}

			// Destroy all three handles; tracker must die exactly once on the last destroy.
			if err := packed.Destroy(); err != nil {
				_ = copied.Destroy()
				_ = unpacked2.Destroy()
				t.Fatalf("packed.Destroy: %v", err)
			}
			if err := packed.Destroy(); err != nil {
				_ = copied.Destroy()
				_ = unpacked2.Destroy()
				t.Fatalf("second packed.Destroy: %v", err)
			}
			if err := copied.Destroy(); err != nil {
				_ = unpacked2.Destroy()
				t.Fatalf("copied.Destroy: %v", err)
			}
			if tc.tracked && h.goneCount() != 0 {
				_ = unpacked2.Destroy()
				t.Fatalf("tracker died while unpacked2 still live (gone=%d)", h.goneCount())
			}
			if err := unpacked2.Destroy(); err != nil {
				t.Fatalf("unpacked2.Destroy: %v", err)
			}
			wantGone := 0
			if tc.tracked {
				wantGone = 1
			}
			if got := h.goneCount(); got != wantGone {
				t.Fatalf("final goneCount = %d, want %d", got, wantGone)
			}
		})
	}
}

func TestPackUnpackBalance(t *testing.T) {
	h := newHarness(t)
	rt := open(t)
	proto := swiftruntime.ProtocolFromPointer(fixtureSymbol(t, protoT2axValue))
	builder, err := swiftexistential.NewBuilderForProtocol(rt, proto)
	if err != nil {
		t.Fatal(err)
	}

	fnInline := fixtureSymbol(t, symMakeInline)
	fnBoxed := fixtureSymbol(t, symMakeBoxed)
	fnCall := fixtureSymbol(t, symCall)

	h.resetGone()
	fixturebuild.Balance(t, 400,
		func(n int) {
			before := h.goneCount()
			for i := 0; i < n; i++ {
				fn := fnInline
				if i&1 != 0 {
					fn = fnBoxed
				}
				// Swift -> Unpack -> destroy orig -> Go Pack -> destroy unpacked -> Swift call -> destroy packed.
				orig, err := builder.New()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := makePlan.Execute(fn, 0, uintptr(orig.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(i + 1))}); err != nil {
					_ = orig.Destroy()
					t.Fatal(err)
				}
				orig.SetInitialized()
				mv, _, err := orig.Unpack()
				if err != nil {
					_ = orig.Destroy()
					t.Fatal(err)
				}
				_ = orig.Destroy()

				packed, err := builder.Pack(mv, proto)
				if err != nil {
					_ = mv.Destroy()
					t.Fatal(err)
				}
				_ = mv.Destroy()

				if _, err := callPlan.Execute(fnCall, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(packed.Pointer()))}); err != nil {
					_ = packed.Destroy()
					t.Fatal(err)
				}
				runtime.KeepAlive(packed)
				_ = packed.Destroy()
				_ = packed.Destroy()
			}
			if got := h.goneCount(); got != before+n {
				t.Fatalf("goneCount = %d, want %d (leak or double-destroy)", got, before+n)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				orig, err := builder.New()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := makePlan.Execute(fnBoxed, 0, uintptr(orig.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(i + 1))}); err != nil {
					_ = orig.Destroy()
					t.Fatal(err)
				}
				orig.SetInitialized()
				mv, _, err := orig.Unpack()
				if err != nil {
					_ = orig.Destroy()
					t.Fatal(err)
				}
				_ = orig.Destroy()
				// Intentionally disown without running destroy witness as leaking control.
				mv.Discard()
			}
		},
	)
}

func TestPackUnpackWordsGuards(t *testing.T) {
	h := newHarness(t)
	rt := open(t)
	proto := swiftruntime.ProtocolFromPointer(fixtureSymbol(t, protoT2axValue))
	otherProto := swiftruntime.ProtocolFromPointer(fixtureSymbol(t, protoCustomValue))

	builder, err := swiftexistential.NewBuilderForProtocol(rt, proto)
	if err != nil {
		t.Fatal(err)
	}

	// Nil/zero Builder & Value guards.
	var nilB *swiftexistential.Builder
	if _, err := nilB.Pack(nil, proto); err == nil {
		t.Fatal("nil Builder.Pack succeeded")
	}
	var zeroB swiftexistential.Builder
	if _, err := zeroB.Pack(nil, proto); err == nil {
		t.Fatal("zero Builder.Pack succeeded")
	}
	var nilV *swiftexistential.Value
	if _, err := nilV.Words(); err == nil {
		t.Fatal("nil Value.Words succeeded")
	}
	if _, _, err := nilV.Unpack(); err == nil {
		t.Fatal("nil Value.Unpack succeeded")
	}
	var zeroV swiftexistential.Value
	if _, err := zeroV.Words(); err == nil {
		t.Fatal("zero Value.Words succeeded")
	}
	if _, _, err := zeroV.Unpack(); err == nil {
		t.Fatal("zero Value.Unpack succeeded")
	}

	// Uninitialized Value guards.
	uninitV, err := builder.New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uninitV.Words(); err == nil {
		t.Fatal("uninitialized Value.Words succeeded")
	}
	if _, _, err := uninitV.Unpack(); err == nil {
		t.Fatal("uninitialized Value.Unpack succeeded")
	}
	_ = uninitV.Destroy()
	if _, err := uninitV.Words(); err == nil {
		t.Fatal("destroyed Value.Words succeeded")
	}
	if _, _, err := uninitV.Unpack(); err == nil {
		t.Fatal("destroyed Value.Unpack succeeded")
	}

	// Pack with nil, uninitialized, destroyed, non-conforming, invalid proto, mismatched proto.
	if _, err := builder.Pack(nil, proto); err == nil {
		t.Fatal("Pack(nil val) succeeded")
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	uninitMV, err := swiftruntime.NewManagedValue(intType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Pack(uninitMV, proto); err == nil {
		uninitMV.Discard()
		t.Fatal("Pack(uninitialized val) succeeded")
	}
	*(*int64)(uninitMV.Pointer()) = 7
	uninitMV.SetInitialized()
	if _, err := builder.Pack(uninitMV, swiftruntime.Protocol{}); err == nil {
		_ = uninitMV.Destroy()
		t.Fatal("Pack(invalid proto) succeeded")
	}
	if _, err := builder.Pack(uninitMV, otherProto); err == nil {
		_ = uninitMV.Destroy()
		t.Fatal("Pack(mismatched proto) succeeded")
	}
	if _, err := builder.Pack(uninitMV, proto); !errors.Is(err, swiftruntime.ErrNoConformance) {
		_ = uninitMV.Destroy()
		t.Fatalf("Pack(Int: non-conforming) err = %v, want ErrNoConformance", err)
	}
	_ = uninitMV.Destroy()
	if _, err := builder.Pack(uninitMV, proto); err == nil {
		t.Fatal("Pack(destroyed val) succeeded")
	}

	// Verify Builder created via NewBuilder(rt, mangled) also enforces protocol match on Pack.
	orig := h.make(symMakeInline, 5)
	unpacked, _, err := orig.Unpack()
	if err != nil {
		_ = orig.Destroy()
		t.Fatal(err)
	}
	_ = orig.Destroy()
	defer unpacked.Destroy()

	if _, err := h.build.Pack(unpacked, otherProto); err == nil {
		t.Fatal("NewBuilder.Pack accepted mismatched protocol")
	}
	repacked, err := h.build.Pack(unpacked, proto)
	if err != nil {
		t.Fatalf("NewBuilder.Pack(matching proto): %v", err)
	}
	if err := repacked.Destroy(); err != nil {
		t.Fatal(err)
	}
}

func FuzzPackUnpackAndWords(f *testing.F) {
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(libPath); err != nil {
		f.Fatalf("rt.Load: %v", err)
	}
	handle, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		f.Fatalf("Dlopen: %v", err)
	}
	mustSym := func(name string) uintptr {
		addr, err := dl.Dlsym(handle, name)
		if err != nil {
			f.Fatalf("Dlsym %s: %v", name, err)
		}
		return addr
	}
	proto := swiftruntime.ProtocolFromPointer(mustSym(protoT2axValue))
	otherProto := swiftruntime.ProtocolFromPointer(mustSym(protoCustomValue))
	builder, err := swiftexistential.NewBuilderForProtocol(rt, proto)
	if err != nil {
		f.Fatalf("NewBuilderForProtocol: %v", err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		f.Fatal(err)
	}
	fnInline := mustSym(symMakeInline)
	fnBoxed := mustSym(symMakeBoxed)
	fnWeak := mustSym(symMakeWeak)
	fnCall := mustSym(symCall)
	fnGone := mustSym(symGoneCount)

	f.Add(uint8(0), int64(1), []byte{0, 1, 2, 3, 4, 5})
	f.Add(uint8(1), int64(42), []byte{1, 3, 2, 4, 5, 0})
	f.Add(uint8(2), int64(-7), []byte{2, 0, 4, 3, 5})

	f.Fuzz(func(t *testing.T, which uint8, code int64, ops []byte) {
		if len(ops) > 24 {
			ops = ops[:24]
		}
		gone := func() int {
			r, err := readPlan.Execute(fnGone, 0, 0, nil)
			if err != nil {
				t.Fatalf("t2axGoneCount: %v", err)
			}
			return int(r.R1)
		}
		before := gone()
		createdTracked := 0

		var fn uintptr
		var tracked bool
		var wantBoxed bool
		switch which % 3 {
		case 0:
			fn, tracked, wantBoxed = fnInline, true, false
		case 1:
			fn, tracked, wantBoxed = fnBoxed, true, true
		default:
			fn, tracked, wantBoxed = fnWeak, false, true
		}

		orig, err := builder.New()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := makePlan.Execute(fn, 0, uintptr(orig.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(code))}); err != nil {
			_ = orig.Destroy()
			t.Fatal(err)
		}
		orig.SetInitialized()
		if tracked {
			createdTracked++
		}
		wantRes, err := callPlan.Execute(fnCall, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(orig.Pointer()))})
		if err != nil {
			_ = orig.Destroy()
			t.Fatal(err)
		}

		cur := orig
		var unpacked *swiftruntime.ManagedValue
		defer func() {
			if cur != nil {
				_ = cur.Destroy()
			}
			if unpacked != nil {
				_ = unpacked.Destroy()
			}
		}()

		for _, b := range ops {
			switch b % 6 {
			case 0: // Unpack from cur
				if cur == nil {
					continue
				}
				mv, typ, err := cur.Unpack()
				if err != nil || !typ.Valid() {
					t.Fatalf("Unpack = (%v, %v, %v)", mv, typ, err)
				}
				if unpacked != nil {
					_ = unpacked.Destroy()
				}
				unpacked = mv
			case 1: // Pack from unpacked
				if unpacked == nil {
					continue
				}
				p, err := builder.Pack(unpacked, proto)
				if err != nil {
					t.Fatalf("Pack: %v", err)
				}
				if boxed, err := p.Boxed(); err != nil || boxed != wantBoxed {
					_ = p.Destroy()
					t.Fatalf("Boxed = (%v, %v), want %v", boxed, err, wantBoxed)
				}
				if cur != nil {
					_ = cur.Destroy()
				}
				cur = p
			case 2: // Inspect Words & dispatch in Swift
				if cur == nil {
					continue
				}
				w, err := cur.Words()
				if err != nil || w[3] == 0 || w[4] == 0 {
					t.Fatalf("Words = (%v, %v)", w, err)
				}
				res, err := callPlan.Execute(fnCall, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(cur.Pointer()))})
				if err != nil || res.R1 != wantRes.R1 {
					t.Fatalf("t2axCall = (%d, %v), want %d", res.R1, err, wantRes.R1)
				}
			case 3: // Destroy cur + double Destroy + guard checks
				if cur != nil {
					_ = cur.Destroy()
					_ = cur.Destroy()
					if _, err := cur.Words(); err == nil {
						t.Fatal("Words succeeded after Destroy")
					}
					if _, _, err := cur.Unpack(); err == nil {
						t.Fatal("Unpack succeeded after Destroy")
					}
					cur = nil
				}
			case 4: // Negative guards: wrong protocol & non-conforming Int
				if unpacked != nil {
					if _, err := builder.Pack(unpacked, otherProto); err == nil {
						t.Fatal("Pack accepted mismatched protocol")
					}
				}
				mvInt, err := swiftruntime.NewManagedValue(intType)
				if err != nil {
					t.Fatal(err)
				}
				*(*int64)(mvInt.Pointer()) = code
				mvInt.SetInitialized()
				if _, err := builder.Pack(mvInt, proto); !errors.Is(err, swiftruntime.ErrNoConformance) {
					_ = mvInt.Destroy()
					t.Fatalf("Pack(Int) err = %v, want ErrNoConformance", err)
				}
				_ = mvInt.Destroy()
			case 5: // Copy cur
				if cur == nil {
					continue
				}
				cp, err := cur.Copy()
				if err != nil {
					t.Fatalf("Copy: %v", err)
				}
				_ = cur.Destroy()
				cur = cp
			}
		}

		if cur != nil {
			_ = cur.Destroy()
			cur = nil
		}
		if unpacked != nil {
			_ = unpacked.Destroy()
			unpacked = nil
		}
		if got := gone(); got != before+createdTracked {
			t.Fatalf("t2axGoneCount = %d, want %d (created %d)", got, before+createdTracked, createdTracked)
		}
	})
}
