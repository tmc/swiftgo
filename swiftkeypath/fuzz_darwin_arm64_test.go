//go:build darwin && arm64

package swiftkeypath_test

import (
	"testing"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftkeypath"
	"github.com/tmc/swiftgo/swiftruntime"
)

func FuzzKeyPathGuardsAndLifecycle(f *testing.F) {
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
	b, err := swiftkeypath.New(rt)
	if err != nil {
		f.Fatalf("swiftkeypath.New: %v", err)
	}

	closedRT, err := swiftruntime.Open()
	if err != nil {
		f.Fatalf("swiftruntime.Open (closed): %v", err)
	}
	closedRT.Close()

	mustType := func(name string) swiftruntime.Type {
		typ, err := rt.TypeByMangledName(name)
		if err != nil {
			f.Fatalf("TypeByMangledName(%s): %v", name, err)
		}
		return typ
	}
	accS1 := mustType(nameAccS1)
	accS5 := mustType(nameAccS5)
	packed := mustType(namePacked)
	boxClass := mustType(nameBox)
	simpleEnum := mustType(nameSimpleEnum)
	intType := mustType(nameInt)
	boolType := mustType(nameBool)

	mustSym := func(name string) uintptr {
		addr, err := image.Symbol(name)
		if err != nil {
			f.Fatalf("Symbol(%s): %v", name, err)
		}
		return addr
	}
	metaS5 := mustSym(symMetadataAccS5)
	initS5 := mustSym(symInitS5)

	f.Add(int(0), int(0), int(5), uint8(0))
	f.Add(int(-1), int(1), int(-1), uint8(1))
	f.Add(int(5), int(2), int(1000), uint8(2))
	f.Add(int(4), int(1), int(0), uint8(3))
	f.Add(int(1), int(-1), int(64), uint8(4))
	f.Add(int(999999), int(99), int(1<<20), uint8(5))

	f.Fuzz(func(t *testing.T, fieldIdx int, accessRaw int, wordCount int, mode uint8) {
		access := swiftkeypath.Access(accessRaw)

		// 1. Nil / zero / closed runtime Builder guards.
		if _, err := swiftkeypath.New(nil); err == nil {
			t.Fatal("New(nil) succeeded")
		}
		if _, err := swiftkeypath.New(closedRT); err == nil {
			t.Fatal("New(closedRT) succeeded")
		}
		var nilB *swiftkeypath.Builder
		if _, err := nilB.Identity(accS1); err == nil {
			t.Fatal("nil Builder.Identity succeeded")
		}
		if _, err := nilB.Field(accS1, 0, intType, swiftkeypath.Writable); err == nil {
			t.Fatal("nil Builder.Field succeeded")
		}
		var zeroB swiftkeypath.Builder
		if _, err := zeroB.Identity(accS1); err == nil {
			t.Fatal("zero Builder.Identity succeeded")
		}
		if _, err := zeroB.Field(accS1, 0, intType, swiftkeypath.Writable); err == nil {
			t.Fatal("zero Builder.Field succeeded")
		}

		// 2. Nil / zero Path guards.
		var nilP *swiftkeypath.Path
		if nilP.Object() != 0 || nilP.Root().Valid() || nilP.Value().Valid() || nilP.Access() != swiftkeypath.ReadOnly {
			t.Fatal("nil Path getters returned unexpected values")
		}
		if err := nilP.Close(); err != nil {
			t.Fatalf("nil Path.Close: %v", err)
		}
		if _, err := nilP.Words(wordCount); err == nil {
			t.Fatal("nil Path.Words succeeded")
		}
		if _, err := nilP.Get(nil); err == nil {
			t.Fatal("nil Path.Get succeeded")
		}
		if err := nilP.Set(nil, nil); err == nil {
			t.Fatal("nil Path.Set succeeded")
		}
		if _, err := nilP.RetainCount(); err == nil {
			t.Fatal("nil Path.RetainCount succeeded")
		}
		if err := nilP.Retain(); err == nil {
			t.Fatal("nil Path.Retain succeeded")
		}

		// 3. Field validation across valid & invalid roots, indices, and Access values.
		roots := []struct {
			typ    swiftruntime.Type
			fields int
			isStr  bool
		}{
			{accS1, 1, true},
			{accS5, 5, true},
			{packed, 3, true},
			{boxClass, 0, false},
			{simpleEnum, 0, false},
			{swiftruntime.Type{}, 0, false},
		}
		rc := roots[int(mode)%len(roots)]
		valType := intType
		if mode&8 != 0 {
			valType = boolType
		}
		if mode&16 != 0 {
			valType = swiftruntime.Type{}
		}

		p, err := b.Field(rc.typ, fieldIdx, valType, access)
		validAccess := access == swiftkeypath.ReadOnly || access == swiftkeypath.Writable
		wantOK := rc.isStr && validAccess && fieldIdx >= 0 && fieldIdx < rc.fields && valType.Valid()
		if !wantOK {
			if err == nil {
				_ = p.Close()
				t.Fatalf("Field(%v, %d, %v, %d) succeeded, want error", rc.typ, fieldIdx, valType, accessRaw)
			}
		} else {
			if err != nil {
				t.Fatalf("Field(%v, %d, %v, %v) failed: %v", rc.typ, fieldIdx, valType, access, err)
			}
			defer func() {
				_ = p.Close()
				_ = p.Close() // duplicate Close is a no-op
			}()

			// Words bounds check (must reject negative and oversized counts without SIGSEGV).
			words, werr := p.Words(wordCount)
			if wordCount < 0 || wordCount > 5 {
				if werr == nil {
					t.Fatalf("Words(%d) succeeded (len=%d), want bounds error", wordCount, len(words))
				}
			} else if werr != nil || len(words) != wordCount {
				t.Fatalf("Words(%d) = (%d words, %v)", wordCount, len(words), werr)
			}

			// RetainCount stays positive and returns to baseline on Close.
			if c, err := p.RetainCount(); err != nil || c < 2 {
				t.Fatalf("RetainCount = (%d, %v), want >= 2", c, err)
			}
			// Guard Get/Set nil/uninitialized inputs.
			if _, err := p.Get(nil); err == nil {
				t.Fatal("Path.Get(nil) succeeded")
			}
			if err := p.Set(nil, nil); err == nil {
				t.Fatal("Path.Set(nil, nil) succeeded")
			}
		}

		// 4. Real Get/Set roundtrip on AccS5 when mode selects it, with full cleanup.
		if mode%3 == 0 {
			idx := fieldIdx
			if idx < 0 {
				idx = -idx
			}
			idx %= 5

			meta, err := swiftcall.Invoke(metaS5, 0, 0, nil)
			if err != nil {
				t.Fatalf("AccS5 metadata: %v", err)
			}
			rootMV, err := swiftruntime.NewManagedValue(accS5)
			if err != nil {
				t.Fatalf("NewManagedValue(AccS5): %v", err)
			}
			defer func() { _ = rootMV.Destroy() }()
			if _, err := swiftcall.Invoke(initS5, meta.R1, uintptr(rootMV.Pointer()), []swiftcall.Arg{
				swiftcall.Int(1), swiftcall.Int(20), swiftcall.Int(300), swiftcall.Int(4000), swiftcall.Int(50000),
			}); err != nil {
				t.Fatalf("AccS5 init: %v", err)
			}
			rootMV.SetInitialized()

			kp, err := b.Field(accS5, idx, intType, swiftkeypath.Writable)
			if err != nil {
				t.Fatalf("Field(AccS5, %d): %v", idx, err)
			}
			defer func() { _ = kp.Close() }()

			got, err := kp.Get(rootMV.Pointer())
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if *(*uintptr)(got.Pointer()) != weightsS5[idx] {
				_ = got.Destroy()
				t.Fatalf("Get(AccS5[%d]) = %d, want %d", idx, *(*uintptr)(got.Pointer()), weightsS5[idx])
			}
			_ = got.Destroy()

			newVal, err := swiftruntime.NewManagedValue(intType)
			if err != nil {
				t.Fatal(err)
			}
			*(*uintptr)(newVal.Pointer()) = 77777
			newVal.SetInitialized()
			if err := kp.Set(rootMV.Pointer(), newVal); err != nil {
				_ = newVal.Destroy()
				t.Fatalf("Set: %v", err)
			}
			// Set consumed newVal; Destroy must be a no-op.
			_ = newVal.Destroy()

			after, err := kp.Get(rootMV.Pointer())
			if err != nil {
				t.Fatalf("Get after Set: %v", err)
			}
			if *(*uintptr)(after.Pointer()) != 77777 {
				_ = after.Destroy()
				t.Fatalf("Get after Set = %d, want 77777", *(*uintptr)(after.Pointer()))
			}
			_ = after.Destroy()
		}
	})
}

