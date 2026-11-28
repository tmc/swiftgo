//go:build darwin && arm64

package swifthashed_test

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"unicode/utf8"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swifthashed"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

func FuzzNewDictionaryAndSet(f *testing.F) {
	// Encode multiple strings separated by 0x1f so the fuzzer can craft arbitrary
	// key/element sets including duplicates, Unicode canonical equivalents,
	// embedded NULs, 15/16B boundaries, and invalid UTF-8.
	f.Add([]byte{}, uint8(0))
	f.Add([]byte("alpha\x1fbeta\x1fgamma"), uint8(0))
	f.Add([]byte("dup\x1fdup"), uint8(0))
	f.Add([]byte("\u00e9\x1fe\u0301"), uint8(0))           // Unicode NFC vs NFD canonical duplicate
	f.Add([]byte("\u212B\x1f\u00C5"), uint8(0))            // Angstrom vs A-ring canonical duplicate
	f.Add([]byte("a\u0323\u0302\x1fa\u0302\u0323"), uint8(0)) // combining mark reorder
	f.Add([]byte("123456789012345\x1f1234567890123456\x1fa\x00b"), uint8(1))
	f.Add([]byte("long-key-past-fifteen-bytes\x1f\xff\xfe"), uint8(2))
	f.Add([]byte("k1\x1fk2\x1fk3\x1fk4"), uint8(3))

	f.Fuzz(func(t *testing.T, data []byte, mode uint8) {
		var parts [][]byte
		if len(data) > 0 {
			parts = bytes.Split(data, []byte{0x1f})
		}
		if len(parts) > 24 {
			parts = parts[:24]
		}
		for i := range parts {
			if len(parts[i]) > 256 {
				parts[i] = parts[i][:256]
			}
		}

		switch mode % 4 {
		case 0:
			// Dictionary<String, Int>
			keys := make([]any, len(parts))
			vals := make([]any, len(parts))
			allValidUTF8 := true
			seenGo := make(map[string]bool, len(parts))
			hasGoDup := false
			for i, p := range parts {
				s := string(p)
				keys[i] = s
				vals[i] = i*17 - 5
				if !utf8.ValidString(s) {
					allValidUTF8 = false
				}
				if seenGo[s] {
					hasGoDup = true
				}
				seenGo[s] = true
			}
			d, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int, keys, vals)
			if !allValidUTF8 || hasGoDup {
				if err == nil {
					_ = d.Close()
					t.Fatalf("NewDictionary(String,Int) accepted invalid/dup input (validUTF8=%v goDup=%v)", allValidUTF8, hasGoDup)
				}
				return
			}
			if err != nil {
				// Canonical Unicode duplicates are legitimately refused by Swift uniqueness check.
				return
			}
			gotCount, _ := call(t, countPairsSym, d.Word())
			if int(gotCount) != len(parts) {
				_ = d.Close()
				t.Fatalf("Dictionary count = %d, want %d", gotCount, len(parts))
			}
			for i, p := range parts {
				lo, hi, rel := text(t, string(p))
				got, _ := call(t, valueForKeySym, d.Word(), lo, hi)
				rel()
				if int(got) != vals[i].(int) {
					_ = d.Close()
					t.Fatalf("lookup key %d (%q) = %d, want %d", i, p, int(got), vals[i].(int))
				}
			}
			if err := d.Close(); err != nil {
				t.Fatalf("d.Close: %v", err)
			}
			if err := d.Close(); err != nil {
				t.Fatalf("second d.Close returned error: %v", err)
			}

		case 1:
			// Dictionary<String, String>
			keys := make([]any, len(parts))
			vals := make([]any, len(parts))
			allValidUTF8 := true
			seenGo := make(map[string]bool, len(parts))
			hasGoDup := false
			for i, p := range parts {
				s := string(p)
				keys[i] = s
				vals[i] = "val:" + s
				if !utf8.ValidString(s) {
					allValidUTF8 = false
				}
				if seenGo[s] {
					hasGoDup = true
				}
				seenGo[s] = true
			}
			d, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.String, keys, vals)
			if !allValidUTF8 || hasGoDup {
				if err == nil {
					_ = d.Close()
					t.Fatal("NewDictionary(String,String) accepted invalid/dup input")
				}
				return
			}
			if err != nil {
				return
			}
			for i, p := range parts {
				lo, hi, rel := text(t, string(p))
				r1, r2 := call(t, textForKeySym, d.Word(), lo, hi)
				rel()
				out := swiftstring.String{CountAndFlags: uint64(r1), Object: r2}
				got, err := out.UTF8()
				_ = out.Release()
				if err != nil {
					_ = d.Close()
					t.Fatalf("UTF8: %v", err)
				}
				if got != vals[i].(string) {
					_ = d.Close()
					t.Fatalf("textForKey[%d] = %q, want %q", i, got, vals[i].(string))
				}
			}
			if err := d.Close(); err != nil {
				t.Fatalf("d.Close: %v", err)
			}

		case 2:
			// Set<String> (deduplicates under Swift canonical equality)
			elems := make([]any, len(parts))
			allValidUTF8 := true
			for i, p := range parts {
				s := string(p)
				elems[i] = s
				if !utf8.ValidString(s) {
					allValidUTF8 = false
				}
			}
			s, err := swifthashed.NewSet(swifthashed.String, elems)
			if !allValidUTF8 {
				if err == nil {
					_ = s.Close()
					t.Fatal("NewSet(String) accepted invalid UTF-8")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewSet(String): %v", err)
			}
			gotCount, _ := call(t, countTextsSym, s.Word())
			if len(parts) == 0 && gotCount != 0 {
				_ = s.Close()
				t.Fatalf("empty Set count = %d, want 0", gotCount)
			}
			if int(gotCount) > len(parts) || (len(parts) > 0 && gotCount < 1) {
				_ = s.Close()
				t.Fatalf("Set count = %d out of bounds for %d inputs", gotCount, len(parts))
			}
			if err := s.Close(); err != nil {
				t.Fatalf("s.Close: %v", err)
			}

		case 3:
			// Set<Int> + Dictionary<Int, Double>
			intElems := make([]any, len(parts))
			uniq := make(map[int]bool, len(parts))
			wantSum := 0
			for i, p := range parts {
				n := 0
				for _, b := range p {
					n = n*31 + int(b)
				}
				intElems[i] = n
				if !uniq[n] {
					uniq[n] = true
					wantSum += n
				}
			}
			s, err := swifthashed.NewSet(swifthashed.Int, intElems)
			if err != nil {
				t.Fatalf("NewSet(Int): %v", err)
			}
			if got, _ := call(t, countSetSym, s.Word()); int(got) != len(uniq) {
				_ = s.Close()
				t.Fatalf("Set<Int> count = %d, want %d", got, len(uniq))
			}
			if got, _ := call(t, sumSetSym, s.Word()); int(got) != wantSum {
				_ = s.Close()
				t.Fatalf("Set<Int> sum = %d, want %d", int(got), wantSum)
			}
			if err := s.Close(); err != nil {
				t.Fatalf("s.Close: %v", err)
			}

			// Also build Dictionary<Int, Double> with the same keys (may have duplicates).
			dVals := make([]any, len(intElems))
			for i := range intElems {
				dVals[i] = float64(i) + 0.5
			}
			d, err := swifthashed.NewDictionary(swifthashed.Int, swifthashed.Double, intElems, dVals)
			if len(uniq) != len(intElems) {
				if err == nil {
					_ = d.Close()
					t.Fatal("NewDictionary(Int,Double) accepted duplicate Int keys")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewDictionary(Int,Double): %v", err)
			}
			if got, _ := call(t, countIntPairsSym, d.Word()); int(got) != len(intElems) {
				_ = d.Close()
				t.Fatalf("Dictionary<Int,Double> count = %d, want %d", got, len(intElems))
			}
			if err := d.Close(); err != nil {
				t.Fatalf("d.Close: %v", err)
			}
		}
	})
}

