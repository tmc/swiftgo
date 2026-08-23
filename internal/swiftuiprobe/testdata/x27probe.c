// x27probe witnesses whether a callee preserves x27 across a call, from the
// side that actually matters.
//
// Go cannot ask this question. Go's arm64 assembler reserves R27 as REGTMP
// (cmd/internal/obj/arm64: REGTMP = REG_R27), so Go compiler-generated code
// never holds a live value in x27 across a call and no amount of register
// pressure in a Go caller will ever notice it being destroyed. The callers of
// these trampolines are Swift, which is AAPCS64, where x27 is callee-saved and
// may hold a live value. This file is that caller.
//
// Built as a dylib by the test and called through purego. Compile with -O2:
// the register asm below pins the sentinel to x27 by construction, and the
// test objdumps this function to confirm x27 is written before the blr and
// read after it rather than trusting that.

// x27probe_call puts sentinel in x27, calls fn, and returns x27 as the callee
// left it. A callee that honours AAPCS64 returns sentinel unchanged.
//
// x8 and x20 are set because the trampolines under test read them: x8 is the
// indirect result register and x20 the Swift closure context. They are passed
// so the callee sees a plausible call rather than whatever happened to be in
// those registers.
long x27probe_call(void *fn, long sentinel, long x8v, long x20v) {
	register long v asm("x27") = sentinel;
	register void *f asm("x16") = fn;
	register long r8 asm("x8") = x8v;
	register long r20 asm("x20") = x20v;
	asm volatile(
		"blr %[fn]"
		: "+r"(v)
		: [fn] "r"(f), "r"(r8), "r"(r20)
		: "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7",
		  "x9", "x10", "x11", "x12", "x13", "x14", "x15", "x17",
		  "x30", "memory", "cc");
	return v;
}

// x27probe_noop is the control: a callee that provably does not touch x27.
// If the probe reports the sentinel destroyed here, the probe is broken and
// says nothing about the trampolines.
void x27probe_noop(void) {}
