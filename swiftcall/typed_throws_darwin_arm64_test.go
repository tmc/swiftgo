//go:build darwin && arm64

package swiftcall

import (
	"math"
	"runtime"
	"testing"
	"unsafe"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall/capturestub"
)

// TestTypedThrowsDirect exercises Swift 6 direct typed throws (error returned
// in x0..x3 with x21 == 1) across small enums, Void return, Double return,
// multi-word payload enums, frozen structs (1-word and 4-word), and class errors.
func TestTypedThrowsDirect(t *testing.T) {
	img := coroThrowsFixture(t)

	// 1. SmallErr (1-byte enum) -> Int
	throwSmall := coroSym(t, img, "$s10corothrows10throwSmallyS2iAA0C3ErrOYKF")
	res, err := InvokeTypedError(throwSmall, 0, 0, 0, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwSmall(0): %v", err)
	}
	if res.Threw() || int(res.R1) != 100 {
		t.Errorf("throwSmall(0) = (R1=%d, Err=%d), want (100, 0)", int(res.R1), res.Err)
	}
	res, err = InvokeTypedError(throwSmall, 0, 0, 0, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("throwSmall(1): %v", err)
	}
	if !res.Threw() || res.Err != 1 || byte(res.R1) != 0 {
		t.Errorf("throwSmall(1) = (R1=%#x, Err=%d), want (.alpha=0, Err=1)", res.R1, res.Err)
	}
	res, err = InvokeTypedError(throwSmall, 0, 0, 0, []Arg{Int(2)})
	if err != nil {
		t.Fatalf("throwSmall(2): %v", err)
	}
	if !res.Threw() || res.Err != 1 || byte(res.R1) != 1 {
		t.Errorf("throwSmall(2) = (R1=%#x, Err=%d), want (.beta=1, Err=1)", res.R1, res.Err)
	}

	// 2. SmallErr with Void return: proves x21==0 is the sole success gate even
	// when x0 holds non-zero scratch bits on return.
	throwSmallVoid := coroSym(t, img, "$s10corothrows14throwSmallVoidyySiAA0C3ErrOYKF")
	res, err = InvokeTypedError(throwSmallVoid, 0, 0, 0, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwSmallVoid(0): %v", err)
	}
	if res.Threw() {
		t.Errorf("throwSmallVoid(0) threw unexpectedly: Err=%d", res.Err)
	}
	res, err = InvokeTypedError(throwSmallVoid, 0, 0, 0, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("throwSmallVoid(1): %v", err)
	}
	if !res.Threw() || byte(res.R1) != 1 {
		t.Errorf("throwSmallVoid(1) = (R1=%#x, Err=%d), want (.beta=1, Err=1)", res.R1, res.Err)
	}

	// 3. SmallErr with Double return: normal value in v0 (F[0][0]), thrown enum in x0.
	throwSmallFloat := coroSym(t, img, "$s10corothrows19throwSmallFromFloatySdSiAA0C3ErrOYKF")
	res, err = InvokeTypedError(throwSmallFloat, 0, 0, 0, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwSmallFromFloat(0): %v", err)
	}
	if res.Threw() || math.Float64frombits(uint64(res.F[0][0])) != 9.5 {
		t.Errorf("throwSmallFromFloat(0) = (%v, Err=%d), want (9.5, 0)", math.Float64frombits(uint64(res.F[0][0])), res.Err)
	}
	res, err = InvokeTypedError(throwSmallFloat, 0, 0, 0, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("throwSmallFromFloat(1): %v", err)
	}
	if !res.Threw() || byte(res.R1) != 1 {
		t.Errorf("throwSmallFromFloat(1) = (R1=%#x, Err=%d), want (.beta=1, Err=1)", res.R1, res.Err)
	}

	// 4. PayloadErr (3-word direct enum in x0, x1, x2).
	throwPayload := coroSym(t, img, "$s10corothrows12throwPayloadyS2iAA0C3ErrOYKF")
	res, err = InvokeTypedError(throwPayload, 0, 0, 0, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwPayload(0): %v", err)
	}
	if res.Threw() || int(res.R1) != 200 {
		t.Errorf("throwPayload(0) = (%d, Err=%d), want (200, 0)", int(res.R1), res.Err)
	}
	res, err = InvokeTypedError(throwPayload, 0, 0, 0, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("throwPayload(1): %v", err)
	}
	if !res.Threw() || int(res.R1) != 42 || byte(res.R3) != 0 {
		t.Errorf("throwPayload(1) = (R1=%d, R2=%d, R3=%d, Err=%d), want (.code(42), tag=0, Err=1)",
			int(res.R1), int(res.R2), byte(res.R3), res.Err)
	}
	res, err = InvokeTypedError(throwPayload, 0, 0, 0, []Arg{Int(2)})
	if err != nil {
		t.Fatalf("throwPayload(2): %v", err)
	}
	if !res.Threw() || int(res.R1) != 7 || int(res.R2) != 9 || byte(res.R3) != 1 {
		t.Errorf("throwPayload(2) = (R1=%d, R2=%d, R3=%d, Err=%d), want (.pair(7,9), tag=1, Err=1)",
			int(res.R1), int(res.R2), byte(res.R3), res.Err)
	}

	// 5. FrozenStructErr (1 word) via Plan.Execute with ThrowTypedDirect.
	throwFrozen := coroSym(t, img, "$s10corothrows17throwFrozenStructyS2iAA0cD3ErrVYKF")
	directPlan := Plan{
		Symbol:    "$s10corothrows17throwFrozenStructyS2iAA0cD3ErrVYKF",
		Args:      []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedDirect,
	}
	res, err = directPlan.Execute(throwFrozen, 0, 0, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("directPlan.Execute(0): %v", err)
	}
	if res.Threw() || int(res.R1) != 77 {
		t.Errorf("throwFrozenStruct(0) = (%d, Err=%d), want (77, 0)", int(res.R1), res.Err)
	}
	res, err = directPlan.Execute(throwFrozen, 0, 0, []Arg{Int(6)})
	if err != nil {
		t.Fatalf("directPlan.Execute(6): %v", err)
	}
	if !res.Threw() || int(res.R1) != 60 {
		t.Errorf("throwFrozenStruct(6) = (%d, Err=%d), want (60, 1)", int(res.R1), res.Err)
	}

	// 6. FourWordErr (4 words in x0..x3).
	throwFour := coroSym(t, img, "$s10corothrows13throwFourWordyS2iAA0cD3ErrVYKF")
	res, err = InvokeTypedError(throwFour, 0, 0, 0, []Arg{Int(40)})
	if err != nil {
		t.Fatalf("throwFourWord(40): %v", err)
	}
	if !res.Threw() || int(res.R1) != 10 || int(res.R2) != 20 || int(res.R3) != 30 || int(res.R4) != 40 {
		t.Errorf("throwFourWord(40) = (%d,%d,%d,%d, Err=%d), want (10,20,30,40, Err=1)",
			int(res.R1), int(res.R2), int(res.R3), int(res.R4), res.Err)
	}

	// 7. ClassErr (direct retained class pointer in x0, must be swift_released).
	throwClass := coroSym(t, img, "$s10corothrows10throwClassyS2iAA0C3ErrCYKF")
	readClassCode := coroSym(t, img, "$s10corothrows16readClassErrCodeySiAA0cD0CF")
	res, err = InvokeTypedError(throwClass, 0, 0, 0, []Arg{Int(314)})
	if err != nil {
		t.Fatalf("throwClass(314): %v", err)
	}
	if !res.Threw() || res.R1 == 0 {
		t.Fatalf("throwClass(314) = (R1=%#x, Err=%d), want non-nil ClassErr", res.R1, res.Err)
	}
	classObj := res.R1
	codeRes, err := Invoke(readClassCode, 0, 0, []Arg{Int(classObj)})
	if err != nil {
		t.Fatalf("readClassErrCode: %v", err)
	}
	if int(codeRes.R1) != 314 {
		t.Errorf("ClassErr.code = %d, want 314", int(codeRes.R1))
	}
	swiftRelease(t, classObj)
}

