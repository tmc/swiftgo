//go:build darwin && arm64 && swiftuioracle

#include "textflag.h"

// synthBodyWitnessIndirect / synthBodyWitnessDirect are the View.body witness for
// the retroactively registered conformance (docs/specs/synthetic-body-
// 2026-08-23.md).
//
// Design note (dated): the first draft called ObservationRegistrar.access
// directly. That symbol has NO runtime export — the swiftinterface declares
// it, but Observation inlines it into callers (willSet/didSet DO export;
// access does not resolve under identical construction). Replacement: call
// the model's own compiler-generated getter
// ($s13bridge_oracle19SUIObservationModelC5valueSivg). The macro-generated
// accessor contains the same inline instrumentation, so evaluation-time
// tracking registers the dependency against the ORIGINAL keypath — which the
// stability study proved is matched by full-payload clones.
//
// x20 arrives holding the witness Self — the model instance itself, which is
// exactly the getter's self. Nothing needs re-arming; call and return.
//
// Returns the prepared body value: a retained *Box<AnyView> pointer in x0
// (body type AnyView; one word). Indirect variant also stores it at (x8).

TEXT ·synthBodyWitnessIndirect(SB), NOSPLIT, $16
	MOVD R30, 8(RSP)
	MOVD ·synthGetterAddr(SB), R27
	BL (R27)
	MOVD 8(RSP), R30
	MOVD ·synthBodyValue(SB), R0
	MOVD R0, (R8)
	RET

TEXT ·synthBodyWitnessDirect(SB), NOSPLIT, $16
	MOVD R30, 8(RSP)
	MOVD ·synthGetterAddr(SB), R27
	BL (R27)
	MOVD 8(RSP), R30
	MOVD ·synthBodyValue(SB), R0
	RET
