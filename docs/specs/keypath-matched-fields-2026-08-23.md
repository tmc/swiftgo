# Matched-field localization — what does keypath notification actually match? (2026-08-23)

Continuation of `docs/specs/q2-registrar-route-2026-08-23.md`, assigned by
coordinator 2C996480 as the higher-value half of what remains: converting the
named open boundary ("precise matched-field set unmeasured") into a measured
one. Worktree `/Users/tmc/tmp/swiftgo-fleet6-pathc`, detached at `9d09a4f`
(the merged chain; no new base drift).

## Established coming in [READ: registrar record, Results section]

The notification clone recipe is proved: `swift_allocObject` with the compiled
keypath's metadata word, payload words 2..7 copied. Full-payload clone
UPDATES; word 3 low half (encoded offset) and high half corrupted → still
updates; empty payload (words 2..7 zero) → does NOT update.

So identity lives in the payload but not in the word-3 halves. M1a dump on
this host:

```text
word2 = 0x0
word3 = 0xA0000020   (low16 0x20 = valueOffset<<1 — not matched)
word4 = 0x02400000
word5..7 = 0x1530..., 0x1531..., 0x1531...  (absolute pointers into images)
```

Words 5..7 are the only pointer-like payload words. Prime suspects for the
identity carriers.

## Preregistration (written BEFORE code or run)

Variants over the proved clone recipe — each child identical to the passing
`clone` variant except one modification:

| variant | modification |
| --- | --- |
| z4 | zero word 4 |
| z5 | zero word 5 |
| z6 | zero word 6 |
| z7 | zero word 7 |
| ptronly | copy words 4..7; zero words 2..3 |
| lowonly | copy words 2..3; zero words 4..7 |
| metaswap | metadata word from a DIFFERENT class's keypath (`SUIIntSelfKeyPath` word 0), full payload copied |

Predictions:

**P-A** — at least ONE of z5/z6/z7 stops updating. Reason: the pointer words
are the only candidates left for carrying type/property identity.
Falsifier: all three single-zero clones still update ⇒ identity is redundant
across them, or carried in word 4 / the metadata instantiation ⇒ boundary
moves again, named accordingly.

**P-B** — ptronly updates AND lowonly does not. This is P-A restated as a
half-split. Falsifier pair: ptronly fails ⇒ something in words 2..3 is needed
after all (contradicting the w3-half result — would mean an interaction, e.g.
a length/flags word); lowonly updates ⇒ pointers are decorative and identity
is object-level via the metadata word ⇒ metaswap becomes the decisive arm.

**P-C (metaswap)** — stops updating: the KeyPath generic instantiation in the
metadata word participates in matching. Falsifier: still updates ⇒ the
notified "keypath" is effectively an opaque token keyed by OBJECT alone on
this SDK — which would itself be a major simplification for §9 (any heap
object with the right metadata word notifies), and would need an explicit
cross-object control before anyone builds on it.

Redundancy note: if single-zero arms all pass but ptronly passes and lowonly
fails, the next iteration is pairwise zeroing of 5..7 — declared now so it
does not look like scope creep.

**Teeth:** suppress runs again as regression control (must stay red-capable,
i.e. render must stay put).

## Machine discipline

Tagged, windows open, one batched parent run plus any single-child follow-ups
inside the same granted slot. PASS counts by name. `SWIFTUI_ORACLE_BRIDGE_PATH`
required (fleet-brief CORRECTION 2).

---

## Results (appended 2026-08-23 after the runs; preregistration above unchanged
## from commit 86ce7c9, sha256
## 10b8a9847c40e7f177d503bcc54541107f3e578b801db183578a8d9bde487c61)

Table (each variant one child run over the proved clone recipe; `active` =
persistent render updated, `red` = render correctly stayed put, TRAP = child
died inside Swift at `UnsafeRawBufferPointer with negative count`):

| variant | modification | outcome |
| --- | --- | --- |
| clone | full payload copy | active |
| z4 | zero word 4 | **TRAP** |
| z5 | zero word 5 | red (clean miss) |
| z6 | zero word 6 | active |
| z7 | zero word 7 | active |
| ptronly | copy words 4..7 only | **TRAP** |
| lowonly | copy words 2..3 only | red (clean miss) |
| metaswap | metadata word from another class's keypath | red (clean miss) |
| suppress | no notification | red |