func FuzzGenericBuilders(f *testing.F) {
	f.Add([]byte{}, -1, false)
	f.Add([]byte{1, 2, 3}, -1, false)
	f.Add([]byte{1, 1, 2}, -1, false)      // duplicate CustomKey
	f.Add([]byte{1, 2, 3, 4}, 2, false)    // mid-fill error at index 2
	f.Add([]byte{1, 2, 3, 4}, 0, false)    // error at index 0
	f.Add([]byte{1, 2, 3, 4}, 2, true)     // nil pointer in BuildFromPointers
	f.Add([]byte{0, 1, 2, 0, 3}, -1, true) // duplicates + nil pointer

	var (
		initOnce sync.Once
		keyType  swiftruntime.Type
		valType  swiftruntime.Type
		sb       *swifthashed.SetBuilder
		db       *swifthashed.DictionaryBuilder
	)
	sentinel := errors.New("fuzz mid-fill error")

	f.Fuzz(func(t *testing.T, ids []byte, failAt int, injectNil bool) {
		initOnce.Do(func() {
			keyType = customType(t, customKeyMetaSym)
			valType = customType(t, customValMetaSym)
			keyWitness, err := swifthashed.HashableWitness(keyType)
			if err != nil {
				t.Fatalf("HashableWitness: %v", err)
			}
			sb, err = swifthashed.NewSetBuilder(keyType, keyWitness)
			if err != nil {
				t.Fatalf("NewSetBuilder: %v", err)
			}
			db, err = swifthashed.NewDictionaryBuilder(keyType, valType, keyWitness)
			if err != nil {
				t.Fatalf("NewDictionaryBuilder: %v", err)
			}
		})
		if len(ids) > 16 {
			ids = ids[:16]
		}
		liveStart, _ := customCall(t, customReadLiveSym)

		keyMVs := make([]*swiftruntime.ManagedValue, len(ids))
		valMVs := make([]*swiftruntime.ManagedValue, len(ids))
		keyPtrs := make([]unsafe.Pointer, len(ids))
		valPtrs := make([]unsafe.Pointer, len(ids))
		uniq := make(map[byte]bool, len(ids))

		for i, id := range ids {
			// Mix inline and heap labels based on id parity.
			label := "short"
			if id%2 == 1 {
				label = "a custom struct label comfortably past the fifteen-byte inline limit"
			}
			keyMVs[i] = newCustomStruct(t, keyType, makeCustomKeySym, int(id%8), label)
			valMVs[i] = newCustomStruct(t, valType, makeCustomValSym, int(id)*3, label)
			keyPtrs[i] = keyMVs[i].Pointer()
			valPtrs[i] = valMVs[i].Pointer()
			uniq[id%8] = true
		}
		defer func() {
			for i := range ids {
				_ = keyMVs[i].Destroy()
				_ = valMVs[i].Destroy()
			}
			if liveEnd, _ := customCall(t, customReadLiveSym); liveEnd != liveStart {
				t.Errorf("LifetimeToken leak: live=%d, want %d", liveEnd, liveStart)
			}
		}()

		// 1. SetBuilder.Build with optional mid-fill error.
		sv, err := sb.Build(len(ids), func(i int, dst unsafe.Pointer) error {
			if failAt >= 0 && i == failAt {
				return sentinel
			}
			return keyType.Copy(dst, keyPtrs[i])
		})
		if failAt >= 0 && failAt < len(ids) {
			if !errors.Is(err, sentinel) {
				_ = sv.Close()
				t.Fatalf("SetBuilder mid-fill err = %v, want %v", err, sentinel)
			}
		} else {
			if err != nil {
				t.Fatalf("SetBuilder.Build: %v", err)
			}
			if got, _ := customCall(t, countCustomSetSym, sv.Word()); int(got) != len(uniq) {
				_ = sv.Close()
				t.Fatalf("SetBuilder count = %d, want %d", got, len(uniq))
			}
			if err := sv.Close(); err != nil {
				t.Fatalf("sv.Close: %v", err)
			}
		}

		// 2. DictionaryBuilder.Build with optional mid-fill error OR duplicate keys.
		dv, err := db.Build(len(ids), func(i int, kDst, vDst unsafe.Pointer) error {
			if failAt >= 0 && i == failAt {
				return sentinel
			}
			if err := keyType.Copy(kDst, keyPtrs[i]); err != nil {
				return err
			}
			if err := valType.Copy(vDst, valPtrs[i]); err != nil {
				_ = keyType.Destroy(kDst)
				return err
			}
			return nil
		})
		if failAt >= 0 && failAt < len(ids) {
			if !errors.Is(err, sentinel) {
				_ = dv.Close()
				t.Fatalf("DictionaryBuilder mid-fill err = %v, want %v", err, sentinel)
			}
		} else if len(uniq) != len(ids) {
			if err == nil {
				_ = dv.Close()
				t.Fatal("DictionaryBuilder.Build accepted duplicate CustomKeys")
			}
		} else {
			if err != nil {
				t.Fatalf("DictionaryBuilder.Build: %v", err)
			}
			if got, _ := customCall(t, countCustomDictSym, dv.Word()); int(got) != len(ids) {
				_ = dv.Close()
				t.Fatalf("DictionaryBuilder count = %d, want %d", got, len(ids))
			}
			if err := dv.Close(); err != nil {
				t.Fatalf("dv.Close: %v", err)
			}
		}

		// 3. BuildFromPointers with optional nil pointer injection.
		if injectNil && len(ids) > 0 {
			nilIdx := len(ids) / 2
			kCopy := append([]unsafe.Pointer(nil), keyPtrs...)
			vCopy := append([]unsafe.Pointer(nil), valPtrs...)
			if len(ids)%2 == 0 {
				kCopy[nilIdx] = nil
			} else {
				vCopy[nilIdx] = nil
			}
			if bad, err := db.BuildFromPointers(kCopy, vCopy); err == nil {
				_ = bad.Close()
				t.Fatal("DictionaryBuilder.BuildFromPointers accepted nil pointer")
			}
			if len(ids)%2 == 0 {
				if bad, err := sb.BuildFromPointers(kCopy); err == nil {
					_ = bad.Close()
					t.Fatal("SetBuilder.BuildFromPointers accepted nil pointer")
				}
			}
		}
	})
}

