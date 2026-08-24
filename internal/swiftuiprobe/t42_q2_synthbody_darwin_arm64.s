#include "textflag.h"

// t42BodyWitnessIndirect / t42BodyWitnessDirect are the View.body witness for
// the retroactively registered conformance (docs/specs/synthetic-body-
// 2026-08-23.md).
//
// Both do the same three things in order:
//  1. call ObservationRegistrar.access(model, keyPathClone) — with witness=0,
//     per the stability-proven M0 result — so the enclosing SwiftUI
//     observation tracking records the dependency while the body evaluates;
//  2. restore the incoming x20/x30;
//  3. return the prepared body value: a retained *Box<AnyView> pointer that
//     travels in x0 (the body type is AnyView; its value is one word).
//
// The model reference lives behind a PINNED SLOT (one word holding the model
// address), because access() takes the object by reference. The keypath is
// the FULL-PAYLOAD CLONE — never a poison-style rewrite (carry-in constraint).
//
// Registers this frame saves and restores: x20 (incoming witness context),
// x30 (LR). Everything else is caller-saved in the Swift witness convention
// as far as this probe relies on it; a violation there would surface as a
// trap downstream and is recorded, not assumed away.

TEXT ·t42BodyWitnessIndirect(SB), NOSPLIT, $32
	MOVD R30, 16(RSP)
	MOVD R20, 24(RSP)
	MOVD ·t42RegistrarPtr(SB), R27
	MOVD R27, R20
	MOVD ·t42ModelSlot(SB), R0
	MOVD ·t42KpClone(SB), R1
	MOVD $0, R2
	MOVD ·t42AccessAddr(SB), R27
	BL (R27)
	MOVD 24(RSP), R20
	MOVD 16(RSP), R30
	MOVD ·t42BodyValue(SB), R0
	MOVD R0, (R8)
	RET

TEXT ·t42BodyWitnessDirect(SB), NOSPLIT, $32
	MOVD R30, 16(RSP)
	MOVD R20, 24(RSP)
	MOVD ·t42RegistrarPtr(SB), R27
	MOVD R27, R20
	MOVD ·t42ModelSlot(SB), R0
	MOVD ·t42KpClone(SB), R1
	MOVD $0, R2
	MOVD ·t42AccessAddr(SB), R27
	BL (R27)
	MOVD 24(RSP), R20
	MOVD 16(RSP), R30
	MOVD ·t42BodyValue(SB), R0
	RET
