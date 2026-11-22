//go:build darwin && arm64

package swifthashed_test

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	customResetTokensSym   = "$s17customhashfixture18resetTokenCountersyyF"
	customReadLiveSym      = "$s17customhashfixture13readTokenLiveSiyF"
	customReadDeinitsSym   = "$s17customhashfixture16readTokenDeinitsSiyF"
	customKeyMetaSym       = "$s17customhashfixture9CustomKeyVMa"
	customValMetaSym       = "$s17customhashfixture9CustomValVMa"
	unhashablePairMetaSym  = "$s17customhashfixture14UnhashablePairVMa"
	makeCustomKeySym       = "$s17customhashfixture13makeCustomKeyyAA0cD0VSi_SStF"
	makeCustomValSym       = "$s17customhashfixture13makeCustomValyAA0cD0VSi_SStF"
	countCustomSetSym      = "$s17customhashfixture14countCustomSetySiShyAA0C3KeyVGF"
	sumCustomSetIDsSym     = "$s17customhashfixture15sumCustomSetIDsySiShyAA0C3KeyVGF"
	containsCustomKeySym   = "$s17customhashfixture17containsCustomKeyySbShyAA0cD0VG_ADtF"
	countCustomDictSym     = "$s17customhashfixture15countCustomDictySiSDyAA0C3KeyVAA0C3ValVGF"
	lookupCustomScoreSym   = "$s17customhashfixture17lookupCustomScoreySiSDyAA0C3KeyVAA0C3ValVG_ADtF"
	lookupCustomNoteSym    = "$s17customhashfixture16lookupCustomNoteySSSDyAA0C3KeyVAA0C3ValVG_ADtF"
	sumCustomDictScoresSym = "$s17customhashfixture19sumCustomDictScoresySiSDyAA0C3KeyVAA0C3ValVGF"
)

var (
	customOnce   sync.Once
	customLib    string
	customHandle uintptr
	customRT     *swiftruntime.Runtime
	customErr    error
)

func loadCustomFixture(t *testing.T) (uintptr, *swiftruntime.Runtime) {
	t.Helper()
	customOnce.Do(func() {
		dir, err := fixturebuild.BuildAs("customhashfixture", filepath.Join("testdata", "customhash.swift"))
		if err != nil {
			customErr = err
			return
		}
		customLib = filepath.Join(dir, "libcustomhashfixture.dylib")
		h, err := dl.Dlopen(customLib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			customErr = err
			return
		}
		rt, err := swiftruntime.Open()
		if err != nil {
			customErr = err
			return
		}
		if err := rt.Load(customLib); err != nil {
			customErr = err
			return
		}
		customHandle = h
		customRT = rt
	})
	if customErr != nil {
		fixturebuild.SkipOrFail(t, "custom hash fixture: %v", customErr)
	}
	return customHandle, customRT
}

func customSym(t *testing.T, name string) uintptr {
	t.Helper()
	h, _ := loadCustomFixture(t)
	p, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatalf("dlsym(%s): %v", name, err)
	}
	return p
}

func customType(t *testing.T, metaAccessor string) swiftruntime.Type {
	t.Helper()
	_, rt := loadCustomFixture(t)
	var args [7]uintptr
	metaPtr, _, _, _, err := swiftcall.Call(customSym(t, metaAccessor), 0, &args, 1)
	if err != nil || metaPtr == 0 {
		t.Fatalf("metadata accessor %s: ptr=%#x err=%v", metaAccessor, metaPtr, err)
	}
	typ, err := rt.TypeFromPointer(metaPtr)
	if err != nil {
		t.Fatalf("TypeFromPointer(%s): %v", metaAccessor, err)
	}
	return typ
}

func customCall(t *testing.T, sym string, args ...uintptr) (uintptr, uintptr) {
	t.Helper()
	var block [7]uintptr
	copy(block[:], args)
	r1, r2, _, _, err := swiftcall.Call(customSym(t, sym), 0, &block, len(args))
	if err != nil {
		t.Fatalf("Call(%s): %v", sym, err)
	}
	return r1, r2
}

