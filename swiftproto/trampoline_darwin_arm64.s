//go:build darwin && arm64

#include "textflag.h"

// Slotted metadata accessors (256 slots, 8 bytes each).
//
// Swift calls a nominal type's metadata accessor with:
//   x0 = MetadataRequest
// and expects:
//   x0 = TypeMetadata*
//   x1 = MetadataState (0 = Complete)
//
// Each slot loads its slot index into R1 and branches to meta_common, which
// reads structMetaTable[slot] directly in __TEXT/__DATA without crossing into
// Go or touching callee-saved registers (R27 is saved in caller-saved R2).
#define META_SLOT(n) \
	MOVD $(n), R1; \
	B    meta_common

#define META_8(base) \
	META_SLOT(base+0); META_SLOT(base+1); META_SLOT(base+2); META_SLOT(base+3); \
	META_SLOT(base+4); META_SLOT(base+5); META_SLOT(base+6); META_SLOT(base+7)

#define META_64(base) \
	META_8(base+0);  META_8(base+8);  META_8(base+16); META_8(base+24); \
	META_8(base+32); META_8(base+40); META_8(base+48); META_8(base+56)

TEXT ·metadataSlots(SB), NOSPLIT|NOFRAME, $0
	META_64(0)
	META_64(64)
	META_64(128)
	META_64(192)
meta_common:
	MOVD R27, R2
	MOVD $·structMetaTable(SB), R3
	MOVD (R3)(R1<<3), R0
	MOVD ZR, R1
	MOVD R2, R27
	RET

// func metadataSlot0PC() uintptr
TEXT ·metadataSlot0PC(SB), NOSPLIT, $0-8
	MOVD $·metadataSlots(SB), R0
	MOVD R0, ret+0(FP)
	RET

// func metadataSlot1PC() uintptr
TEXT ·metadataSlot1PC(SB), NOSPLIT, $0-8
	MOVD $·metadataSlots(SB), R0
	ADD  $8, R0, R0
	MOVD R0, ret+0(FP)
	RET

// Slotted associated conformance accessors (256 slots, 8 bytes each).
//
// Swift calls an associated conformance access function with:
//   x0 = associated type metadata
//   x1 = Self metadata
//   x2 = Self protocol witness table
// and expects:
//   x0 = associated conformance witness table pointer
//
// When assocWitnessTable[slot] is non-zero, assoc_common returns it directly
// without crossing into Go. Otherwise it invokes assocConfCallback(slot, x0, x1, x2).
#define ASSOC_SLOT(n) \
	MOVD $(n), R9; \
	B    assoc_common

#define ASSOC_8(base) \
	ASSOC_SLOT(base+0); ASSOC_SLOT(base+1); ASSOC_SLOT(base+2); ASSOC_SLOT(base+3); \
	ASSOC_SLOT(base+4); ASSOC_SLOT(base+5); ASSOC_SLOT(base+6); ASSOC_SLOT(base+7)

#define ASSOC_64(base) \
	ASSOC_8(base+0);  ASSOC_8(base+8);  ASSOC_8(base+16); ASSOC_8(base+24); \
	ASSOC_8(base+32); ASSOC_8(base+40); ASSOC_8(base+48); ASSOC_8(base+56)

TEXT ·assocConfSlots(SB), NOSPLIT|NOFRAME, $0
	ASSOC_64(0)
	ASSOC_64(64)
	ASSOC_64(128)
	ASSOC_64(192)
assoc_common:
	MOVD R27, R10
	MOVD $·assocWitnessTable(SB), R11
	MOVD (R11)(R9<<3), R12
	CBZ  R12, assoc_dynamic
	MOVD R12, R0
	MOVD R10, R27
	RET
assoc_dynamic:
	MOVD.W R30, -32(RSP)
	MOVD   R10, 8(RSP)
	MOVD   R29, 16(RSP)
	MOVD   R2, R3
	MOVD   R1, R2
	MOVD   R0, R1
	MOVD   R9, R0
	MOVD   ·assocConfCallback(SB), R11
	BL     (R11)
	MOVD   16(RSP), R29
	MOVD   8(RSP), R27
	MOVD.P 32(RSP), R30
	RET

