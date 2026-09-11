//go:build darwin && arm64

#include "textflag.h"

#define STATIC_IMAGE staticImage<>

// staticImage is one position-independent Swift ABI scene. Relative
// pointers are emitted as link-time constants because every target is inside
// this object. Absolute words carry ordinary Go relocations; dyld rebases them
// with the executable under ASLR.
//
// The symbol is object-local (<>). Two packages may carry the same spelling
// without presenting a process-global symbol for another image to collide with.
GLOBL STATIC_IMAGE(SB), NOPTR|RODATA, $280

// ProtocolConformanceRecord: descriptor - record = 8.
DATA STATIC_IMAGE+0(SB)/4, $8
DATA STATIC_IMAGE+4(SB)/4, $0

// ProtocolConformanceDescriptor.
// Protocol: 92 - 8 = 84. TypeRef: 64 - 12 = 52.
// WitnessTablePattern: 24 - 16 = 8. Flags select DirectTypeDescriptor.
DATA STATIC_IMAGE+8(SB)/4, $84
DATA STATIC_IMAGE+12(SB)/4, $52
DATA STATIC_IMAGE+16(SB)/4, $8
DATA STATIC_IMAGE+20(SB)/4, $0

// Witness table. Word zero points back to the conformance descriptor.
DATA STATIC_IMAGE+24(SB)/8, $STATIC_IMAGE+8(SB)
DATA STATIC_IMAGE+32(SB)/8, $staticWitness<>(SB)
DATA STATIC_IMAGE+40(SB)/8, $staticAdjacentWitness<>(SB)

// Module context descriptor. Name: 132 - 56 = 76.
DATA STATIC_IMAGE+48(SB)/4, $0x40
DATA STATIC_IMAGE+52(SB)/4, $0
DATA STATIC_IMAGE+56(SB)/4, $76
DATA STATIC_IMAGE+60(SB)/4, $0

// Struct context descriptor. Parent: 48 - 68 = -20. Name: 141 - 72 = 69.
DATA STATIC_IMAGE+64(SB)/4, $0x51
DATA STATIC_IMAGE+68(SB)/4, $-20
DATA STATIC_IMAGE+72(SB)/4, $69
DATA STATIC_IMAGE+76(SB)/4, $0
DATA STATIC_IMAGE+80(SB)/4, $0
DATA STATIC_IMAGE+84(SB)/4, $1
DATA STATIC_IMAGE+88(SB)/4, $0

// Protocol context descriptor with two instance-method requirements.
// Name: 153 - 100 = 53. Both default implementations are nil.
DATA STATIC_IMAGE+92(SB)/4, $0x43
DATA STATIC_IMAGE+96(SB)/4, $0
DATA STATIC_IMAGE+100(SB)/4, $53
DATA STATIC_IMAGE+104(SB)/4, $0
DATA STATIC_IMAGE+108(SB)/4, $2
DATA STATIC_IMAGE+112(SB)/4, $0
DATA STATIC_IMAGE+116(SB)/4, $0x11
DATA STATIC_IMAGE+120(SB)/4, $0
DATA STATIC_IMAGE+124(SB)/4, $0x11
DATA STATIC_IMAGE+128(SB)/4, $0

// NUL-terminated names: GoStatic, StaticValue, StaticProtocol.
DATA STATIC_IMAGE+132(SB)/8, $"GoStatic"
DATA STATIC_IMAGE+140(SB)/1, $0
DATA STATIC_IMAGE+141(SB)/8, $"StaticVa"
DATA STATIC_IMAGE+149(SB)/4, $0x0065756c
DATA STATIC_IMAGE+153(SB)/8, $"StaticPr"
DATA STATIC_IMAGE+161(SB)/4, $0x636f746f
DATA STATIC_IMAGE+165(SB)/2, $0x6c6f
DATA STATIC_IMAGE+167(SB)/1, $0

// Value witness table for a trivial, inline, bitwise-takable Int-sized value.
DATA STATIC_IMAGE+168(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+176(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+184(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+192(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+200(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+208(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+216(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+224(SB)/8, $staticVWTNoop<>(SB)
DATA STATIC_IMAGE+232(SB)/8, $8
DATA STATIC_IMAGE+240(SB)/8, $8
DATA STATIC_IMAGE+248(SB)/4, $7
DATA STATIC_IMAGE+252(SB)/4, $0

// The value-witness pointer precedes metadata. Metadata holds Struct kind and
// an absolute pointer to the statically emitted type descriptor.
DATA STATIC_IMAGE+256(SB)/8, $STATIC_IMAGE+168(SB)
DATA STATIC_IMAGE+264(SB)/8, $0x200
DATA STATIC_IMAGE+272(SB)/8, $STATIC_IMAGE+64(SB)

// staticWitness is requirement zero. Swift supplies self in x20; choosing
// self at run time makes a constant answer insufficient.
TEXT staticWitness<>(SB), NOSPLIT|NOFRAME, $0
	MOVD (R20), R0
	ADD $36, R0
	RET

// staticAdjacentWitness is the in-bounds negative twin for table indexing.
TEXT staticAdjacentWitness<>(SB), NOSPLIT|NOFRAME, $0
	MOVD $0x36363636, R0
	RET

// staticVWTNoop is present in all eight required value-witness slots. The
// conformance lookup and witness dispatch do not call a value witness; the
// relocation test still requires every slot to name this image's text.
TEXT staticVWTNoop<>(SB), NOSPLIT|NOFRAME, $0
	MOVD $0, R0
	RET

TEXT ·staticRecordAddr(SB), NOSPLIT|NOFRAME, $0-8
	MOVD $STATIC_IMAGE(SB), R0
	MOVD R0, ret+0(FP)
	RET