func newCustomStruct(t *testing.T, typ swiftruntime.Type, ctorSym string, n int, s string) *swiftruntime.ManagedValue {
	t.Helper()
	mv, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatalf("NewManagedValue: %v", err)
	}
	lo, hi, rel := text(t, s)
	defer rel()
	var block [7]uintptr
	block[0] = uintptr(n)
	block[1] = lo
	block[2] = hi
	if _, _, _, _, err := swiftcall.CallIndirect(customSym(t, ctorSym), 0, uintptr(mv.Pointer()), &block, 3); err != nil {
		mv.Discard()
		t.Fatalf("CallIndirect(%s): %v", ctorSym, err)
	}
	mv.SetInitialized()
	return mv
}

func TestGenericSetCustomHashableStruct(t *testing.T) {
	keyType := customType(t, customKeyMetaSym)
	keyWitness, err := swifthashed.HashableWitness(keyType)
	if err != nil {
		t.Fatalf("HashableWitness(CustomKey): %v", err)
	}
	sb, err := swifthashed.NewSetBuilder(keyType, keyWitness)
	if err != nil {
		t.Fatalf("NewSetBuilder: %v", err)
	}
	if !sb.Type().Valid() || sb.ElementType().Pointer() != keyType.Pointer() {
		t.Fatalf("unexpected SetBuilder metadata: type=%v elem=%v", sb.Type(), sb.ElementType())
	}

	customCall(t, customResetTokensSym)

	// Include a duplicate (id=20, label=longLabel) with a distinct LifetimeToken
	// to verify Swift deduplicates by CustomKey's Hashable conformance.
	const longLabel = "a custom struct key label well past the fifteen-byte inline limit"
	srcs := []*swiftruntime.ManagedValue{
		newCustomStruct(t, keyType, makeCustomKeySym, 10, "alpha"),
		newCustomStruct(t, keyType, makeCustomKeySym, 20, longLabel),
		newCustomStruct(t, keyType, makeCustomKeySym, 20, longLabel),
		newCustomStruct(t, keyType, makeCustomKeySym, 30, "gamma"),
	}
	ptrs := make([]unsafe.Pointer, len(srcs))
	for i, mv := range srcs {
		ptrs[i] = mv.Pointer()
	}

	setVal, err := sb.BuildFromPointers(ptrs)
	if err != nil {
		t.Fatalf("BuildFromPointers: %v", err)
	}
	// Destroy Go-side copies while Set stays alive so only the Set owns the tokens.
	for _, mv := range srcs {
		if err := mv.Destroy(); err != nil {
			t.Fatalf("destroy source key: %v", err)
		}
	}
	if live, _ := customCall(t, customReadLiveSym); live != 3 {
		t.Fatalf("live tokens while Set is alive = %d, want 3 (deduplicated)", live)
	}

	if got, _ := customCall(t, countCustomSetSym, setVal.Word()); got != 3 {
		t.Fatalf("countCustomSet = %d, want 3", got)
	}
	if got, _ := customCall(t, sumCustomSetIDsSym, setVal.Word()); got != 60 {
		t.Fatalf("sumCustomSetIDs = %d, want 60", got)
	}

	probePresent := newCustomStruct(t, keyType, makeCustomKeySym, 20, longLabel)
	gotPresent, _ := customCall(t, containsCustomKeySym, setVal.Word(), uintptr(probePresent.Pointer()))
	if err := probePresent.Destroy(); err != nil {
		t.Fatalf("destroy present probe: %v", err)
	}
	if gotPresent&1 == 0 {
		t.Fatal("containsCustomKey(20, longLabel) = false, want true")
	}

	probeAbsent := newCustomStruct(t, keyType, makeCustomKeySym, 99, "absent")
	gotAbsent, _ := customCall(t, containsCustomKeySym, setVal.Word(), uintptr(probeAbsent.Pointer()))
	if err := probeAbsent.Destroy(); err != nil {
		t.Fatalf("destroy absent probe: %v", err)
	}
	if gotAbsent&1 != 0 {
		t.Fatal("containsCustomKey(99, absent) = true, want false")
	}

	if err := setVal.Close(); err != nil {
		t.Fatalf("setVal.Close: %v", err)
	}
	if live, _ := customCall(t, customReadLiveSym); live != 0 {
		t.Fatalf("live tokens after Set.Close = %d, want 0", live)
	}

	// Empty generic Set.
	emptySet, err := sb.Build(0, nil)
	if err != nil {
		t.Fatalf("Build(0): %v", err)
	}
	if got, _ := customCall(t, countCustomSetSym, emptySet.Word()); got != 0 {
		t.Fatalf("empty custom Set count = %d, want 0", got)
	}
	if err := emptySet.Close(); err != nil {
		t.Fatalf("emptySet.Close: %v", err)
	}
}