// func assocConfSlot0PC() uintptr
TEXT ·assocConfSlot0PC(SB), NOSPLIT, $0-8
	MOVD $·assocConfSlots(SB), R0
	MOVD R0, ret+0(FP)
	RET

// func assocConfSlot1PC() uintptr
TEXT ·assocConfSlot1PC(SB), NOSPLIT, $0-8
	MOVD $·assocConfSlots(SB), R0
	ADD  $8, R0, R0
	MOVD R0, ret+0(FP)
	RET

// Slotted method witness thunks (512 slots, 8 bytes each).
//
// Captures the full swiftcc register set into a 160-byte Frame on the Swift
// stack (at RSP+32 inside a 192-byte 16-byte-aligned stack frame), calls
// witnessCallback(&frame), and reloads x0..x7, d0..d7, and x21 on exit.
// Callee-saved R30, R27, R20, and R29 are preserved across the call.
#define WITNESS_SLOT(n) \
	MOVD $(n), R9; \
	B    witness_common

#define WITNESS_8(base) \
	WITNESS_SLOT(base+0); WITNESS_SLOT(base+1); WITNESS_SLOT(base+2); WITNESS_SLOT(base+3); \
	WITNESS_SLOT(base+4); WITNESS_SLOT(base+5); WITNESS_SLOT(base+6); WITNESS_SLOT(base+7)

#define WITNESS_64(base) \
	WITNESS_8(base+0);  WITNESS_8(base+8);  WITNESS_8(base+16); WITNESS_8(base+24); \
	WITNESS_8(base+32); WITNESS_8(base+40); WITNESS_8(base+48); WITNESS_8(base+56)

TEXT ·witnessSlots(SB), NOSPLIT|NOFRAME, $0
	WITNESS_64(0)
	WITNESS_64(64)
	WITNESS_64(128)
	WITNESS_64(192)
	WITNESS_64(256)
	WITNESS_64(320)
	WITNESS_64(384)
	WITNESS_64(448)
witness_common:
	MOVD.W R30, -192(RSP)
	MOVD   R27, 8(RSP)
	MOVD   R20, 16(RSP)
	MOVD   R29, 24(RSP)
	MOVD   R0, 32(RSP)
	MOVD   R1, 40(RSP)
	MOVD   R2, 48(RSP)
	MOVD   R3, 56(RSP)
	MOVD   R4, 64(RSP)
	MOVD   R5, 72(RSP)
	MOVD   R6, 80(RSP)
	MOVD   R7, 88(RSP)
	MOVD   R8, 96(RSP)
	MOVD   R20, 104(RSP)
	FMOVD  F0, 112(RSP)
	FMOVD  F1, 120(RSP)
	FMOVD  F2, 128(RSP)
	FMOVD  F3, 136(RSP)
	FMOVD  F4, 144(RSP)
	FMOVD  F5, 152(RSP)
	FMOVD  F6, 160(RSP)
	FMOVD  F7, 168(RSP)
	MOVD   R21, 176(RSP)
	MOVD   R9, 184(RSP)
	ADD    $32, RSP, R0
	MOVD   ·witnessCallback(SB), R9
	BL     (R9)
	MOVD   32(RSP), R0
	MOVD   40(RSP), R1
	MOVD   48(RSP), R2
	MOVD   56(RSP), R3
	MOVD   64(RSP), R4
	MOVD   72(RSP), R5
	MOVD   80(RSP), R6
	MOVD   88(RSP), R7
	FMOVD  112(RSP), F0
	FMOVD  120(RSP), F1
	FMOVD  128(RSP), F2
	FMOVD  136(RSP), F3
	FMOVD  144(RSP), F4
	FMOVD  152(RSP), F5
	FMOVD  160(RSP), F6
	FMOVD  168(RSP), F7
	MOVD   176(RSP), R21
	MOVD   24(RSP), R29
	MOVD   16(RSP), R20
	MOVD   8(RSP), R27
	MOVD.P 192(RSP), R30
	RET

// func witnessSlot0PC() uintptr
TEXT ·witnessSlot0PC(SB), NOSPLIT, $0-8
	MOVD $·witnessSlots(SB), R0
	MOVD R0, ret+0(FP)
	RET

