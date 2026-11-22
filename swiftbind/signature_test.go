package swiftbind

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
)

func TestSymbolKindString(t *testing.T) {
	tests := []struct {
		kind SymbolKind
		want string
	}{
		{SymbolOther, "other"},
		{SymbolFunc, "func"},
		{SymbolAsyncFunc, "async-func"},
		{SymbolTypeMetadataAccessor, "type-metadata-accessor"},
		{SymbolProtocolDescriptor, "protocol-descriptor"},
		{SymbolWitnessTable, "witness-table"},
		{SymbolKind(99), "SymbolKind(99)"},
	}
	for _, tc := range tests {
		if got := tc.kind.String(); got != tc.want {
			t.Errorf("SymbolKind(%d).String() = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

func TestClassifySymbol(t *testing.T) {
	tests := []struct {
		name    string
		mangled string
		want    SymbolKind
	}{
		// Positive classifications (both with and without Mach-O leading '_').
		{"sync func", "$s8MyModule3addyS2i_SitF", SymbolFunc},
		{"sync func underscore", "_$s8MyModule3addyS2i_SitF", SymbolFunc},
		{"sync throwing func", "_$s8MyModule6divide_2byS2i_SitKF", SymbolFunc},
		{"sync void func", "$s8MyModule4noopyyF", SymbolFunc},
		{"async func pointer", "$s8MyModule5fetch2idS2i_tYaKFTu", SymbolAsyncFunc},
		{"async non-throwing pointer", "_$s8MyModule12fetchNoThrow2idS2i_tYaFTu", SymbolAsyncFunc},
		{"type metadata accessor", "$s8MyModule5PointVMa", SymbolTypeMetadataAccessor},
		{"nested type metadata accessor", "_$s6Probe25OuterO5InnerVMa", SymbolTypeMetadataAccessor},
		{"protocol descriptor", "$s8MyModule8DrawableMp", SymbolProtocolDescriptor},
		{"witness table", "_$s8MyModule5PointVAA8DrawableAAWP", SymbolWitnessTable},

		// Exclusions -> SymbolOther.
		{"raw async entry YaF", "$s8MyModule10fetchFloatyS2fYaF", SymbolOther},
		{"raw async throwing entry YaKF", "_$s8MyModule5fetch2idS2i_tYaKF", SymbolOther},
		{"dispatch thunk Tj", "$s8MyModule3BoxC3getSiyFTj", SymbolOther},
		{"method descriptor Tq", "$s8MyModule3BoxC3getSiyFTq", SymbolOther},
		{"static func FZ", "$s8MyModule3BoxC4makeyS2iFZ", SymbolOther},
		{"allocating init fC", "$s8MyModule3BoxCyACSicfC", SymbolOther},
		{"init fc", "$s8MyModule3BoxCyACSicfc", SymbolOther},
		{"deinit fd", "$s8MyModule3BoxCfd", SymbolOther},
		{"deallocating deinit fD", "$s8MyModule3BoxCfD", SymbolOther},
		{"getter vg", "$s8MyModule5PointV1xSivg", SymbolOther},
		{"setter vs", "$s8MyModule5PointV1xSivs", SymbolOther},
		{"modify coroutine vM", "$s8MyModule5PointV1xSivM", SymbolOther},
		{"read coroutine vr", "$s8MyModule5PointV1xSivr", SymbolOther},
		{"stored property vp", "$s8MyModule9globalVarSivp", SymbolOther},
		{"nominal type descriptor Mn", "$s8MyModule5PointVMn", SymbolOther},
		{"type metadata N", "$s8MyModule5PointVN", SymbolOther},
		{"non-swift C symbol", "_malloc", SymbolOther},
		{"empty", "", SymbolOther},
		{"prefix only", "$s", SymbolOther},
		{"underscore prefix only", "_$s", SymbolOther},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifySymbol(tc.mangled); got != tc.want {
				t.Errorf("classifySymbol(%q) = %v, want %v", tc.mangled, got, tc.want)
			}
		})
	}
}

func TestParseDemangledSymbol(t *testing.T) {
	tests := []struct {
		name           string
		mangled        string
		demangled      string
		wantKind       SymbolKind
		wantModule     string
		wantName       string
		wantParams     []string
		wantResult     string
		wantAsync      bool
		wantThrows     bool
		wantTypedThrow bool
		wantReject     bool
	}{
		{
			name:       "sync unlabeled add",
			mangled:    "$s8MyModule3addyS2i_SitF",
			demangled:  "MyModule.add(Swift.Int, Swift.Int) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.add(_:_:)",
			wantParams: []string{"Swift.Int", "Swift.Int"},
			wantResult: "Swift.Int",
		},
		{
			name:       "sync labeled throws divide",
			mangled:    "_$s8MyModule6divide_2byS2i_SitKF",
			demangled:  "MyModule.divide(_: Swift.Int, by: Swift.Int) throws -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.divide(_:by:)",
			wantParams: []string{"Swift.Int", "Swift.Int"},
			wantResult: "Swift.Int",
			wantThrows: true,
		},
		{
			name:       "sync unlabeled first labeled second without explicit underscore",
			mangled:    "$s8MyModule6divide_2byS2i_SitKF",
			demangled:  "MyModule.divide(Swift.Int, by: Swift.Int) throws -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.divide(_:by:)",
			wantParams: []string{"Swift.Int", "Swift.Int"},
			wantResult: "Swift.Int",
			wantThrows: true,
		},
		{
			name:       "sync zero-arg void",
			mangled:    "$s8MyModule4noopyyF",
			demangled:  "MyModule.noop() -> ()",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.noop()",
			wantResult: "()",
		},
		{
			name:       "async throws with pointer prefix",
			mangled:    "$s8MyModule5fetch2idS2i_tYaKFTu",
			demangled:  "async function pointer to MyModule.fetch(id: Swift.Int) async throws -> Swift.Int",
			wantKind:   SymbolAsyncFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.fetch(id:)",
			wantParams: []string{"Swift.Int"},
			wantResult: "Swift.Int",
			wantAsync:  true,
			wantThrows: true,
		},
		{
			name:       "async non-throwing bare form",
			mangled:    "$s8MyModule12fetchNoThrow2idS2i_tYaFTu",
			demangled:  "MyModule.fetchNoThrow(id: Swift.Int) async -> Swift.Int",
			wantKind:   SymbolAsyncFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.fetchNoThrow(id:)",
			wantParams: []string{"Swift.Int"},
			wantResult: "Swift.Int",
			wantAsync:  true,
		},
		{
			name:       "optional pointers both spellings",
			mangled:    "$s8MyModule7ptrFuncySVSgSV_SvSgs13OpaquePointerVSgtF",
			demangled:  "MyModule.ptrFunc(Swift.UnsafeRawPointer, Swift.UnsafeMutableRawPointer?, Swift.Optional<Swift.OpaquePointer>) -> Swift.UnsafeRawPointer?",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.ptrFunc(_:_:_:)",
			wantParams: []string{"Swift.UnsafeRawPointer", "Swift.UnsafeMutableRawPointer?", "Swift.Optional<Swift.OpaquePointer>"},
			wantResult: "Swift.UnsafeRawPointer?",
		},
		{
			name:       "type metadata accessor",
			mangled:    "$s8MyModule5PointVMa",
			demangled:  "type metadata accessor for MyModule.Point",
			wantKind:   SymbolTypeMetadataAccessor,
			wantModule: "MyModule",
			wantName:   "MyModule.Point",
		},
		{
			name:       "nested type metadata accessor",
			mangled:    "$s6Probe25OuterO5InnerVMa",
			demangled:  "type metadata accessor for Probe2.Outer.Inner",
			wantKind:   SymbolTypeMetadataAccessor,
			wantModule: "Probe2",
			wantName:   "Probe2.Outer.Inner",
		},
		{
			name:       "protocol descriptor",
			mangled:    "$s8MyModule8DrawableMp",
			demangled:  "protocol descriptor for MyModule.Drawable",
			wantKind:   SymbolProtocolDescriptor,
			wantModule: "MyModule",
			wantName:   "MyModule.Drawable",
		},
		{
			name:       "protocol witness table",
			mangled:    "$s8MyModule5PointVAA8DrawableAAWP",
			demangled:  "protocol witness table for MyModule.Point : MyModule.Drawable in MyModule",
			wantKind:   SymbolWitnessTable,
			wantModule: "MyModule",
			wantName:   "MyModule.Point : MyModule.Drawable",
		},

		// Fail-closed rejections that preserve Name for diagnostics where parseable.
		{
			name:           "typed throws rejected",
			mangled:        "$s8MyModule11typedThrowsyS2iAA0A3ErrVYKF",
			demangled:      "MyModule.typedThrows(Swift.Int) throws(MyModule.MyErr) -> Swift.Int",
			wantKind:       SymbolFunc,
			wantModule:     "MyModule",
			wantName:       "MyModule.typedThrows(_:)",
			wantParams:     []string{"Swift.Int"},
			wantResult:     "Swift.Int",
			wantThrows:     true,
			wantTypedThrow: true,
			wantReject:     true,
		},
		{
			name:       "raw async typed throws downgraded from SymbolFunc",
			mangled:    "$s8MyModule11typedThrowsyS2iAA0A3ErrVYaYKF",
			demangled:  "MyModule.typedThrows(Swift.Int) async throws(MyModule.MyErr) -> Swift.Int",
			wantKind:   SymbolOther,
			wantModule: "MyModule",
			wantName:   "MyModule.typedThrows(_:)",
			wantAsync:  true,
			wantThrows: true,
			wantReject: true,
		},
		{
			name:       "instance method rejected",
			mangled:    "$s8MyModule3BoxC3getSiyF",
			demangled:  "MyModule.Box.get() -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.Box.get()",
			wantResult: "Swift.Int",
			wantReject: true,
		},
		{
			name:       "async instance method rejected",
			mangled:    "$s8MyModule3BoxC8asyncGetSiyYaFTu",
			demangled:  "async function pointer to MyModule.Box.asyncGet() async -> Swift.Int",
			wantKind:   SymbolAsyncFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.Box.asyncGet()",
			wantResult: "Swift.Int",
			wantAsync:  true,
			wantReject: true,
		},
		{
			name:       "curried method rejected",
			mangled:    "$s8MyModule3BoxC3getSiyF",
			demangled:  "MyModule.Box.get(MyModule.Box) -> () -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.Box.get(_:)",
			wantReject: true,
		},
		{
			name:       "curried free func return rejected",
			mangled:    "$s8MyModule9makeAdderyS2icSiF",
			demangled:  "MyModule.makeAdder(Swift.Int) -> (Swift.Int) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.makeAdder(_:)",
			wantReject: true,
		},
		{
			name:       "generic function rejected",
			mangled:    "$s8MyModule11genericFuncyxxlF",
			demangled:  "MyModule.genericFunc<A>(A) -> A",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.genericFunc(_:)",
			wantReject: true,
		},
		{
			name:       "inout parameter rejected",
			mangled:    "$s8MyModule9inoutFuncyySizF",
			demangled:  "MyModule.inoutFunc(inout Swift.Int) -> ()",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.inoutFunc(_:)",
			wantReject: true,
		},
		{
			name:       "consuming __owned parameter rejected",
			mangled:    "$s8MyModule13consumingFuncyS2inF",
			demangled:  "MyModule.consumingFunc(__owned Swift.Int) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.consumingFunc(_:)",
			wantReject: true,
		},
		{
			name:       "consuming keyword rejected",
			mangled:    "$s8MyModule13consumingFuncyS2inF",
			demangled:  "MyModule.consumingFunc(consuming Swift.Int) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.consumingFunc(_:)",
			wantReject: true,
		},
		{
			name:       "borrowing keyword rejected",
			mangled:    "$s8MyModule13borrowingFuncyS2iF",
			demangled:  "MyModule.borrowingFunc(borrowing Swift.Int) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.borrowingFunc(_:)",
			wantReject: true,
		},
		{
			name:       "closure parameter rejected",
			mangled:    "$s8MyModule11closureFuncyS3iXEF",
			demangled:  "MyModule.closureFunc((Swift.Int) -> Swift.Int) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.closureFunc(_:)",
			wantReject: true,
		},
		{
			name:       "tuple parameter rejected",
			mangled:    "$s8MyModule9tupleFuncySi_SitSi_Sit_tF",
			demangled:  "MyModule.tupleFunc((Swift.Int, Swift.Int)) -> (Swift.Int, Swift.Int)",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.tupleFunc(_:)",
			wantReject: true,
		},
		{
			name:       "variadic parameter rejected",
			mangled:    "$s8MyModule12variadicFuncyS2id_tF",
			demangled:  "MyModule.variadicFunc(Swift.Int...) -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.variadicFunc(_:)",
			wantReject: true,
		},
		{
			name:       "dispatch thunk async pointer rejected",
			mangled:    "$s8MyModule6WorkerC4pingyS2iYaFTjTu",
			demangled:  "async function pointer to dispatch thunk of MyModule.Worker.ping(Swift.Int) async -> Swift.Int",
			wantKind:   SymbolAsyncFunc,
			wantReject: true,
		},
		{
			name:       "rethrows rejected",
			mangled:    "$s8MyModule3fooSiyKF",
			demangled:  "MyModule.foo() rethrows -> Swift.Int",
			wantKind:   SymbolFunc,
			wantModule: "MyModule",
			wantName:   "MyModule.foo()",
			wantReject: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseDemangledSymbol(tc.mangled, tc.demangled)
			if got.Symbol.Kind != tc.wantKind {
				t.Errorf("Kind = %v, want %v", got.Symbol.Kind, tc.wantKind)
			}
			if tc.wantModule != "" && got.Symbol.Module != tc.wantModule {
				t.Errorf("Module = %q, want %q", got.Symbol.Module, tc.wantModule)
			}
			if tc.wantName != "" && got.Symbol.Name != tc.wantName {
				t.Errorf("Name = %q, want %q", got.Symbol.Name, tc.wantName)
			}
			if tc.wantReject {
				if got.RejectErr == nil {
					t.Fatalf("expected RejectErr, got nil (Func=%+v)", got.Func)
				}
				if !errors.Is(got.RejectErr, ErrUnsupportedSignature) {
					t.Errorf("RejectErr = %v, want wrapping ErrUnsupportedSignature", got.RejectErr)
				}
				if tc.wantTypedThrow && (got.Func == nil || !got.Func.TypedThrows) {
					t.Errorf("expected Func.TypedThrows == true, got %+v", got.Func)
				}
				return
			}
			if got.RejectErr != nil {
				t.Fatalf("unexpected RejectErr: %v", got.RejectErr)
			}
			if tc.wantKind == SymbolFunc || tc.wantKind == SymbolAsyncFunc {
				if got.Func == nil {
					t.Fatalf("Func is nil")
				}
				if !reflect.DeepEqual(got.Func.Params, tc.wantParams) {
					t.Errorf("Params = %v, want %v", got.Func.Params, tc.wantParams)
				}
				if got.Func.Result != tc.wantResult {
					t.Errorf("Result = %q, want %q", got.Func.Result, tc.wantResult)
				}
				if got.Func.Async != tc.wantAsync {
					t.Errorf("Async = %v, want %v", got.Func.Async, tc.wantAsync)
				}
				if got.Func.Throws != tc.wantThrows {
					t.Errorf("Throws = %v, want %v", got.Func.Throws, tc.wantThrows)
				}
			}
		})
	}
}

func TestMatchAndLowerSyncScalarsAndPointers(t *testing.T) {
	tests := []struct {
		name       string
		demangled  string
		fnType     reflect.Type
		wantKind   swiftcall.Kind
		wantWidth  int
		wantAlign  int
		wantRes    swiftcall.ResultKind
		wantThrows bool
	}{
		{"int", "M.f(Swift.Int) -> Swift.Int", reflect.TypeOf((func(int) int)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"uint", "M.f(Swift.UInt) -> Swift.UInt", reflect.TypeOf((func(uint) uint)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"uintptr", "M.f(Swift.UInt) -> Swift.UInt", reflect.TypeOf((func(uintptr) uintptr)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"int8", "M.f(Swift.Int8) -> Swift.Int8", reflect.TypeOf((func(int8) int8)(nil)), swiftcall.KindInt, 1, 1, swiftcall.ResultInt, false},
		{"uint8", "M.f(Swift.UInt8) -> Swift.UInt8", reflect.TypeOf((func(uint8) uint8)(nil)), swiftcall.KindInt, 1, 1, swiftcall.ResultInt, false},
		{"int16", "M.f(Swift.Int16) -> Swift.Int16", reflect.TypeOf((func(int16) int16)(nil)), swiftcall.KindInt, 2, 2, swiftcall.ResultInt, false},
		{"uint16", "M.f(Swift.UInt16) -> Swift.UInt16", reflect.TypeOf((func(uint16) uint16)(nil)), swiftcall.KindInt, 2, 2, swiftcall.ResultInt, false},
		{"int32", "M.f(Swift.Int32) -> Swift.Int32", reflect.TypeOf((func(int32) int32)(nil)), swiftcall.KindInt, 4, 4, swiftcall.ResultInt, false},
		{"uint32", "M.f(Swift.UInt32) -> Swift.UInt32", reflect.TypeOf((func(uint32) uint32)(nil)), swiftcall.KindInt, 4, 4, swiftcall.ResultInt, false},
		{"int64", "M.f(Swift.Int64) -> Swift.Int64", reflect.TypeOf((func(int64) int64)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"uint64", "M.f(Swift.UInt64) -> Swift.UInt64", reflect.TypeOf((func(uint64) uint64)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"bool", "M.f(Swift.Bool) -> Swift.Bool", reflect.TypeOf((func(bool) bool)(nil)), swiftcall.KindInt, 1, 1, swiftcall.ResultInt, false},
		{"float32", "M.f(Swift.Float) -> Swift.Float", reflect.TypeOf((func(float32) float32)(nil)), swiftcall.KindFloat, 4, 4, swiftcall.ResultFloat, false},
		{"float64", "M.f(Swift.Double) -> Swift.Double", reflect.TypeOf((func(float64) float64)(nil)), swiftcall.KindFloat, 8, 8, swiftcall.ResultFloat, false},
		{"UnsafeRawPointer", "M.f(Swift.UnsafeRawPointer) -> Swift.UnsafeRawPointer", reflect.TypeOf((func(unsafe.Pointer) unsafe.Pointer)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"UnsafeMutableRawPointer", "M.f(Swift.UnsafeMutableRawPointer) -> Swift.UnsafeMutableRawPointer", reflect.TypeOf((func(unsafe.Pointer) unsafe.Pointer)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"OpaquePointer", "M.f(Swift.OpaquePointer) -> Swift.OpaquePointer", reflect.TypeOf((func(unsafe.Pointer) unsafe.Pointer)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"Optional UnsafeRawPointer question", "M.f(Swift.UnsafeRawPointer?) -> Swift.UnsafeRawPointer?", reflect.TypeOf((func(unsafe.Pointer) unsafe.Pointer)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"Optional UnsafeMutableRawPointer generic", "M.f(Swift.Optional<Swift.UnsafeMutableRawPointer>) -> Swift.Optional<Swift.UnsafeMutableRawPointer>", reflect.TypeOf((func(unsafe.Pointer) unsafe.Pointer)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"Optional OpaquePointer generic", "M.f(Swift.Optional<Swift.OpaquePointer>) -> Swift.OpaquePointer?", reflect.TypeOf((func(unsafe.Pointer) unsafe.Pointer)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, false},
		{"throws void", "M.f(Swift.Int) throws -> ()", reflect.TypeOf((func(int) error)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultNone, true},
		{"throws Swift.Void", "M.f(Swift.Int) throws -> Swift.Void", reflect.TypeOf((func(int) error)(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultNone, true},
		{"throws int", "M.f(Swift.Int) throws -> Swift.Int", reflect.TypeOf((func(int) (int, error))(nil)), swiftcall.KindInt, 8, 8, swiftcall.ResultInt, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed := parseDemangledSymbol("_$s1M1fyS2iF", tc.demangled)
			plan, err := matchAndLowerSyncForArch(parsed, tc.fnType, "arm64")
			if err != nil {
				t.Fatalf("matchAndLowerSyncForArch failed: %v", err)
			}
			if plan.Symbol != "$s1M1fyS2iF" {
				t.Errorf("plan.Symbol = %q, want leading underscore stripped", plan.Symbol)
			}
			if len(plan.Args) != 1 {
				t.Fatalf("len(plan.Args) = %d, want 1", len(plan.Args))
			}
			a := plan.Args[0]
			if a.Kind != tc.wantKind || a.Width != tc.wantWidth || a.Align != tc.wantAlign || a.Reg != 0 || a.Stack != -1 {
				t.Errorf("arg0 = %+v, want kind=%v width=%d align=%d reg=0 stack=-1", a, tc.wantKind, tc.wantWidth, tc.wantAlign)
			}
			if plan.Result.Kind != tc.wantRes || plan.Result.Reg != 0 {
				t.Errorf("Result = %+v, want kind=%v reg=0", plan.Result, tc.wantRes)
			}
			if plan.Throws != tc.wantThrows {
				t.Errorf("Throws = %v, want %v", plan.Throws, tc.wantThrows)
			}
			if tc.wantThrows && plan.ThrowKind != swiftcall.ThrowUntyped {
				t.Errorf("ThrowKind = %v, want ThrowUntyped", plan.ThrowKind)
			}
			if !tc.wantThrows && plan.ThrowKind != swiftcall.ThrowNone {
				t.Errorf("ThrowKind = %v, want ThrowNone", plan.ThrowKind)
			}
		})
	}
}

func TestMatchAndLowerSyncPackedStackSpill(t *testing.T) {
	// Matches swiftcall/spill_darwin_arm64_test.go TestSpillPackedSubword:
	// 8 Int args in x0..x7, then Bool, Int8, UInt8, Bool, Int16, UInt16, Int32, UInt32, Int64
	// packed at natural alignment on the stack.
	demangled := "spillprobe.spillPackedSubword(" +
		"Swift.Int, Swift.Int, Swift.Int, Swift.Int, " +
		"Swift.Int, Swift.Int, Swift.Int, Swift.Int, " +
		"Swift.Bool, Swift.Int8, Swift.UInt8, Swift.Bool, " +
		"Swift.Int16, Swift.UInt16, " +
		"Swift.Int32, Swift.UInt32, " +
		"Swift.Int64" +
		") -> Swift.Int64"
	fnType := reflect.TypeOf((func(
		int, int, int, int, int, int, int, int,
		bool, int8, uint8, bool,
		int16, uint16,
		int32, uint32,
		int64,
	) int64)(nil))

	parsed := parseDemangledSymbol("$s10spillprobe18spillPackedSubwordys5Int64VSi_S7iSbs4Int8Vs5UInt8VSbs5Int16Vs6UInt16Vs5Int32Vs6UInt32VADtF", demangled)
	plan, err := matchAndLowerSyncForArch(parsed, fnType, "arm64")
	if err != nil {
		t.Fatalf("matchAndLowerSyncForArch failed: %v", err)
	}
	if len(plan.Args) != 17 {
		t.Fatalf("len(Args) = %d, want 17", len(plan.Args))
	}
	for i := 0; i < 8; i++ {
		want := swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: i, Stack: -1}
		if plan.Args[i] != want {
			t.Errorf("arg %d = %+v, want %+v", i, plan.Args[i], want)
		}
	}
	wantSpills := []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 0}, // Bool @ 0
		{Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 1}, // Int8 @ 1
		{Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 2}, // UInt8 @ 2
		{Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 3}, // Bool @ 3
		{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 4}, // Int16 @ 4
		{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 6}, // UInt16 @ 6
		{Kind: swiftcall.KindInt, Width: 4, Align: 4, Reg: -1, Stack: 1, StackByte: 0}, // Int32 @ 8
		{Kind: swiftcall.KindInt, Width: 4, Align: 4, Reg: -1, Stack: 1, StackByte: 4}, // UInt32 @ 12
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 2, StackByte: 0}, // Int64 @ 16
	}
	for i, want := range wantSpills {
		if got := plan.Args[8+i]; got != want {
			t.Errorf("spill arg %d = %+v, want %+v", 8+i, got, want)
		}
	}

	// Mixed float + int spill: verify float regs D0..D7 allocate independently
	// of X0..X7, and spilled float32/float64 align properly on the shared stack.
	floatSpillDem := "M.floats(" +
		"Swift.Float, Swift.Float, Swift.Float, Swift.Float, " +
		"Swift.Float, Swift.Float, Swift.Float, Swift.Float, " +
		"Swift.Float, Swift.Double, Swift.Float" +
		") -> Swift.Double"
	floatFn := reflect.TypeOf((func(
		float32, float32, float32, float32,
		float32, float32, float32, float32,
		float32, float64, float32,
	) float64)(nil))
	fplan, err := matchAndLowerSyncForArch(parseDemangledSymbol("$s1M6floatsySdSfF", floatSpillDem), floatFn, "arm64")
	if err != nil {
		t.Fatalf("float spill failed: %v", err)
	}
	wantFloatSpills := []swiftcall.ArgSpec{
		{Kind: swiftcall.KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 0}, // offset 0
		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 1, StackByte: 0}, // aligned up to 8
		{Kind: swiftcall.KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 2, StackByte: 0}, // offset 16
	}
	for i, want := range wantFloatSpills {
		if got := fplan.Args[8+i]; got != want {
			t.Errorf("float spill arg %d = %+v, want %+v", 8+i, got, want)
		}
	}
}

func TestMatchAndLowerSyncOverloadDisambiguation(t *testing.T) {
	overloads := []parsedSymbol{
		parseDemangledSymbol("$s8MyModule3addyS2i_SitF", "MyModule.add(Swift.Int, Swift.Int) -> Swift.Int"),
		parseDemangledSymbol("$s8MyModule3addyS2d_SdtF", "MyModule.add(Swift.Double, Swift.Double) -> Swift.Double"),
	}
	for _, ov := range overloads {
		if ov.Symbol.Name != "MyModule.add(_:_:)" {
			t.Fatalf("overload canonical name = %q, want MyModule.add(_:_:)", ov.Symbol.Name)
		}
	}

	intFn := reflect.TypeOf((func(int, int) int)(nil))
	doubleFn := reflect.TypeOf((func(float64, float64) float64)(nil))
	int32Fn := reflect.TypeOf((func(int32, int32) int32)(nil))

	if _, err := matchAndLowerSyncForArch(overloads[0], intFn, "arm64"); err != nil {
		t.Errorf("int overload should match intFn: %v", err)
	}
	if _, err := matchAndLowerSyncForArch(overloads[1], intFn, "arm64"); !errors.Is(err, errSignatureMismatch) {
		t.Errorf("double overload against intFn = %v, want errSignatureMismatch", err)
	}
	if _, err := matchAndLowerSyncForArch(overloads[0], doubleFn, "arm64"); !errors.Is(err, errSignatureMismatch) {
		t.Errorf("int overload against doubleFn = %v, want errSignatureMismatch", err)
	}
	if _, err := matchAndLowerSyncForArch(overloads[1], doubleFn, "arm64"); err != nil {
		t.Errorf("double overload should match doubleFn: %v", err)
	}
	for i, ov := range overloads {
		if _, err := matchAndLowerSyncForArch(ov, int32Fn, "arm64"); !errors.Is(err, errSignatureMismatch) {
			t.Errorf("overload %d against int32Fn = %v, want errSignatureMismatch", i, err)
		}
	}
}

func TestMatchAndLowerSyncAMD64Envelope(t *testing.T) {
	pAdd := parseDemangledSymbol("$s1M3addyS2i_SitF", "M.add(Swift.Int, Swift.Int) -> Swift.Int")
	if _, err := matchAndLowerSyncForArch(pAdd, reflect.TypeOf((func(int, int) int)(nil)), "amd64"); err != nil {
		t.Fatalf("2-word int add should succeed on amd64: %v", err)
	}
	pVoid := parseDemangledSymbol("$s1M4noopyyF", "M.noop() -> ()")
	if _, err := matchAndLowerSyncForArch(pVoid, reflect.TypeOf((func())(nil)), "amd64"); err != nil {
		t.Fatalf("0-arg void should succeed on amd64: %v", err)
	}

	rejected := []struct {
		name      string
		demangled string
		fnType    reflect.Type
	}{
		{"3 int args", "M.f(Swift.Int, Swift.Int, Swift.Int) -> Swift.Int", reflect.TypeOf((func(int, int, int) int)(nil))},
		{"sub-word arg", "M.f(Swift.Int32) -> Swift.Int", reflect.TypeOf((func(int32) int)(nil))},
		{"float arg", "M.f(Swift.Double) -> Swift.Int", reflect.TypeOf((func(float64) int)(nil))},
		{"float result", "M.f(Swift.Int) -> Swift.Double", reflect.TypeOf((func(int) float64)(nil))},
		{"throws", "M.f(Swift.Int) throws -> Swift.Int", reflect.TypeOf((func(int) (int, error))(nil))},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			p := parseDemangledSymbol("$s1M1fyS2iF", tc.demangled)
			_, err := matchAndLowerSyncForArch(p, tc.fnType, "amd64")
			if !errors.Is(err, ErrUnsupportedSignature) {
				t.Errorf("amd64 %s: err = %v, want ErrUnsupportedSignature", tc.name, err)
			}
		})
	}
}

func TestMatchAndLowerAsync(t *testing.T) {
	tests := []struct {
		name      string
		mangled   string
		demangled string
		fnType    reflect.Type
		want      swiftasync.Plan
	}{
		{
			name:      "async throws int",
			mangled:   "_$s8MyModule5fetch2idS2i_tYaKFTu",
			demangled: "async function pointer to MyModule.fetch(id: Swift.Int) async throws -> Swift.Int",
			fnType:    reflect.TypeOf((func(context.Context, int) (int, error))(nil)),
			want: swiftasync.Plan{
				Symbol: "$s8MyModule5fetch2idS2i_tYaKFTu",
				Args:   1,
				Result: swiftasync.ResultWord,
				Throws: true,
			},
		},
		{
			name:      "async non-throwing int",
			mangled:   "$s8MyModule12fetchNoThrow2idS2i_tYaFTu",
			demangled: "async function pointer to MyModule.fetchNoThrow(id: Swift.Int) async -> Swift.Int",
			fnType:    reflect.TypeOf((func(context.Context, int) (int, error))(nil)),
			want: swiftasync.Plan{
				Symbol: "$s8MyModule12fetchNoThrow2idS2i_tYaFTu",
				Args:   1,
				Result: swiftasync.ResultWord,
				Throws: false,
			},
		},
		{
			name:      "async void",
			mangled:   "$s8MyModule9fetchVoidyyYaFTu",
			demangled: "async function pointer to MyModule.fetchVoid() async -> ()",
			fnType:    reflect.TypeOf((func(context.Context) error)(nil)),
			want: swiftasync.Plan{
				Symbol: "$s8MyModule9fetchVoidyyYaFTu",
				Result: swiftasync.ResultVoid,
				Throws: false,
			},
		},
		{
			name:      "async throws void",
			mangled:   "$s8MyModule15fetchVoidThrowsyyYaKFTu",
			demangled: "async function pointer to MyModule.fetchVoidThrows() async throws -> Swift.Void",
			fnType:    reflect.TypeOf((func(context.Context) error)(nil)),
			want: swiftasync.Plan{
				Symbol: "$s8MyModule15fetchVoidThrowsyyYaKFTu",
				Result: swiftasync.ResultVoid,
				Throws: true,
			},
		},
		{
			name:      "async double to double",
			mangled:   "$s8MyModule11fetchDoubleyS2dYaFTu",
			demangled: "async function pointer to MyModule.fetchDouble(Swift.Double) async -> Swift.Double",
			fnType:    reflect.TypeOf((func(context.Context, float64) (float64, error))(nil)),
			want: swiftasync.Plan{
				Symbol:       "$s8MyModule11fetchDoubleyS2dYaFTu",
				FloatArgs:    1,
				Result:       swiftasync.ResultDirect,
				ResultFloats: 1,
			},
		},
		{
			name:      "async mixed int and float returning int uses ResultDirect",
			mangled:   "$s8MyModule5mixedySiSi_SdtYaKFTu",
			demangled: "async function pointer to MyModule.mixed(Swift.Int, Swift.Double) async throws -> Swift.Int",
			fnType:    reflect.TypeOf((func(context.Context, int, float64) (int, error))(nil)),
			want: swiftasync.Plan{
				Symbol:      "$s8MyModule5mixedySiSi_SdtYaKFTu",
				Args:        1,
				FloatArgs:   1,
				Result:      swiftasync.ResultDirect,
				ResultWords: 1,
				Throws:      true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := parseDemangledSymbol(tc.mangled, tc.demangled)
			got, err := matchAndLowerAsyncForArch(p, tc.fnType, "arm64")
			if err != nil {
				t.Fatalf("matchAndLowerAsyncForArch failed: %v", err)
			}
			if got != tc.want {
				t.Errorf("plan = %+v, want %+v", got, tc.want)
			}
			// Async must fail closed on amd64.
			if _, err := matchAndLowerAsyncForArch(p, tc.fnType, "amd64"); !errors.Is(err, ErrUnsupportedSignature) {
				t.Errorf("amd64 async err = %v, want ErrUnsupportedSignature", err)
			}
		})
	}
}

func TestFailClosedRejections(t *testing.T) {
	type myStruct struct{ X int }
	type myInt int

	t.Run("invalid Go targets", func(t *testing.T) {
		for _, typ := range []reflect.Type{nil, reflect.TypeOf(42), reflect.TypeOf("hi")} {
			if _, err := validateGoFuncType(typ); !errors.Is(err, ErrInvalidTarget) {
				t.Errorf("validateGoFuncType(%v) = %v, want ErrInvalidTarget", typ, err)
			}
		}
	})

	t.Run("unsupported Go func types", func(t *testing.T) {
		badGoFuncs := []struct {
			name string
			typ  reflect.Type
		}{
			{"string param", reflect.TypeOf((func(string) int)(nil))},
			{"string return", reflect.TypeOf((func(int) string)(nil))},
			{"struct param", reflect.TypeOf((func(myStruct) int)(nil))},
			{"struct return", reflect.TypeOf((func() myStruct)(nil))},
			{"slice param", reflect.TypeOf((func([]byte) int)(nil))},
			{"map param", reflect.TypeOf((func(map[string]int) int)(nil))},
			{"typed pointer param", reflect.TypeOf((func(*int) int)(nil))},
			{"named scalar param", reflect.TypeOf((func(myInt) int)(nil))},
			{"interface param", reflect.TypeOf((func(any) int)(nil))},
			{"non-leading context", reflect.TypeOf((func(int, context.Context) (int, error))(nil))},
			{"variadic func", reflect.TypeOf((func(...int) int)(nil))},
			{"two non-error returns", reflect.TypeOf((func() (int, int))(nil))},
			{"three returns", reflect.TypeOf((func() (int, int, error))(nil))},
			{"async without error", reflect.TypeOf((func(context.Context, int) int)(nil))},
			{"async void without error", reflect.TypeOf((func(context.Context))(nil))},
			{"double error return", reflect.TypeOf((func() (error, error))(nil))},
		}
		for _, tc := range badGoFuncs {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := validateGoFuncType(tc.typ); !errors.Is(err, ErrUnsupportedSignature) {
					t.Errorf("validateGoFuncType(%s) = %v, want ErrUnsupportedSignature", tc.name, err)
				}
			})
		}
	})

	t.Run("unsupported Swift sync signatures", func(t *testing.T) {
		okFn := reflect.TypeOf((func(int) int)(nil))
		badSwift := []struct {
			name      string
			mangled   string
			demangled string
			wantSub   string
		}{
			{"Swift.String param", "$s1M1fyS2SF", "M.f(Swift.String) -> Swift.Int", "Swift.String"},
			{"Swift.String return", "$s1M1fySSSiF", "M.f(Swift.Int) -> Swift.String", "Swift.String"},
			{"struct param", "$s1M1fySiAA5PointVF", "M.f(MyModule.Point) -> Swift.Int", "MyModule.Point"},
			{"optional Int", "$s1M1fySiSiSgF", "M.f(Swift.Int?) -> Swift.Int", "Swift.Int?"},
			{"Swift.Array", "$s1M1fySiSaySiGF", "M.f(Swift.Array<Swift.Int>) -> Swift.Int", "Swift.Array<Swift.Int>"},
			{"Void parameter", "$s1M1fySiytF", "M.f(()) -> Swift.Int", "tuple"},
			{"generic func", "$s1M1fyxxlF", "M.f<A>(A) -> A", "generic"},
			{"inout param", "$s1M1fyySizF", "M.f(inout Swift.Int) -> ()", "inout"},
			{"typed throws", "$s1M1fyS2iAA1EYKF", "M.f(Swift.Int) throws(M.E) -> Swift.Int", "typed throws"},
			{"instance method", "$s1M3BoxC1fyS2iF", "M.Box.f(Swift.Int) -> Swift.Int", "method"},
			{"curried method", "$s1M3BoxC1fyS2iF", "M.Box.f(M.Box) -> (Swift.Int) -> Swift.Int", "method"},
			{"closure param", "$s1M1fyS3iXEF", "M.f((Swift.Int) -> Swift.Int) -> Swift.Int", "closure"},
		}
		for _, tc := range badSwift {
			t.Run(tc.name, func(t *testing.T) {
				p := parseDemangledSymbol(tc.mangled, tc.demangled)
				_, err := matchAndLowerSyncForArch(p, okFn, "arm64")
				if !errors.Is(err, ErrUnsupportedSignature) {
					t.Fatalf("err = %v, want ErrUnsupportedSignature", err)
				}
				if !strings.Contains(err.Error(), tc.wantSub) {
					t.Errorf("err = %q, want substring %q", err.Error(), tc.wantSub)
				}
			})
		}
	})

	t.Run("stack spill overflow and async limits", func(t *testing.T) {
		// 73 Int args = 8 regs + 65*8 (520 bytes) > MaxStackBytes (512).
		params := make([]string, 73)
		goIn := make([]reflect.Type, 73)
		for i := range params {
			params[i] = "Swift.Int"
			goIn[i] = reflect.TypeOf(int(0))
		}
		dem := "M.huge(" + strings.Join(params, ", ") + ") -> Swift.Int"
		fnType := reflect.FuncOf(goIn, []reflect.Type{reflect.TypeOf(int(0))}, false)
		p := parseDemangledSymbol("$s1M4hugeyS2iF", dem)
		if _, err := matchAndLowerSyncForArch(p, fnType, "arm64"); !errors.Is(err, ErrUnsupportedSignature) {
			t.Errorf("73-int spill err = %v, want ErrUnsupportedSignature", err)
		}

		// 81 Bool args fits in MaxStackBytes (73 bytes) but exceeds swiftcall.MaxArguments (80).
		bParams := make([]string, 81)
		bGoIn := make([]reflect.Type, 81)
		for i := range bParams {
			bParams[i] = "Swift.Bool"
			bGoIn[i] = reflect.TypeOf(false)
		}
		bDem := "M.manyBools(" + strings.Join(bParams, ", ") + ") -> Swift.Bool"
		bFn := reflect.FuncOf(bGoIn, []reflect.Type{reflect.TypeOf(false)}, false)
		bp := parseDemangledSymbol("$s1M9manyBoolsyS2bF", bDem)
		if _, err := matchAndLowerSyncForArch(bp, bFn, "arm64"); !errors.Is(err, ErrUnsupportedSignature) {
			t.Errorf("81-bool err = %v, want ErrUnsupportedSignature", err)
		}

		// 9 async int args > swiftasync.MaxArgs (8).
		aParams := make([]string, 9)
		aGoIn := make([]reflect.Type, 10)
		aGoIn[0] = reflect.TypeFor[context.Context]()
		for i := range aParams {
			aParams[i] = "Swift.Int"
			aGoIn[i+1] = reflect.TypeOf(int(0))
		}
		aDem := "async function pointer to M.tooMany(" + strings.Join(aParams, ", ") + ") async -> Swift.Int"
		aFn := reflect.FuncOf(aGoIn, []reflect.Type{reflect.TypeOf(int(0)), reflect.TypeFor[error]()}, false)
		ap := parseDemangledSymbol("$s1M7tooManyyS2iYaFTu", aDem)
		if _, err := matchAndLowerAsyncForArch(ap, aFn, "arm64"); !errors.Is(err, ErrUnsupportedSignature) {
			t.Errorf("9-int async err = %v, want ErrUnsupportedSignature", err)
		}

		// Async void with float arg cannot be dispatched by swiftasync.CallVoid.
		fvDem := "async function pointer to M.floatVoid(Swift.Double) async -> ()"
		fvFn := reflect.TypeOf((func(context.Context, float64) error)(nil))
		fvp := parseDemangledSymbol("$s1M9floatVoidySdYaFTu", fvDem)
		if _, err := matchAndLowerAsyncForArch(fvp, fvFn, "arm64"); !errors.Is(err, ErrUnsupportedSignature) {
			t.Errorf("async float->void err = %v, want ErrUnsupportedSignature", err)
		}
	})
}

func FuzzParseDemangledSignature(f *testing.F) {
	seeds := []struct {
		mangled, demangled string
	}{
		{"$s8MyModule3addyS2i_SitF", "MyModule.add(Swift.Int, Swift.Int) -> Swift.Int"},
		{"_$s8MyModule6divide_2byS2i_SitKF", "MyModule.divide(_: Swift.Int, by: Swift.Int) throws -> Swift.Int"},
		{"$s8MyModule5fetch2idS2i_tYaKFTu", "async function pointer to MyModule.fetch(id: Swift.Int) async throws -> Swift.Int"},
		{"$s8MyModule5PointVMa", "type metadata accessor for MyModule.Point"},
		{"$s8MyModule8DrawableMp", "protocol descriptor for MyModule.Drawable"},
		{"$s8MyModule5PointVAA8DrawableAAWP", "protocol witness table for MyModule.Point : MyModule.Drawable in MyModule"},
		{"$s8MyModule11typedThrowsyS2iAA0A3ErrVYKF", "MyModule.typedThrows(Swift.Int) throws(MyModule.MyErr) -> Swift.Int"},
		{"$s8MyModule11genericFuncyxxlF", "MyModule.genericFunc<A>(A) -> A"},
		{"$s8MyModule11closureFuncyS3iXEF", "MyModule.closureFunc((Swift.Int) -> Swift.Int) -> Swift.Int"},
		{"$s8MyModule7ptrFuncySVSgSV_SvSgs13OpaquePointerVSgtF", "MyModule.ptrFunc(Swift.UnsafeRawPointer, Swift.UnsafeMutableRawPointer?, Swift.Optional<Swift.OpaquePointer>) -> Swift.UnsafeRawPointer?"},
		{"$s1M1fyS2iF", ""},
		{"$s1M1fyS2iF", "M.f(((("},
		{"$s1M1fyS2iF", "M.f<A<B>>>(->) throws((->)) -> ->"},
		{"$s1M1fyS2iF", "M.f(\x00) -> ()"},
		{"$s1M1fyS2iFTu", "async function pointer to "},
	}
	for _, s := range seeds {
		f.Add(s.mangled, s.demangled)
	}

	syncFn := reflect.TypeOf((func(int) int)(nil))
	asyncFn := reflect.TypeOf((func(context.Context, int) (int, error))(nil))

	f.Fuzz(func(t *testing.T, mangled, demangled string) {
		p := parseDemangledSymbol(mangled, demangled)
		// Lowering must never panic and must produce a valid Plan whenever it succeeds.
		if plan, err := matchAndLowerSyncForArch(p, syncFn, "arm64"); err == nil {
			if verr := plan.Validate(); verr != nil {
				t.Fatalf("lowered sync plan failed Validate: %v (mangled=%q demangled=%q)", verr, mangled, demangled)
			}
		}
		if aplan, err := matchAndLowerAsyncForArch(p, asyncFn, "arm64"); err == nil {
			if verr := aplan.Validate(); verr != nil {
				t.Fatalf("lowered async plan failed Validate: %v (mangled=%q demangled=%q)", verr, mangled, demangled)
			}
		}
	})
}