// TestTypedThrowsIndirect exercises Swift 6 indirect typed throws (caller-pinned
// error buffer passed as trailing pointer arg with x21 == 1) across resilient
// structs, resilient non-trivial enums, >4-word frozen structs, float-containing
// errors, indirect-result functions (x8 + trailing error ptr), generic throws(E),
// and an 8-arg method where the indirect error slot spills to the stack.
func TestTypedThrowsIndirect(t *testing.T) {
	img := coroThrowsFixture(t)

	// 1. ResilientStructErr via InvokeTypedError and Plan.ExecuteTypedError.
	throwResStruct := coroSym(t, img, "$s10corothrows20throwResilientStructyS2iAA0cD3ErrVYKF")
	readResStruct := coroSym(t, img, "$s10corothrows22readResilientStructErrySi_SitAA0cdE0VF")
	_, resErrSize, _ := vwtLayout(t, img, "$s10corothrows18ResilientStructErrVMa")

	errBuf := make([]byte, resErrSize)
	var pinner runtime.Pinner
	pinner.Pin(&errBuf[0])
	defer pinner.Unpin()
	errPtr := uintptr(unsafe.Pointer(&errBuf[0]))

	// Success path: x21 == 0, normal return 55.
	res, err := InvokeTypedError(throwResStruct, 0, 0, errPtr, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwResilientStruct(0): %v", err)
	}
	if res.Threw() || int(res.R1) != 55 {
		t.Errorf("throwResilientStruct(0) = (%d, Err=%d), want (55, 0)", int(res.R1), res.Err)
	}

	// Throw path via Plan.ExecuteTypedError with register ErrorSlot (x1).
	resPlan := Plan{
		Symbol:    "$s10corothrows20throwResilientStructyS2iAA0cD3ErrVYKF",
		Args:      []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedIndirect,
		ErrorSlot: &ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
	}
	res, err = resPlan.ExecuteTypedError(throwResStruct, 0, 0, errPtr, []Arg{Int(42)})
	if err != nil {
		t.Fatalf("resPlan.ExecuteTypedError(42): %v", err)
	}
	if !res.Threw() {
		t.Fatalf("throwResilientStruct(42) did not throw")
	}
	got, err := Invoke(readResStruct, 0, 0, []Arg{Int(errPtr)})
	if err != nil {
		t.Fatalf("readResilientStructErr: %v", err)
	}
	if int(got.R1) != 42 || int(got.R2) != 1042 {
		t.Errorf("ResilientStructErr = (%d, %d), want (42, 1042)", int(got.R1), int(got.R2))
	}

	// 2. ResilientEnumErr holding a Tracker reference: verify VWT destroy runs deinit.
	throwResEnum := coroSym(t, img, "$s10corothrows18throwResilientEnumyS2iAA0cD3ErrOYKF")
	readResEnum := coroSym(t, img, "$s10corothrows20readResilientEnumErrySi_SitAA0cdE0OF")
	enumMeta, enumSize, enumDestroy := vwtLayout(t, img, "$s10corothrows16ResilientEnumErrOMa")
	enumBuf := make([]byte, enumSize)
	pinner.Pin(&enumBuf[0])
	enumPtr := uintptr(unsafe.Pointer(&enumBuf[0]))

	live0, dest0 := trackerStats(t, img)
	res, err = InvokeTypedError(throwResEnum, 0, 0, enumPtr, []Arg{Int(2)})
	if err != nil {
		t.Fatalf("throwResilientEnum(2): %v", err)
	}
	if !res.Threw() {
		t.Fatalf("throwResilientEnum(2) did not throw")
	}
	live1, _ := trackerStats(t, img)
	if live1 != live0+1 {
		t.Errorf("after throwing ResilientEnumErr.detailed, live=%d, want %d", live1, live0+1)
	}
	enumRead, err := Invoke(readResEnum, 0, 0, []Arg{Int(enumPtr)})
	if err != nil {
		t.Fatalf("readResilientEnumErr: %v", err)
	}
	if int(enumRead.R1) != 55 || int(enumRead.R2) != 999 {
		t.Errorf("ResilientEnumErr = (%d, %d), want (55, 999)", int(enumRead.R1), int(enumRead.R2))
	}
	destroyValue(t, enumDestroy, enumPtr, enumMeta)
	live2, dest2 := trackerStats(t, img)
	if live2 != live0 || dest2 != dest0+1 {
		t.Errorf("after VWT destroy, live=%d (want %d), destroyed=%d (want %d)", live2, live0, dest2, dest0+1)
	}

	// 3. FrozenBigErr (5 words = 40 bytes) and FloatErr (Double field) both use indirect slot.
	throwBig := coroSym(t, img, "$s10corothrows14throwFrozenBigyS2iAA0cD3ErrVYKF")
	var bigBuf [5]int64
	pinner.Pin(&bigBuf[0])
	res, err = InvokeTypedError(throwBig, 0, 0, uintptr(unsafe.Pointer(&bigBuf[0])), []Arg{Int(555)})
	if err != nil {
		t.Fatalf("throwFrozenBig(555): %v", err)
	}
	if !res.Threw() || bigBuf != [5]int64{1, 2, 3, 4, 555} {
		t.Errorf("throwFrozenBig(555) = (%v, Err=%d), want ([1 2 3 4 555], 1)", bigBuf, res.Err)
	}

	throwFloat := coroSym(t, img, "$s10corothrows13throwFloatErrySdSiAA0cD0VYKF")
	var floatErrBuf float64
	pinner.Pin(&floatErrBuf)
	res, err = InvokeTypedError(throwFloat, 0, 0, uintptr(unsafe.Pointer(&floatErrBuf)), []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwFloatErr(0): %v", err)
	}
	if res.Threw() || math.Float64frombits(uint64(res.F[0][0])) != 1.25 {
		t.Errorf("throwFloatErr(0) = (%v, Err=%d), want (1.25, 0)", math.Float64frombits(uint64(res.F[0][0])), res.Err)
	}
	res, err = InvokeTypedError(throwFloat, 0, 0, uintptr(unsafe.Pointer(&floatErrBuf)), []Arg{Int(1)})
	if err != nil {
		t.Fatalf("throwFloatErr(1): %v", err)
	}
	if !res.Threw() || floatErrBuf != 3.5 {
		t.Errorf("throwFloatErr(1) = (%v, Err=%d), want (3.5, 1)", floatErrBuf, res.Err)
	}

	// 4. Indirect normal result (sret in x8) forces even SmallErr to travel indirectly!
	throwSmallSret := coroSym(t, img, "$s10corothrows24throwSmallIndirectResultyAA12ResilientValVSiAA0C3ErrOYKF")
	throwResSret := coroSym(t, img, "$s10corothrows28throwResilientIndirectResultyAA0C3ValVSiAA0C9StructErrVYKF")
	readResVal := coroSym(t, img, "$s10corothrows16readResilientValySi_SitAA0cD0VF")
	_, valSize, _ := vwtLayout(t, img, "$s10corothrows12ResilientValVMa")
	valBuf := make([]byte, valSize)
	pinner.Pin(&valBuf[0])
	valPtr := uintptr(unsafe.Pointer(&valBuf[0]))

	var smallErrByte byte = 0xff
	pinner.Pin(&smallErrByte)
	smallErrPtr := uintptr(unsafe.Pointer(&smallErrByte))

	res, err = InvokeTypedError(throwSmallSret, 0, valPtr, smallErrPtr, []Arg{Int(0)})
	if err != nil {
		t.Fatalf("throwSmallIndirectResult(0): %v", err)
	}
	if res.Threw() {
		t.Fatalf("throwSmallIndirectResult(0) threw")
	}
	rv, _ := Invoke(readResVal, 0, 0, []Arg{Int(valPtr)})
	if int(rv.R1) != 11 || int(rv.R2) != 22 {
		t.Errorf("throwSmallIndirectResult(0) = (%d, %d), want (11, 22)", int(rv.R1), int(rv.R2))
	}
	res, err = InvokeTypedError(throwSmallSret, 0, valPtr, smallErrPtr, []Arg{Int(1)})
	if err != nil {
		t.Fatalf("throwSmallIndirectResult(1): %v", err)
	}
	if !res.Threw() || smallErrByte != 1 {
		t.Errorf("throwSmallIndirectResult(1) = (errByte=%d, Err=%d), want (1, 1)", smallErrByte, res.Err)
	}

	res, err = InvokeTypedError(throwResSret, 0, valPtr, errPtr, []Arg{Int(8)})
	if err != nil {
		t.Fatalf("throwResilientIndirectResult(8): %v", err)
	}
	if !res.Threw() {
		t.Fatalf("throwResilientIndirectResult(8) did not throw")
	}
	got, _ = Invoke(readResStruct, 0, 0, []Arg{Int(errPtr)})
	if int(got.R1) != 8 || int(got.R2) != 777 {
		t.Errorf("throwResilientIndirectResult(8) = (%d, %d), want (8, 777)", int(got.R1), int(got.R2))
	}

	// 5. Generic typed throws: throwGeneric<ResilientStructErr>(val, err, shouldThrow)
	// Explicit: x0=val, x1=&errIn, x2=shouldThrow; Hidden: x3=meta, x4=witness; ErrorSlot: x5=&errOut.
	throwGen := coroSym(t, img, "$s10corothrows12throwGeneric_3err11shouldThrowS2i_xSbtxYKs5ErrorRzlF")
	resErrMeta, _, _ := vwtLayout(t, img, "$s10corothrows18ResilientStructErrVMa")
	confDesc := coroSym(t, img, "$s10corothrows18ResilientStructErrVs5ErrorAAMc")
	getWT := getSymbol(t, coroThrowsLib, "swift_getWitnessTable")
	wtRes, err := Invoke(getWT, 0, 0, []Arg{Int(confDesc), Int(resErrMeta), Int(0)})
	if err != nil {
		t.Fatalf("swift_getWitnessTable: %v", err)
	}
	wt := wtRes.R1

	errInBuf := make([]byte, resErrSize)
	errOutBuf := make([]byte, resErrSize)
	pinner.Pin(&errInBuf[0])
	pinner.Pin(&errOutBuf[0])
	initResErr := coroSym(t, img, "$s10corothrows18ResilientStructErrV4code3tagACSi_SitcfC")
	if _, err := Invoke(initResErr, 0, uintptr(unsafe.Pointer(&errInBuf[0])), []Arg{Int(71), Int(72)}); err != nil {
		t.Fatalf("ResilientStructErr.init: %v", err)
	}
	genPlan := Plan{
		Symbol: "$s10corothrows12throwGeneric_3err11shouldThrowS2i_xSbtxYKs5ErrorRzlF",
		Args: []ArgSpec{
			{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
			{Kind: KindInt, Width: 1, Align: 1, Reg: 2, Stack: -1},
		},
		Hidden: []ArgSpec{
			{Kind: KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
		},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedIndirect,
		ErrorSlot: &ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
	}
	res, err = genPlan.ExecuteTypedError(throwGen, 0, 0, uintptr(unsafe.Pointer(&errOutBuf[0])),
		[]Arg{Int(10), Int(uintptr(unsafe.Pointer(&errInBuf[0]))), Bool(false)}, resErrMeta, wt)
	if err != nil {
		t.Fatalf("throwGeneric(false): %v", err)
	}
	if res.Threw() || int(res.R1) != 11 {
		t.Errorf("throwGeneric(false) = (%d, Err=%d), want (11, 0)", int(res.R1), res.Err)
	}
	res, err = genPlan.ExecuteTypedError(throwGen, 0, 0, uintptr(unsafe.Pointer(&errOutBuf[0])),
		[]Arg{Int(10), Int(uintptr(unsafe.Pointer(&errInBuf[0]))), Bool(true)}, resErrMeta, wt)
	if err != nil {
		t.Fatalf("throwGeneric(true): %v", err)
	}
	if !res.Threw() {
		t.Fatalf("throwGeneric(true) did not throw")
	}
	got, _ = Invoke(readResStruct, 0, 0, []Arg{Int(uintptr(unsafe.Pointer(&errOutBuf[0])))})
	if int(got.R1) != 71 || int(got.R2) != 72 {
		t.Errorf("throwGeneric(true) error = (%d, %d), want (71, 72)", int(got.R1), int(got.R2))
	}

	// 6. 8-integer-arg method on ErrorHost (self in x20): indirect error slot
	// spills to stack slot 0 (0(SP))! Test BOTH InvokeTypedError and Plan.ExecuteTypedError.
	hostInit := coroSym(t, img, "$s10corothrows9ErrorHostV4baseACSi_tcfC")
	hostMethod := coroSym(t, img, "$s10corothrows9ErrorHostV16methodThrow8ArgsyS2i_S7itAA18ResilientStructErrVYKF")
	_, hostSize, _ := vwtLayout(t, img, "$s10corothrows9ErrorHostVMa")
	hostBuf := make([]byte, hostSize)
	pinner.Pin(&hostBuf[0])
	hostPtr := uintptr(unsafe.Pointer(&hostBuf[0]))
	if _, err := Invoke(hostInit, 0, hostPtr, []Arg{Int(1000)}); err != nil {
		t.Fatalf("ErrorHost.init: %v", err)
	}

	eightArgs := []Arg{Int(0), Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7)}
	res, err = InvokeTypedError(hostMethod, hostPtr, 0, errPtr, eightArgs)
	if err != nil {
		t.Fatalf("methodThrow8Args(ok): %v", err)
	}
	if res.Threw() || int(res.R1) != 1028 {
		t.Errorf("methodThrow8Args(ok) = (%d, Err=%d), want (1028, 0)", int(res.R1), res.Err)
	}

	stackErrPlan := Plan{
		Symbol: "$s10corothrows9ErrorHostV16methodThrow8ArgsyS2i_S7itAA18ResilientStructErrVYKF",
		Self:   SelfPointer,
		Args: []ArgSpec{
			{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 7, Stack: -1},
		},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedIndirect,
		ErrorSlot: &ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
	}
	throwArgs := []Arg{Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7), Int(88)}
	res, err = stackErrPlan.ExecuteTypedError(hostMethod, hostPtr, 0, errPtr, throwArgs)
	if err != nil {
		t.Fatalf("methodThrow8Args(throw): %v", err)
	}
	if !res.Threw() {
		t.Fatalf("methodThrow8Args(throw) did not throw")
	}
	got, _ = Invoke(readResStruct, 0, 0, []Arg{Int(errPtr)})
	if int(got.R1) != 88 || int(got.R2) != 1000 {
		t.Errorf("methodThrow8Args(throw) = (%d, %d), want (88, 1000)", int(got.R1), int(got.R2))
	}
}