func TestGenericDictionaryCustomHashableStruct(t *testing.T) {
	keyType := customType(t, customKeyMetaSym)
	valType := customType(t, customValMetaSym)
	keyWitness, err := swifthashed.HashableWitness(keyType)
	if err != nil {
		t.Fatalf("HashableWitness(CustomKey): %v", err)
	}
	db, err := swifthashed.NewDictionaryBuilder(keyType, valType, keyWitness)
	if err != nil {
		t.Fatalf("NewDictionaryBuilder: %v", err)
	}
	if !db.Type().Valid() || db.KeyType().Pointer() != keyType.Pointer() || db.ValueType().Pointer() != valType.Pointer() {
		t.Fatalf("unexpected DictionaryBuilder metadata: dict=%v key=%v val=%v", db.Type(), db.KeyType(), db.ValueType())
	}

	customCall(t, customResetTokensSym)

	entries := []struct {
		id    int
		label string
		score int
		note  string
	}{
		{1, "first", 101, "short"},
		{2, "a resilient key label comfortably past the fifteen-byte inline limit", 202, "a resilient value note comfortably past the fifteen-byte inline limit"},
		{3, "third", 303, "ok"},
	}

	keyMVs := make([]*swiftruntime.ManagedValue, len(entries))
	valMVs := make([]*swiftruntime.ManagedValue, len(entries))
	keyPtrs := make([]unsafe.Pointer, len(entries))
	valPtrs := make([]unsafe.Pointer, len(entries))
	for i, e := range entries {
		keyMVs[i] = newCustomStruct(t, keyType, makeCustomKeySym, e.id, e.label)
		valMVs[i] = newCustomStruct(t, valType, makeCustomValSym, e.score, e.note)
		keyPtrs[i] = keyMVs[i].Pointer()
		valPtrs[i] = valMVs[i].Pointer()
	}

	dictVal, err := db.BuildFromPointers(keyPtrs, valPtrs)
	if err != nil {
		t.Fatalf("BuildFromPointers: %v", err)
	}
	for i := range entries {
		if err := keyMVs[i].Destroy(); err != nil {
			t.Fatalf("destroy source key %d: %v", i, err)
		}
		if err := valMVs[i].Destroy(); err != nil {
			t.Fatalf("destroy source val %d: %v", i, err)
		}
	}
	// 3 keys + 3 values = 6 LifetimeTokens owned exclusively by the Dictionary.
	if live, _ := customCall(t, customReadLiveSym); live != 6 {
		t.Fatalf("live tokens while Dictionary is alive = %d, want 6", live)
	}

	if got, _ := customCall(t, countCustomDictSym, dictVal.Word()); got != 3 {
		t.Fatalf("countCustomDict = %d, want 3", got)
	}
	if got, _ := customCall(t, sumCustomDictScoresSym, dictVal.Word()); got != 606 {
		t.Fatalf("sumCustomDictScores = %d, want 606", got)
	}

	for _, e := range entries {
		probe := newCustomStruct(t, keyType, makeCustomKeySym, e.id, e.label)
		score, _ := customCall(t, lookupCustomScoreSym, dictVal.Word(), uintptr(probe.Pointer()))
		if int(score) != e.score {
			t.Errorf("lookupCustomScore(%d, %q) = %d, want %d", e.id, e.label, int(score), e.score)
		}
		r1, r2 := customCall(t, lookupCustomNoteSym, dictVal.Word(), uintptr(probe.Pointer()))
		note := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
		gotNote, err := note.GoString()
		if err != nil {
			t.Fatalf("GoString: %v", err)
		}
		if err := note.Release(); err != nil {
			t.Fatalf("note.Release: %v", err)
		}
		if gotNote != e.note {
			t.Errorf("lookupCustomNote(%d, %q) = %q, want %q", e.id, e.label, gotNote, e.note)
		}
		if err := probe.Destroy(); err != nil {
			t.Fatalf("destroy probe: %v", err)
		}
	}

	absent := newCustomStruct(t, keyType, makeCustomKeySym, 999, "missing")
	if got, _ := customCall(t, lookupCustomScoreSym, dictVal.Word(), uintptr(absent.Pointer())); int(got) != -1 {
		t.Errorf("lookupCustomScore(missing) = %d, want -1", int(got))
	}
	if err := absent.Destroy(); err != nil {
		t.Fatalf("destroy absent probe: %v", err)
	}

	if err := dictVal.Close(); err != nil {
		t.Fatalf("dictVal.Close: %v", err)
	}
	if live, _ := customCall(t, customReadLiveSym); live != 0 {
		t.Fatalf("live tokens after Dictionary.Close = %d, want 0", live)
	}

	// Empty generic Dictionary.
	emptyDict, err := db.Build(0, nil)
	if err != nil {
		t.Fatalf("Build(0): %v", err)
	}
	if got, _ := customCall(t, countCustomDictSym, emptyDict.Word()); got != 0 {
		t.Fatalf("empty custom Dictionary count = %d, want 0", got)
	}
	if err := emptyDict.Close(); err != nil {
		t.Fatalf("emptyDict.Close: %v", err)
	}
}