func TestNilZeroClosedAndCanonicalDupSafety(t *testing.T) {
	// Nil/zero/closed Value safety.
	var nilVal *swifthashed.Value
	if nilVal.Word() != 0 {
		t.Errorf("nilVal.Word() = %#x, want 0", nilVal.Word())
	}
	if nilVal.String() == "" {
		t.Error("nilVal.String() is empty")
	}
	if err := nilVal.Close(); err != nil {
		t.Errorf("(*Value)(nil).Close() = %v, want nil", err)
	}
	var zeroVal swifthashed.Value
	if zeroVal.Word() != 0 {
		t.Errorf("zeroVal.Word() = %#x, want 0", zeroVal.Word())
	}
	if zeroVal.String() == "" {
		t.Error("zeroVal.String() is empty")
	}
	if err := zeroVal.Close(); err != nil {
		t.Errorf("zeroVal.Close() = %v, want nil", err)
	}

	// Nil and zero DictionaryBuilder / SetBuilder safety.
	var nilDB *swifthashed.DictionaryBuilder
	if nilDB.Type().Valid() || nilDB.KeyType().Valid() || nilDB.ValueType().Valid() {
		t.Error("nilDB returned valid metadata")
	}
	if v := nilDB.Wrap(0x1234); v.Word() != 0 {
		t.Errorf("nilDB.Wrap() = %#x, want 0", v.Word())
	}
	if _, err := nilDB.Build(0, nil); err == nil {
		t.Error("nilDB.Build succeeded")
	}
	if _, err := nilDB.BuildFromPointers(nil, nil); err == nil {
		t.Error("nilDB.BuildFromPointers succeeded")
	}

	var zeroDB swifthashed.DictionaryBuilder
	if v := zeroDB.Wrap(0x1234); v.Word() != 0 {
		t.Errorf("zeroDB.Wrap() = %#x, want 0", v.Word())
	}
	if _, err := zeroDB.Build(0, nil); err == nil {
		t.Error("zeroDB.Build succeeded")
	}

	var nilSB *swifthashed.SetBuilder
	if nilSB.Type().Valid() || nilSB.ElementType().Valid() {
		t.Error("nilSB returned valid metadata")
	}
	if v := nilSB.Wrap(0x1234); v.Word() != 0 {
		t.Errorf("nilSB.Wrap() = %#x, want 0", v.Word())
	}
	if _, err := nilSB.Build(0, nil); err == nil {
		t.Error("nilSB.Build succeeded")
	}
	if _, err := nilSB.BuildFromPointers(nil); err == nil {
		t.Error("nilSB.BuildFromPointers succeeded")
	}

	// Valid builder wrapping word 0 must produce zero Value that rejects Close().
	keyType := customType(t, customKeyMetaSym)
	valType := customType(t, customValMetaSym)
	witness, err := swifthashed.HashableWitness(keyType)
	if err != nil {
		t.Fatalf("HashableWitness: %v", err)
	}
	db, err := swifthashed.NewDictionaryBuilder(keyType, valType, witness)
	if err != nil {
		t.Fatalf("NewDictionaryBuilder: %v", err)
	}
	sb, err := swifthashed.NewSetBuilder(keyType, witness)
	if err != nil {
		t.Fatalf("NewSetBuilder: %v", err)
	}
	w0 := db.Wrap(0)
	if w0 != nil {
		t.Errorf("db.Wrap(0) = %v, want nil", w0)
	}
	if err := w0.Close(); err != nil {
		t.Errorf("db.Wrap(0).Close() = %v, want nil", err)
	}
	s0 := sb.Wrap(0)
	if s0 != nil {
		t.Errorf("sb.Wrap(0) = %v, want nil", s0)
	}
	if err := s0.Close(); err != nil {
		t.Errorf("sb.Wrap(0).Close() = %v, want nil", err)
	}

	// Wrong key types (including int for String key and nil elements) must be refused.
	if _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int, []any{1, 2}, []any{1, 2}); err == nil {
		t.Error("NewDictionary(String,Int) accepted int keys")
	}
	if _, err := swifthashed.NewDictionary(swifthashed.Int, swifthashed.Int, []any{"a", "b"}, []any{1, 2}); err == nil {
		t.Error("NewDictionary(Int,Int) accepted string keys")
	}
	if _, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.Int, []any{nil}, []any{1}); err == nil {
		t.Error("NewDictionary accepted nil key")
	}
	if _, err := swifthashed.NewSet(swifthashed.String, []any{nil}); err == nil {
		t.Error("NewSet accepted nil element")
	}

	// Unicode canonically equivalent keys must be refused cleanly, never trapping the process.
	for _, pair := range [][2]string{
		{"\u00e9", "e\u0301"},
		{"caf\u00e9-past-fifteen-bytes", "cafe\u0301-past-fifteen-bytes"},
		{"\u212B", "\u00C5"},
		{"a\u0323\u0302", "a\u0302\u0323"},
	} {
		if d, err := swifthashed.NewDictionary(
			swifthashed.String, swifthashed.String,
			[]any{pair[0], pair[1]},
			[]any{"heap-value-one-past-fifteen-bytes", "heap-value-two-past-fifteen-bytes"},
		); err == nil {
			_ = d.Close()
			t.Errorf("NewDictionary accepted canonically equivalent keys %q and %q", pair[0], pair[1])
		}
	}
}