// TestTypedThrowsPlanRefusalsAndCaptureStub verifies fail-closed execution
// refusals and exact register/stack images (including the 64-byte zeroed inline
// stack invariant from eaaceb6b).
func TestTypedThrowsPlanRefusalsAndCaptureStub(t *testing.T) {
	regPlan := Plan{
		Symbol:    "$sIndirectReg",
		Args:      []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedIndirect,
		ErrorSlot: &ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
	}
	// Plan.Execute must refuse an indirect typed throw plan.
	if _, err := regPlan.Execute(capturestub.CaptureAddr(), 0, 0, []Arg{Int(1)}); err == nil {
		t.Fatal("Plan.Execute accepted ThrowTypedIndirect plan")
	}
	// Plan.ExecuteTypedError must refuse nil errorPtr for ThrowTypedIndirect.
	if _, err := regPlan.ExecuteTypedError(capturestub.CaptureAddr(), 0, 0, 0, []Arg{Int(1)}); err == nil {
		t.Fatal("ExecuteTypedError accepted nil errorPtr for ThrowTypedIndirect")
	}
	// Plan.ExecuteTypedError must refuse non-zero errorPtr for ThrowTypedDirect.
	directPlan := Plan{
		Symbol:    "$sDirect",
		Args:      []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedDirect,
	}
	if _, err := directPlan.ExecuteTypedError(capturestub.CaptureAddr(), 0, 0, 0xdead, []Arg{Int(1)}); err == nil {
		t.Fatal("ExecuteTypedError accepted non-zero errorPtr for ThrowTypedDirect")
	}

	// Capture register ErrorSlot + zeroed 64-byte inline stack.
	capturestub.Reset()
	if _, err := regPlan.ExecuteTypedError(capturestub.CaptureAddr(), 0, 0, 0xbeef01, []Arg{Int(0xaa)}); err != nil {
		t.Fatalf("ExecuteTypedError(reg): %v", err)
	}
	im := capturestub.Read()
	if im.X[0] != 0xaa || im.X[1] != 0xbeef01 || im.X21 != 0 {
		t.Errorf("reg capture = (x0=%#x, x1=%#x, x21=%#x), want (0xaa, 0xbeef01, 0)", im.X[0], im.X[1], im.X21)
	}
	for i, w := range im.Stack {
		if w != 0 {
			t.Errorf("reg capture stack[%d] = %#x, want 0", i, w)
		}
	}

	// Capture stack ErrorSlot (0(SP)) + zeroed remaining 56 bytes of inline stack.
	stackPlan := Plan{
		Symbol: "$sIndirectStack",
		Self:   SelfPointer,
		Args: []ArgSpec{
			{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 7, Stack: -1},
		},
		Result:    ResultSpec{Kind: ResultInt, Reg: 0},
		ThrowKind: ThrowTypedIndirect,
		ErrorSlot: &ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
	}
	capturestub.Reset()
	if _, err := stackPlan.ExecuteTypedError(capturestub.CaptureAddr(), 0x5e1f, 0, 0xbeef02,
		[]Arg{Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7), Int(8)}); err != nil {
		t.Fatalf("ExecuteTypedError(stack): %v", err)
	}
	im = capturestub.Read()
	if im.X20 != 0x5e1f || im.X21 != 0 || im.Stack[0] != 0xbeef02 {
		t.Errorf("stack capture = (x20=%#x, x21=%#x, st0=%#x), want (0x5e1f, 0, 0xbeef02)", im.X20, im.X21, im.Stack[0])
	}
	for i := 1; i < len(im.Stack); i++ {
		if im.Stack[i] != 0 {
			t.Errorf("stack capture stack[%d] = %#x, want 0", i, im.Stack[i])
		}
	}
}