func TestKeyPathGuardsAndBalance(t *testing.T) {
	r := newRig(t)
	nonTrivial := r.typeNamed(nameNonTrivialValue)
	tracker := r.typeNamed(nameDestroyTracker)

	kp, err := r.b.Field(nonTrivial, 0, tracker, swiftkeypath.Writable)
	if err != nil {
		t.Fatal(err)
	}
	defer kp.Close()

	// Oversized Words must be rejected cleanly.
	if _, err := kp.Words(1000); err == nil {
		t.Fatal("Words(1000) succeeded, want bounds error")
	}

	makeNonTrivial := r.symbol(symMakeNonTrivial)
	getDestroy := r.symbol(symGetDestroyCount)

	destroyCount := func() int {
		res, err := swiftcall.Invoke(getDestroy, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return int(res.R1)
	}

	fixturebuild.Balance(t, 400,
		func(n int) {
			before := destroyCount()
			for i := 0; i < n; i++ {
				root, err := swiftruntime.NewManagedValue(nonTrivial)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := swiftcall.Invoke(makeNonTrivial, 0, uintptr(root.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(i))}); err != nil {
					root.Discard()
					t.Fatal(err)
				}
				root.SetInitialized()

				got, err := kp.Get(root.Pointer())
				if err != nil {
					_ = root.Destroy()
					t.Fatal(err)
				}
				if err := got.Destroy(); err != nil {
					_ = root.Destroy()
					t.Fatal(err)
				}
				if err := root.Destroy(); err != nil {
					t.Fatal(err)
				}
			}
			if got := destroyCount(); got != before+n {
				t.Fatalf("destroy count = %d, want %d", got, before+n)
			}
		},
		func(n int) {
			for i := 0; i < n; i++ {
				root, err := swiftruntime.NewManagedValue(nonTrivial)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := swiftcall.Invoke(makeNonTrivial, 0, uintptr(root.Pointer()), []swiftcall.Arg{swiftcall.Int(uintptr(i))}); err != nil {
					root.Discard()
					t.Fatal(err)
				}
				root.SetInitialized()
				got, err := kp.Get(root.Pointer())
				if err != nil {
					_ = root.Destroy()
					t.Fatal(err)
				}
				// Leak the +1 Tracker returned by Get while still unpinning Go memory.
				got.Discard()
				_ = root.Destroy()
			}
		},
	)
}