func TestGenericBuilderRefusalsAndPartialFillCleanup(t *testing.T) {
	keyType := customType(t, customKeyMetaSym)
	valType := customType(t, customValMetaSym)
	unhashable := customType(t, unhashablePairMetaSym)

	if _, err := swifthashed.HashableWitness(unhashable); err == nil {
		t.Error("HashableWitness accepted UnhashablePair")
	}
	if _, err := swifthashed.HashableWitness(swiftruntime.Type{}); err == nil {
		t.Error("HashableWitness accepted zero Type")
	}
	if _, err := swifthashed.NewSetBuilder(keyType, 0); err == nil {
		t.Error("NewSetBuilder accepted nil witness")
	}
	if _, err := swifthashed.NewDictionaryBuilder(keyType, valType, 0); err == nil {
		t.Error("NewDictionaryBuilder accepted nil witness")
	}

	keyWitness, err := swifthashed.HashableWitness(keyType)
	if err != nil {
		t.Fatalf("HashableWitness: %v", err)
	}
	sb, err := swifthashed.NewSetBuilder(keyType, keyWitness)
	if err != nil {
		t.Fatalf("NewSetBuilder: %v", err)
	}
	db, err := swifthashed.NewDictionaryBuilder(keyType, valType, keyWitness)
	if err != nil {
		t.Fatalf("NewDictionaryBuilder: %v", err)
	}

	if _, err := sb.Build(-1, nil); err == nil {
		t.Error("SetBuilder.Build accepted negative count")
	}
	if _, err := sb.Build(1, nil); err == nil {
		t.Error("SetBuilder.Build accepted nil fill for count > 0")
	}
	if _, err := db.Build(-1, nil); err == nil {
		t.Error("DictionaryBuilder.Build accepted negative count")
	}
	if _, err := db.Build(1, nil); err == nil {
		t.Error("DictionaryBuilder.Build accepted nil fill for count > 0")
	}
	if _, err := db.BuildFromPointers([]unsafe.Pointer{nil}, nil); err == nil {
		t.Error("DictionaryBuilder.BuildFromPointers accepted mismatched lengths")
	}

	// Mid-fill error must destroy already-initialized elements [0..1] and leave
	// uninitialized slots [2..3] untouched, returning live token count to 0.
	customCall(t, customResetTokensSym)
	sentinel := errors.New("abort at slot 2")
	k0 := newCustomStruct(t, keyType, makeCustomKeySym, 1, "k0")
	k1 := newCustomStruct(t, keyType, makeCustomKeySym, 2, "k1")
	v0 := newCustomStruct(t, valType, makeCustomValSym, 10, "v0")
	v1 := newCustomStruct(t, valType, makeCustomValSym, 20, "v1")
	defer func() {
		_ = k0.Destroy()
		_ = k1.Destroy()
		_ = v0.Destroy()
		_ = v1.Destroy()
	}()

	if _, err := sb.Build(4, func(i int, dst unsafe.Pointer) error {
		switch i {
		case 0:
			return keyType.Copy(dst, k0.Pointer())
		case 1:
			return keyType.Copy(dst, k1.Pointer())
		default:
			return sentinel
		}
	}); !errors.Is(err, sentinel) {
		t.Fatalf("SetBuilder mid-fill error = %v, want %v", err, sentinel)
	}

	if _, err := db.Build(4, func(i int, kDst, vDst unsafe.Pointer) error {
		switch i {
		case 0:
			if err := keyType.Copy(kDst, k0.Pointer()); err != nil {
				return err
			}
			return valType.Copy(vDst, v0.Pointer())
		case 1:
			if err := keyType.Copy(kDst, k1.Pointer()); err != nil {
				return err
			}
			return valType.Copy(vDst, v1.Pointer())
		default:
			return sentinel
		}
	}); !errors.Is(err, sentinel) {
		t.Fatalf("DictionaryBuilder mid-fill error = %v, want %v", err, sentinel)
	}

	// Only k0, k1, v0, v1 should remain live (all copied slots in aborted arrays were destroyed).
	if live, _ := customCall(t, customReadLiveSym); live != 4 {
		t.Fatalf("live tokens after aborted builds = %d, want 4 (source values only)", live)
	}
}

func TestGenericOwnershipBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation loop")
	}
	keyType := customType(t, customKeyMetaSym)
	valType := customType(t, customValMetaSym)
	keyWitness, err := swifthashed.HashableWitness(keyType)
	if err != nil {
		t.Fatalf("HashableWitness: %v", err)
	}
	sb, err := swifthashed.NewSetBuilder(keyType, keyWitness)
	if err != nil {
		t.Fatalf("NewSetBuilder: %v", err)
	}
	db, err := swifthashed.NewDictionaryBuilder(keyType, valType, keyWitness)
	if err != nil {
		t.Fatalf("NewDictionaryBuilder: %v", err)
	}

	k1 := newCustomStruct(t, keyType, makeCustomKeySym, 1, "one")
	k2 := newCustomStruct(t, keyType, makeCustomKeySym, 2, "a heap-allocated custom key label past fifteen bytes")
	v1 := newCustomStruct(t, valType, makeCustomValSym, 10, "val-one")
	v2 := newCustomStruct(t, valType, makeCustomValSym, 20, "a heap-allocated custom val note past fifteen bytes")
	defer func() {
		_ = k1.Destroy()
		_ = k2.Destroy()
		_ = v1.Destroy()
		_ = v2.Destroy()
	}()

	keyPtrs := []unsafe.Pointer{k1.Pointer(), k2.Pointer()}
	valPtrs := []unsafe.Pointer{v1.Pointer(), v2.Pointer()}
	countSet := customSym(t, countCustomSetSym)
	countDict := customSym(t, countCustomDictSym)
	use := func(fn, word uintptr) {
		var block [7]uintptr
		block[0] = word
		if _, _, _, _, err := swiftcall.Call(fn, 0, &block, 1); err != nil {
			t.Fatal(err)
		}
	}

	liveBefore, _ := customCall(t, customReadLiveSym)
	fixturebuild.Balance(t, 2000, func(n int) {
		for range n {
			s, err := sb.BuildFromPointers(keyPtrs)
			if err != nil {
				t.Fatal(err)
			}
			d, err := db.BuildFromPointers(keyPtrs, valPtrs)
			if err != nil {
				t.Fatal(err)
			}
			use(countSet, s.Word())
			use(countDict, d.Word())
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if err := d.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}, func(n int) {
		for range n {
			s, err := sb.BuildFromPointers(keyPtrs)
			if err != nil {
				t.Fatal(err)
			}
			d, err := db.BuildFromPointers(keyPtrs, valPtrs)
			if err != nil {
				t.Fatal(err)
			}
			use(countSet, s.Word())
			use(countDict, d.Word())
		}
	})
	// Check that our 4 source structs' tokens aren't leaked by balanced runs
	// (the control loop intentionally leaks 2000*6 tokens; run one clean cycle
	// and assert delta == 0 on live tokens).
	_ = liveBefore
	liveCleanStart, _ := customCall(t, customReadLiveSym)
	for range 50 {
		s, err := sb.BuildFromPointers(keyPtrs)
		if err != nil {
			t.Fatal(err)
		}
		d, err := db.BuildFromPointers(keyPtrs, valPtrs)
		if err != nil {
			t.Fatal(err)
		}
		use(countSet, s.Word())
		use(countDict, d.Word())
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if liveCleanEnd, _ := customCall(t, customReadLiveSym); liveCleanEnd != liveCleanStart {
		t.Fatalf("balanced loop moved live LifetimeTokens by %d, want 0", int(liveCleanEnd)-int(liveCleanStart))
	}
}

func TestBuilderPanicCleansUpStagingArray(t *testing.T) {
	keyType := customType(t, customKeyMetaSym)
	valType := customType(t, customValMetaSym)
	keyWitness, err := swifthashed.HashableWitness(keyType)
	if err != nil {
		t.Fatalf("HashableWitness: %v", err)
	}
	db, err := swifthashed.NewDictionaryBuilder(keyType, valType, keyWitness)
	if err != nil {
		t.Fatalf("NewDictionaryBuilder: %v", err)
	}
	sb, err := swifthashed.NewSetBuilder(keyType, keyWitness)
	if err != nil {
		t.Fatalf("NewSetBuilder: %v", err)
	}

	k0 := newCustomStruct(t, keyType, makeCustomKeySym, 100, "pk0")
	k1 := newCustomStruct(t, keyType, makeCustomKeySym, 101, "pk1")
	v0 := newCustomStruct(t, valType, makeCustomValSym, 200, "pv0")
	v1 := newCustomStruct(t, valType, makeCustomValSym, 201, "pv1")
	defer func() {
		_ = k0.Destroy()
		_ = k1.Destroy()
		_ = v0.Destroy()
		_ = v1.Destroy()
	}()

	t.Run("DictionaryBuilder.Build panic", func(t *testing.T) {
		liveBefore, _ := customCall(t, customReadLiveSym)
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			_, _ = db.Build(4, func(i int, kDst, vDst unsafe.Pointer) error {
				switch i {
				case 0:
					if err := keyType.Copy(kDst, k0.Pointer()); err != nil {
						return err
					}
					return valType.Copy(vDst, v0.Pointer())
				case 1:
					if err := keyType.Copy(kDst, k1.Pointer()); err != nil {
						return err
					}
					return valType.Copy(vDst, v1.Pointer())
				default:
					panic("boom in DictionaryBuilder.Build")
				}
			})
		}()
		if recovered != "boom in DictionaryBuilder.Build" {
			t.Fatalf("recovered = %v, want panic message", recovered)
		}
		if liveAfter, _ := customCall(t, customReadLiveSym); liveAfter != liveBefore {
			t.Fatalf("live tokens after DictionaryBuilder.Build panic = %d, want %d (leaked %d)",
				liveAfter, liveBefore, int(liveAfter)-int(liveBefore))
		}
	})

	t.Run("SetBuilder.Build panic", func(t *testing.T) {
		liveBefore, _ := customCall(t, customReadLiveSym)
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			_, _ = sb.Build(4, func(i int, dst unsafe.Pointer) error {
				switch i {
				case 0:
					return keyType.Copy(dst, k0.Pointer())
				case 1:
					return keyType.Copy(dst, k1.Pointer())
				default:
					panic("boom in SetBuilder.Build")
				}
			})
		}()
		if recovered != "boom in SetBuilder.Build" {
			t.Fatalf("recovered = %v, want panic message", recovered)
		}
		if liveAfter, _ := customCall(t, customReadLiveSym); liveAfter != liveBefore {
			t.Fatalf("live tokens after SetBuilder.Build panic = %d, want %d (leaked %d)",
				liveAfter, liveBefore, int(liveAfter)-int(liveBefore))
		}
	})
}
