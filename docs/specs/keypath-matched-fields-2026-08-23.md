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
