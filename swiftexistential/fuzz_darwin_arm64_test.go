//go:build darwin && arm64

package swiftexistential_test

import (
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftexistential"
	"github.com/tmc/swiftgo/swiftruntime"
)

func FuzzNewBuilderAndContainerLifecycle(f *testing.F) {
	rt, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(libPath); err != nil {
		f.Fatalf("rt.Load: %v", err)
	}

	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open (closed): %v", err)
	}
	closedRT.Close()

	builder, err := swiftexistential.NewBuilder(rt, anyT2axValue)
	if err != nil {
		f.Fatalf("NewBuilder: %v", err)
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
	fnInline := mustSym(symMakeInline)
	fnBoxed := mustSym(symMakeBoxed)
	fnWeak := mustSym(symMakeWeak)
	fnCall := mustSym(symCall)
	fnGone := mustSym(symGoneCount)

	f.Add("", []byte{0, 1, 2, 3, 4, 5, 6, 7})
	f.Add("$", []byte{0})
	f.Add("$1_", []byte{0})
	f.Add("$n1_", []byte{0})
	f.Add("Say$G", []byte{0})
	f.Add("Si", []byte{1, 3, 4, 5, 6, 7})
	f.Add(anyT2axClassOnly, []byte{2, 3, 5, 6, 7})
	f.Add(anyT2axValue, []byte{0, 1, 2, 4, 5, 6, 7})
	f.Add(anyCustomValue, []byte{0, 5, 5, 6, 7, 7})
	f.Add("12swiftfixture9T2axValue_p\x00bad", []byte{3, 4, 5, 6})
	f.Add("So\x01\x00\x00\x00\x00", []byte{0, 7})

	f.Fuzz(func(t *testing.T, mangled string, ops []byte) {
		if len(mangled) > 2048 {
			mangled = mangled[:2048]
		}
		if len(ops) > 48 {
			ops = ops[:48]
		}

		// 1. NewBuilder validation on arbitrary mangled names + nil/closed runtime.
		if _, err := swiftexistential.NewBuilder(nil, mangled); err == nil {
			t.Fatal("NewBuilder(nil, ...) succeeded")
		}
		if _, err := swiftexistential.NewBuilder(closedRT, mangled); err == nil {
			t.Fatal("NewBuilder(closedRT, ...) succeeded")
		}
		if b, err := swiftexistential.NewBuilder(rt, mangled); err == nil {
			if !b.Type().Valid() || b.Type().Kind() != swiftruntime.KindExistential {
				t.Fatalf("NewBuilder(%q) returned invalid existential type %v", mangled, b.Type())
			}
			if b.Type().Layout().Size != swiftexistential.ContainerSize {
				t.Fatalf("NewBuilder(%q) container size = %d, want %d", mangled, b.Type().Layout().Size, swiftexistential.ContainerSize)
			}
		}

		// 2. Stateful container lifecycle with exact deinit balance.
		gone := func() int {
			r, err := readPlan.Execute(fnGone, 0, 0, nil)
			if err != nil {
				t.Fatalf("t2axGoneCount: %v", err)
			}
			return int(r.R1)
		}
		before := gone()
		createdTracked := 0

		const nSlots = 4
		type slot struct {
			v       *swiftexistential.Value
			init    bool
			tracked bool
		}
		var slots [nSlots]slot

		destroySlot := func(i int) {
			if slots[i].v != nil {
				if err := slots[i].v.Destroy(); err != nil {
					t.Fatalf("slot %d Destroy: %v", i, err)
				}
				// Duplicate Destroy must be a no-op.
				if err := slots[i].v.Destroy(); err != nil {
					t.Fatalf("slot %d second Destroy: %v", i, err)
				}
			}
			slots[i] = slot{}
		}
		defer func() {
			for i := range slots {
				destroySlot(i)
			}
		}()

		for step, b := range ops {
			idx := int(b>>4) % nSlots
			dstIdx := (idx + 1) % nSlots
			switch b & 0x0f {
			case 0: // Uninitialized container
				destroySlot(idx)
				v, err := builder.New()
				if err != nil {
					t.Fatalf("builder.New: %v", err)
				}
				slots[idx] = slot{v: v}

			case 1: // Inline tracked container
				destroySlot(idx)
				v, err := builder.New()
				if err != nil {
					t.Fatalf("builder.New: %v", err)
				}
				if _, err := makePlan.Execute(fnInline, 0, uintptr(v.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(step + 1))}); err != nil {
					_ = v.Destroy()
					t.Fatalf("makeInline: %v", err)
				}
				v.SetInitialized()
				createdTracked++
				slots[idx] = slot{v: v, init: true, tracked: true}

			case 2: // Boxed tracked container
				destroySlot(idx)
				v, err := builder.New()
				if err != nil {
					t.Fatalf("builder.New: %v", err)
				}
				if _, err := makePlan.Execute(fnBoxed, 0, uintptr(v.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(step + 1))}); err != nil {
					_ = v.Destroy()
					t.Fatalf("makeBoxed: %v", err)
				}
				v.SetInitialized()
				createdTracked++
				slots[idx] = slot{v: v, init: true, tracked: true}

			case 3: // Weak boxed (untracked) container
				destroySlot(idx)
				v, err := builder.New()
				if err != nil {
					t.Fatalf("builder.New: %v", err)
				}
				if _, err := makePlan.Execute(fnWeak, 0, uintptr(v.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(step + 1))}); err != nil {
					_ = v.Destroy()
					t.Fatalf("makeWeak: %v", err)
				}
				v.SetInitialized()
				slots[idx] = slot{v: v, init: true}

			case 4: // Inspect metadata, witness, boxed, payload, and call Swift
				s := slots[idx]
				if s.v == nil || !s.init {
					if s.v != nil {
						if _, err := s.v.PayloadType(); err == nil {
							t.Fatal("PayloadType succeeded on uninitialized container")
						}
						if _, err := s.v.WitnessTable(); err == nil {
							t.Fatal("WitnessTable succeeded on uninitialized container")
						}
						if _, err := s.v.Boxed(); err == nil {
							t.Fatal("Boxed succeeded on uninitialized container")
						}
						if _, err := s.v.Payload(); err == nil {
							t.Fatal("Payload succeeded on uninitialized container")
						}
					}
					continue
				}
				if _, err := s.v.PayloadType(); err != nil {
					t.Fatalf("PayloadType: %v", err)
				}
				if wt, err := s.v.WitnessTable(); err != nil || wt == 0 {
					t.Fatalf("WitnessTable = (%#x, %v)", wt, err)
				}
				if _, err := s.v.Boxed(); err != nil {
					t.Fatalf("Boxed: %v", err)
				}
				if ptr, err := s.v.Payload(); err != nil || ptr == nil {
					t.Fatalf("Payload = (%v, %v)", ptr, err)
				}
				if _, err := callPlan.Execute(fnCall, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(s.v.Pointer()))}); err != nil {
					t.Fatalf("t2axCall: %v", err)
				}

			case 5: // Copy
				s := slots[idx]
				if s.v == nil || !s.init {
					if s.v != nil {
						if _, err := s.v.Copy(); err == nil {
							t.Fatal("Copy succeeded on uninitialized container")
						}
					}
					continue
				}
				cp, err := s.v.Copy()
				if err != nil {
					t.Fatalf("Copy: %v", err)
				}
				destroySlot(dstIdx)
				slots[dstIdx] = slot{v: cp, init: true, tracked: s.tracked}

			case 6: // Take
				s := slots[idx]
				if s.v == nil || !s.init {
					if s.v != nil {
						if _, err := s.v.Take(); err == nil {
							t.Fatal("Take succeeded on uninitialized container")
						}
					}
					continue
				}
				tk, err := s.v.Take()
				if err != nil {
					t.Fatalf("Take: %v", err)
				}
				// Source must now report destroyed/zero on every query.
				if s.v.Pointer() != nil {
					t.Fatal("Pointer() != nil after Take")
				}
				if _, err := s.v.Payload(); err == nil {
					t.Fatal("Payload succeeded after Take")
				}
				if err := s.v.Destroy(); err != nil {
					t.Fatalf("Destroy after Take: %v", err)
				}
				slots[idx] = slot{}
				destroySlot(dstIdx)
				slots[dstIdx] = slot{v: tk, init: true, tracked: s.tracked}

			case 7: // Destroy
				destroySlot(idx)

			default: // Nil / zero-value guards
				var nilB *swiftexistential.Builder
				if nilB.Type().Valid() {
					t.Fatal("nil Builder.Type() is valid")
				}
				if _, err := nilB.New(); err == nil {
					t.Fatal("nil Builder.New() succeeded")
				}
				var zeroB swiftexistential.Builder
				if _, err := zeroB.New(); err == nil {
					t.Fatal("zero Builder.New() succeeded")
				}
				var nilV *swiftexistential.Value
				if nilV.Pointer() != nil {
					t.Fatal("nil Value.Pointer() != nil")
				}
				nilV.SetInitialized()
				if err := nilV.Destroy(); err != nil {
					t.Fatalf("nil Value.Destroy(): %v", err)
				}
				if _, err := nilV.Copy(); err == nil {
					t.Fatal("nil Value.Copy() succeeded")
				}
				if _, err := nilV.Take(); err == nil {
					t.Fatal("nil Value.Take() succeeded")
				}
				var zeroV swiftexistential.Value
				if _, err := zeroV.Payload(); err == nil {
					t.Fatal("zero Value.Payload() succeeded")
				}
			}
		}

		for i := range slots {
			destroySlot(i)
		}
		if got := gone(); got != before+createdTracked {
			t.Fatalf("t2axGoneCount = %d, want %d (created %d; leak or double-destroy)",
				got, before+createdTracked, createdTracked)
		}
	})
}

