#include "textflag.h"

#define T36_STATIC_IMAGE t36StaticImage<>

// t36StaticImage is one position-independent Swift ABI scene. Relative
// pointers are emitted as link-time constants because every target is inside
// this object. Absolute words carry ordinary Go relocations; dyld rebases them
// with the executable under ASLR.
//
// The symbol is object-local (<>). Two packages may carry the same spelling
// without presenting a process-global symbol for another image to collide with.
GLOBL T36_STATIC_IMAGE(SB), NOPTR|RODATA, $280

// ProtocolConformanceRecord: descriptor - record = 8.
DATA T36_STATIC_IMAGE+0(SB)/4, $8
DATA T36_STATIC_IMAGE+4(SB)/4, $0

// ProtocolConformanceDescriptor.
// Protocol: 92 - 8 = 84. TypeRef: 64 - 12 = 52.
// WitnessTablePattern: 24 - 16 = 8. Flags select DirectTypeDescriptor.
DATA T36_STATIC_IMAGE+8(SB)/4, $84
DATA T36_STATIC_IMAGE+12(SB)/4, $52
DATA T36_STATIC_IMAGE+16(SB)/4, $8
DATA T36_STATIC_IMAGE+20(SB)/4, $0

// Witness table. Word zero points back to the conformance descriptor.
DATA T36_STATIC_IMAGE+24(SB)/8, $T36_STATIC_IMAGE+8(SB)
DATA T36_STATIC_IMAGE+32(SB)/8, $t36StaticWitness<>(SB)
DATA T36_STATIC_IMAGE+40(SB)/8, $t36StaticAdjacentWitness<>(SB)

// Module context descriptor. Name: 132 - 56 = 76.
DATA T36_STATIC_IMAGE+48(SB)/4, $0x40
DATA T36_STATIC_IMAGE+52(SB)/4, $0
DATA T36_STATIC_IMAGE+56(SB)/4, $76
DATA T36_STATIC_IMAGE+60(SB)/4, $0

// Struct context descriptor. Parent: 48 - 68 = -20. Name: 141 - 72 = 69.
DATA T36_STATIC_IMAGE+64(SB)/4, $0x51
DATA T36_STATIC_IMAGE+68(SB)/4, $-20
DATA T36_STATIC_IMAGE+72(SB)/4, $69
DATA T36_STATIC_IMAGE+76(SB)/4, $0
DATA T36_STATIC_IMAGE+80(SB)/4, $0
DATA T36_STATIC_IMAGE+84(SB)/4, $1
DATA T36_STATIC_IMAGE+88(SB)/4, $0

// Protocol context descriptor with two instance-method requirements.
// Name: 153 - 100 = 53. Both default implementations are nil.
DATA T36_STATIC_IMAGE+92(SB)/4, $0x43
DATA T36_STATIC_IMAGE+96(SB)/4, $0
DATA T36_STATIC_IMAGE+100(SB)/4, $53
DATA T36_STATIC_IMAGE+104(SB)/4, $0
DATA T36_STATIC_IMAGE+108(SB)/4, $2
DATA T36_STATIC_IMAGE+112(SB)/4, $0
DATA T36_STATIC_IMAGE+116(SB)/4, $0x11
DATA T36_STATIC_IMAGE+120(SB)/4, $0
DATA T36_STATIC_IMAGE+124(SB)/4, $0x11
DATA T36_STATIC_IMAGE+128(SB)/4, $0

// NUL-terminated names: GoStatic, StaticValue, StaticProtocol.
DATA T36_STATIC_IMAGE+132(SB)/8, $"GoStatic"
DATA T36_STATIC_IMAGE+140(SB)/1, $0
DATA T36_STATIC_IMAGE+141(SB)/8, $"StaticVa"
DATA T36_STATIC_IMAGE+149(SB)/4, $0x0065756c
DATA T36_STATIC_IMAGE+153(SB)/8, $"StaticPr"
DATA T36_STATIC_IMAGE+161(SB)/4, $0x636f746f
DATA T36_STATIC_IMAGE+165(SB)/2, $0x6c6f
DATA T36_STATIC_IMAGE+167(SB)/1, $0

// Value witness table for a trivial, inline, bitwise-takable Int-sized value.
DATA T36_STATIC_IMAGE+168(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+176(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+184(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+192(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+200(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+208(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+216(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+224(SB)/8, $t36StaticVWTNoop<>(SB)
DATA T36_STATIC_IMAGE+232(SB)/8, $8
DATA T36_STATIC_IMAGE+240(SB)/8, $8
DATA T36_STATIC_IMAGE+248(SB)/4, $7
DATA T36_STATIC_IMAGE+252(SB)/4, $0

// The value-witness pointer precedes metadata. Metadata holds Struct kind and
// an absolute pointer to the statically emitted type descriptor.
DATA T36_STATIC_IMAGE+256(SB)/8, $T36_STATIC_IMAGE+168(SB)
DATA T36_STATIC_IMAGE+264(SB)/8, $0x200
DATA T36_STATIC_IMAGE+272(SB)/8, $T36_STATIC_IMAGE+64(SB)

// t36StaticWitness is requirement zero. Swift supplies self in x20; choosing
// self at run time makes a constant answer insufficient.
TEXT t36StaticWitness<>(SB), NOSPLIT|NOFRAME, $0
	MOVD (R20), R0
	ADD $36, R0
	RET

// t36StaticAdjacentWitness is the in-bounds negative twin for table indexing.
TEXT t36StaticAdjacentWitness<>(SB), NOSPLIT|NOFRAME, $0
	MOVD $0x36363636, R0
	RET

// t36StaticVWTNoop is present in all eight required value-witness slots. The
// conformance lookup and witness dispatch do not call a value witness; the
// relocation test still requires every slot to name this image's text.
TEXT t36StaticVWTNoop<>(SB), NOSPLIT|NOFRAME, $0
	MOVD $0, R0
	RET

TEXT ·t36StaticRecordAddr(SB), NOSPLIT|NOFRAME, $0-8
	MOVD $T36_STATIC_IMAGE(SB), R0
	MOVD R0, ret+0(FP)
	RET
