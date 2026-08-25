# T-DYLIB stage-0 — hand-authored __swift5_protocols discovery (2026-08-24)

Re-scoped assignment from instruments (TASKS.md tick 12): purpose-built user
dylib carrying a STATIC `__swift5_protocols` section whose record references
the EXPORTED `$s7SwiftUI4ViewMp` descriptor; success = runtime discovery of
the synthetic conformance for a user type. REQUIRED: preregistration with
negative control before build. Worktree `/Users/tmc/tmp/swiftgo-fleet6-pathc`,
based on `52b8e6b`.

## Relabel accepted

"dyld REBINDS static entries" is HYPOTHESIS-with-strong-precedent (every
`extension Foo: View` app ships such an entry at arbitrary ASLR distances).
The adversary's framing is adopted: this slice is STAGE-0, empirical either
way — success validates the route; failure + slot-byte dump names the true
mechanism permanently. Speculation ends here.

## What is built

One Swift+asm dylib (`t43synth`), built per-run into a temp dir:

- Swift side: `public final class T43Synth` (user type; compiler emits its
  nominal descriptor symbol `_$s9t42synth8T43SynthCMn`) + exported metatype
  accessor `T43SynthMeta`.
- Hand-authored `__TEXT,__swift5_protocols` section containing TWO records,
  each: record(rel32→desc), descriptor(protocol rel32, TypeRef rel32→
  `$s9t42synth8T43SynthCMn`, table rel32, flags kind=DirectTypeDescriptor),
  table(desc-word + 6 poisoned requirement slots — View requirements=6,
  measured tick-12 era):

| record | protocol field | expected cache key |
| --- | --- | --- |
| POSITIVE | `$s7SwiftUI4ViewMp` (shared cache, ~4 GB away) | (T43Synth, View) |
| NEGATIVE | `$sSlMp` CustomStringConvertible (shared cache) | (T43Synth, CustomStringConvertible) |

Both protocol fields are EXTERNAL references into the shared cache — their
static-link behavior is precisely the mechanism under test (linker error =
named refusal data; silent local binding = discovery miss with slot dump;
load-time bind = route validated).

## Predictions, fixed before running

**P-ABSENCE**: before the dylib loads, `swift_conformsToProtocol(T43SynthMeta,
ViewProto)` returns 0. [absence control — the lookup is not vacuously
positive]

**P-POSITIVE** (THE experiment): after dlopen, the same lookup returns the
dyld-bound record — non-zero, and equal to our positive table address.
Success = the §9 scratch-record geometry blocker is ESCAPED at load time for
static sections. Falsifier: lookup stays 0, or returns a DIFFERENT address
(runtime copied/rehoused the record — report the difference, route still
validated for discovery purposes with the caveat recorded).

**P-NEGATIVE**: `swift_conformsToProtocol(T43SynthMeta, CustomStringProto)`
returns the NEGATIVE record's table (≠ positive table) — proving records are
keyed by their OWN protocol field, i.e., the positive hit is discriminated,
not accidental. Falsifier: returns the POSITIVE table (key collision ⇒
mechanism different than modeled ⇒ investigate before any downstream use).

**P-TEARDOWN-N/A**: dlclose lifecycle untested this stage (declared).

## Outcome buckets (distinct observables)

| bucket | observable |
| --- | --- |
| DISCOVERED | lookup(View)==positive table AND lookup(CustomString)==negative table, both non-zero, addresses differ |
| MISSED | lookup(View)==0 after load (with P-ABSENCE having been 0 pre-load) |
| KEY-COLLISION | lookup(View)==lookup(CustomString) (both non-zero) |
| TRAP/HARNESS-FAIL | crash, linker refusal, or control violation — stderr signature retained |

## Lane

Build is untagged. The RUN loads SwiftUI frameworks headless (no NSApp window
opened — discovery only), follows probe-package convention → tagged, so the
canonical claim-lane.sh/release-lane.sh pair is used with live pid.