func TestExistentialGuardsAndBalance(t *testing.T) {
	h := newHarness(t)

	// Corrupt container: valid boxed metadata word, nil box word at offset 0.
	// Payload must reject nil box pointer instead of passing 0 to swift_projectBox.
	boxedVal := h.make(symMakeBoxed, 7)
	boxedMeta, err := boxedVal.PayloadType()
	if err != nil {
		t.Fatal(err)
	}
	if err := boxedVal.Destroy(); err != nil {
		t.Fatal(err)
	}

	corrupt, err := h.build.New()
	if err != nil {
		t.Fatal(err)
	}
	words := (*[5]uintptr)(corrupt.Pointer())
	words[0] = 0
	words[3] = boxedMeta.Pointer()
	corrupt.SetInitialized()
	if _, err := corrupt.Payload(); err == nil {
		t.Fatal("Payload on corrupt boxed container with nil box pointer succeeded")
	}
	// Do NOT run Destroy witness on the synthetic corrupt words; discard via
	// zeroing metadata/initializing guard isn't exposed, so clear words? Wait:
	// corrupt was marked initialized, so clear its boxed metadata before test ends
	// by writing a valid inline Int metadata? Even better: construct a real
	// container via Take or allocate with valid boxed value, zeroing would still
	// fail Destroy if Destroy calls swift_release(0)! Instead overwrite with a
	// fresh valid value from Swift so Destroy cleans up properly.
	if _, err := makePlan.Execute(fixtureSymbol(t, symMakeInline), 0, uintptr(corrupt.Pointer()),
		[]swiftcall.Arg{swiftcall.Int(1)}); err != nil {
		t.Fatal(err)
	}
	if err := corrupt.Destroy(); err != nil {
		t.Fatalf("Destroy repaired container: %v", err)
	}

	// Malloc-zone balance across inline & boxed Copy/Take/Destroy cycles.
	fnBoxed := fixtureSymbol(t, symMakeBoxed)
	fixturebuild.Balance(t, 400,
		func(n int) {
			for i := 0; i < n; i++ {
				v, err := h.build.New()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := makePlan.Execute(fnBoxed, 0, uintptr(v.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(i))}); err != nil {
					t.Fatal(err)
				}
				v.SetInitialized()
				cp, err := v.Copy()
				if err != nil {
					t.Fatal(err)
				}
				tk, err := cp.Take()
				if err != nil {
					t.Fatal(err)
				}
				_ = v.Destroy()
				_ = tk.Destroy()
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				v, err := h.build.New()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := makePlan.Execute(fnBoxed, 0, uintptr(v.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(i))}); err != nil {
					t.Fatal(err)
				}
				// Leak the Swift box intentionally without marking initialized so
				// Destroy only unpins Go memory and leaves the Swift box leaked.
				_ = v.Destroy()
			}
		},
	)
}