// func witnessSlot1PC() uintptr
TEXT ·witnessSlot1PC(SB), NOSPLIT, $0-8
	MOVD $·witnessSlots(SB), R0
	ADD  $8, R0, R0
	MOVD R0, ret+0(FP)
	RET

// VWT single-payload enum tag tail-calls into libswiftCore's canonical
// implementations with get/storeExtraInhabitantTag = nil (our synthesized
// structs declare ExtraInhabitantCount = 0).

// vwtGetEnumTagSinglePayload(x0=value, x1=emptyCases, x2=self) -> x0=tag
TEXT ·vwtGetEnumTagSinglePayload(SB), NOSPLIT|NOFRAME, $0
	MOVD R27, R9
	MOVD ·swiftGetEnumTagGenericAddr(SB), R10
	MOVD R9, R27
	MOVD ZR, R3
	JMP  (R10)

// func vwtGetEnumTagSinglePayloadPC() uintptr
TEXT ·vwtGetEnumTagSinglePayloadPC(SB), NOSPLIT, $0-8
	MOVD $·vwtGetEnumTagSinglePayload(SB), R0
	MOVD R0, ret+0(FP)
	RET

// vwtStoreEnumTagSinglePayload(x0=value, x1=whichCase, x2=emptyCases, x3=self)
TEXT ·vwtStoreEnumTagSinglePayload(SB), NOSPLIT|NOFRAME, $0
	MOVD R27, R9
	MOVD ·swiftStoreEnumTagGenericAddr(SB), R10
	MOVD R9, R27
	MOVD ZR, R4
	JMP  (R10)

// func vwtStoreEnumTagSinglePayloadPC() uintptr
TEXT ·vwtStoreEnumTagSinglePayloadPC(SB), NOSPLIT, $0-8
	MOVD $·vwtStoreEnumTagSinglePayload(SB), R0
	MOVD R0, ret+0(FP)
	RET

// Raw memory accessors safe for both Swift/C memory and pinned Go buffers
// under -race / -d=checkptr.

// func rawCopy(dst, src, n uintptr)
TEXT ·rawCopy(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD n+16(FP), R2
	B    ·rawCopyBody(SB)

// func rawCopyToGo(dst unsafe.Pointer, src, n uintptr)
TEXT ·rawCopyToGo(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD n+16(FP), R2
	B    ·rawCopyBody(SB)

// func rawCopyFromGo(dst uintptr, src unsafe.Pointer, n uintptr)
TEXT ·rawCopyFromGo(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD n+16(FP), R2
	B    ·rawCopyBody(SB)

TEXT ·rawCopyBody(SB), NOSPLIT|NOFRAME, $0
	CBZ  R2, raw_copy_done
	CMP  R0, R1
	BEQ  raw_copy_done
	BHI  raw_copy_fwd
	ADD  R2, R0, R0
	ADD  R2, R1, R1
raw_copy_bwd:
	MOVBU.W -1(R1), R3
	MOVB.W  R3, -1(R0)
	SUBS    $1, R2, R2
	BNE     raw_copy_bwd
	RET
raw_copy_fwd:
	MOVBU.P 1(R1), R3
	MOVB.P  R3, 1(R0)
	SUBS    $1, R2, R2
	BNE     raw_copy_fwd
raw_copy_done:
	RET

// func rawLoad32(addr uintptr) uint32
TEXT ·rawLoad32(SB), NOSPLIT, $0-12
	MOVD  addr+0(FP), R0
	MOVWU (R0), R1
	MOVW  R1, ret+8(FP)
	RET

// func rawLoad64(addr uintptr) uint64
TEXT ·rawLoad64(SB), NOSPLIT, $0-16
	MOVD addr+0(FP), R0
	MOVD (R0), R1
	MOVD R1, ret+8(FP)
	RET

// func rawStore64(addr uintptr, v uint64)
TEXT ·rawStore64(SB), NOSPLIT, $0-16
	MOVD addr+0(FP), R0
	MOVD v+8(FP), R1
	MOVD R1, (R0)
	RET