[PROVED: `TestQ2RLocalization` parent plus single-child runs after it aborted
at z4; completeness guard verified 9 rows reported across the two invocations;
PASS-count assertion `grep -Ec '^--- PASS: (TestQ2ROracle|TestQ2RTeeth|
TestQ2RLocalization)' == 3` met on the final consolidated run.]

### Predictions

- **P-A HELD**: z5 is a clean miss — word 5's pointer carries identity. Words
  6 and 7 do not (z6/z7 update); they are redundant or decorative for matching.
- **P-B REFUTED as stated, mechanism identified**: lowonly stayed as predicted,
  but ptronly did NOT update — it TRAPPED. Words 2..3 are not dead weight: a
  payload without them breaks the runtime's component traversal itself
  (negative-count fatal). So words 2..3 are traversal structure, and the trap
  is not an identity result.
- **P-C HELD**: metaswap is a clean miss — the KeyPath generic instantiation
  in the metadata word participates in matching. An emitted keypath must carry
  the RIGHT class's metadata; arbitrary tokens do not work.

### Correction to the registrar record's M3 interpretation

The q2-registrar-route record says word 3's halves are "not what matching
reads" (poison/poisondisc moved-anyway). Downgraded TODAY: in this slice's
runs, poison and poisondisc-style corruption TRAPPED inside Swift traversal
(`negative count`) instead of surviving, i.e. those bits are traversal inputs
and their behavior is NOT a stable clean-miss. The one earlier survive is now
best read as luck, not semantics. Corrected statement of the boundary:

- Clean misses (different key, no invalidation): wrong metadata word, missing
  word-5 pointer, missing components entirely.
- Traps (traversal broken, matching undefined): zeroed word 4, zeroed words
  2..3, corrupted word 3 encodings observed so far.
- No observed state where content DIFFERS from the original and notification
  still fires. All surviving variants were byte-equal in every matched region.

### What this measures for §9

A runtime-emitted keypath CAN drive Go-orchestrated invalidation, but it must
carry: the right KeyPath generic instantiation (metadata word), a valid
component structure (words 2..4 as traversal input), and the identity pointer
at word 5. Words 6..7 are unmatched on this SDK. Emission therefore requires
access to compiled type/metadata references — it is assembly of real
references into a fresh object, not fabrication from nothing. That is exactly
the shape §9's "runtime-emitted conformances" would need to reuse.

Unmeasured: which of words 5..7 is the load-bearing pointer individually
(z5 held, z6/z7 did not; pairwise redundancy beyond singles untested);
whether the trap/nondeterminism boundary shifts across SDKs.

Reproduction:

```sh
cd /Users/tmc/tmp/swiftgo-fleet6-pathc && export GOWORK=off \
  SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
  SWIFTUI_ORACLE_BRIDGE_PATH=$HOME/tmp/claude-tmp/swiftui-oracle-bridge/arm64-apple-macosx/release/libSwiftUIBridge.dylib
go test -count=1 -timeout 90m -tags=swiftuioracle \
  -run '^(TestQ2ROracle|TestQ2RTeeth|TestQ2RLocalization)$' -v ./internal/swiftuiprobe/
# per-variant children:
SWIFTUI_Q2R_CHILD=1 SWIFTUI_Q2R_VARIANT=z5 go test -count=1 -timeout 10m \
  -tags=swiftuioracle -run '^TestQ2RegistrarRouteControl$' -v ./internal/swiftuiprobe/
```

---

## CORRECTION appended 2026-08-23 (evening) — clean-miss rows are time-sensitive

The stability study (`docs/specs/keypath-stability-2026-08-23.md`, 22 runs per
variant) reproduces ZERO flaps within a batch but DISAGREES with this record's
afternoon singles on four rows: z5, lowonly, metaswap, and empty — recorded
here as clean misses — are uniformly TRAPS (`negative count`, 22/22 each)
under identical code and bridge tonight. Per the preregistered consequence
rule in the stability preregistration:

- The claim that word 5's pointer is an "identity carrier proven by clean
  miss" and the P-A/P-C verdicts are DOWNGRADED to time-sensitive single
  samples. The z5/metaspaw modifications trap tonight.
- The distinction between "clean miss" and "trap" tracks TIME, not the
  modified word; the selector mechanism is UNMEASURED.
- Unaffected: clone/assembled updates, suppress stays, z6/z7 unmatched — all
  stable at 22/22. The harness edge held throughout (suppress never moved).