// TestTypedThrowsBalance proves direct ClassErr and indirect ResilientEnumErr
// throws balance to zero live heap block growth when released/destroyed, and
// measurably leak when cleanup is omitted.
func TestTypedThrowsBalance(t *testing.T) {
	img := coroThrowsFixture(t)
	throwClass := coroSym(t, img, "$s10corothrows10throwClassyS2iAA0C3ErrCYKF")
	throwResEnum := coroSym(t, img, "$s10corothrows18throwResilientEnumyS2iAA0cD3ErrOYKF")
	enumMeta, enumSize, enumDestroy := vwtLayout(t, img, "$s10corothrows16ResilientEnumErrOMa")

	enumBuf := make([]byte, enumSize)
	var pinner runtime.Pinner
	pinner.Pin(&enumBuf[0])
	defer pinner.Unpin()
	enumPtr := uintptr(unsafe.Pointer(&enumBuf[0]))

	balanced := func(n int) {
		for i := 0; i < n; i++ {
			r, err := InvokeTypedError(throwClass, 0, 0, 0, []Arg{Int(uintptr(i + 1))})
			if err != nil || !r.Threw() {
				t.Fatalf("throwClass: err=%v threw=%v", err, r.Threw())
			}
			swiftRelease(t, r.R1)

			r2, err := InvokeTypedError(throwResEnum, 0, 0, enumPtr, []Arg{Int(2)})
			if err != nil || !r2.Threw() {
				t.Fatalf("throwResilientEnum: err=%v threw=%v", err, r2.Threw())
			}
			destroyValue(t, enumDestroy, enumPtr, enumMeta)
		}
	}
	leaking := func(n int) {
		for i := 0; i < n; i++ {
			if _, err := InvokeTypedError(throwClass, 0, 0, 0, []Arg{Int(uintptr(i + 1))}); err != nil {
				t.Fatalf("throwClass leak: %v", err)
			}
		}
	}

	fixturebuild.Balance(t, 800, balanced, leaking)
}
