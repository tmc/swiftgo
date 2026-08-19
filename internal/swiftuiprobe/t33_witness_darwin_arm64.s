#include "textflag.h"

// The witness_method convention delivers self in the self register, x20, and
// passes the Self metadata and the Self witness table as trailing arguments
// after the formal ones. A callback purego made is an ordinary C function and
// cannot see x20 at all, so each trampoline below moves the registers a
// witness arrives in into the ones a C function reads.
//
// Neither stanza touches a callee-saved register. `MOVD $·sym(SB), R16`
// assembles to ADRP/ADD through R16 itself rather than through R27, which the
// Go assembler uses as its temporary elsewhere; a trampoline that clobbered
// R27 would hand its Swift caller a corrupted callee-saved register. The
// disassembly is asserted, not assumed: see TestT33TrampolineRegisterUse.

// t33NullaryWitnessTramp is the witness for a nullary requirement returning
// Int. It arrives with x0 = Self metadata, x1 = Self witness table and
// x20 = self, and calls t33GoNullaryCb(self, metadata, table).
TEXT ·t33NullaryWitnessTramp(SB), NOSPLIT|NOFRAME, $0
	MOVD	R1, R2
	MOVD	R0, R1
	MOVD	R20, R0
	MOVD	$·t33GoNullaryCb(SB), R16
	MOVD	(R16), R16
	JMP	(R16)

// t33PoisonWitnessTramp fills every slot no test means to have called. It
// reads no argument, because a requirement of any shape may land here and the
// point is only that it was reached.
TEXT ·t33PoisonWitnessTramp(SB), NOSPLIT|NOFRAME, $0
	MOVD	$·t33GoPoisonCb(SB), R16
	MOVD	(R16), R16
	JMP	(R16)