// TestPartialFillAndRefusalBalance uses fixture.Balance to verify that mid-fill
// errors and Swift-side duplicate key refusals leak zero malloc blocks or ARC
// references.
func TestPartialFillAndRefusalBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation loop")
	}
	const heap1 = "a heap-allocated string well past fifteen bytes #1"
	const heap2 = "a heap-allocated string well past fifteen bytes #2"
	const badUTF8 = "bad-utf8-\xff\xfe-past-fifteen-bytes"

	dictMidFailKeys := []any{heap1, heap2}
	dictMidFailVals := []any{heap1, badUTF8}
	canonKeys := []any{"caf\u00e9-past-fifteen-bytes", "cafe\u0301-past-fifteen-bytes"}
	canonVals := []any{heap1, heap2}
	setMidFailElems := []any{heap1, heap2, badUTF8}

	fixturebuild.Balance(t, 2000, func(n int) {
		for i := range n {
			switch i % 3 {
			case 0:
				if d, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.String, dictMidFailKeys, dictMidFailVals); err == nil {
					_ = d.Close()
					t.Fatal("expected mid-fill error")
				}
			case 1:
				if d, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.String, canonKeys, canonVals); err == nil {
					_ = d.Close()
					t.Fatal("expected canonical duplicate error")
				}
			case 2:
				if s, err := swifthashed.NewSet(swifthashed.String, setMidFailElems); err == nil {
					_ = s.Close()
					t.Fatal("expected mid-fill Set error")
				}
			}
		}
	}, func(n int) {
		// Control: deliberately leak valid heap-backed Dictionaries of similar size.
		for range n {
			d, err := swifthashed.NewDictionary(swifthashed.String, swifthashed.String, []any{heap1, heap2}, []any{heap1, heap2})
			if err != nil {
				t.Fatalf("control NewDictionary: %v", err)
			}
			_ = d.Word()
		}
	})
}
