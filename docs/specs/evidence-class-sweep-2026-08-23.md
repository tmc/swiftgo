# Evidence-class sweep: how were the PROVED claims established? — 2026-08-23

Author: records session F2923D7E. Scope: all of `docs/specs/`. HEAD at sweep
time: main-pi-session `01f6653`. This is an inventory; nothing was run and
nothing was fixed.

## The lesson being generalized

Five readers produced four wrong answers about ForEach duplicate keys by
reading; one attempted construction settled it. Target: class-(B) claims that
assert BEHAVIOUR or POSSIBILITY while citing only reading. ("This symbol is in
the export trie" is sound reading. "This case is accepted silently" is reading
dressed as behaviour.)

## Denominator — stated plainly

`docs/specs/` holds **201 markdown files** (`find docs/specs -name '*.md' |
wc -l`). All 201 were enumerated and passed through the name match. **I deep-
read approximately 10 files in full**; the remainder were classified only by
the automated passes described below. This sweep therefore deep-reads a sample
and heuristically screens the rest. A sweep that quietly sampled would be
worse than one that admits it: this is that admission.

### Method 1 — name match

`grep -lE 'PROVED|verified|measured|confirmed'` matches **all 201 files**.
As a discriminator it selects nothing: every record uses these words. Any
sweep that stopped here would have reported "everything checked out".

### Method 2 — mechanism

Two stages:

1. Behaviour-language filter: `\b(cannot|can never|impossible|no way to|
   accepted silently|guaranteed)\b` → **127 files** contain behaviour/
   possibility assertions.
2. Run-evidence detector over those 127 (RED/PASS/oracle/counterfactual ran/
   regenerated/diffed/census output/Test names): 72 files cite runs near their
   claims; 55 initially showed none.

### Where the two methods disagree — reported, not hidden

The first run-detector was too narrow (RED/mutation vocabulary only) and
misclassified at least two records that demonstrably RAN things —
`metatype-self-sole-2026-08-22.md` and `initializer-kind-sole-2026-08-22.md`
both executed counterfactual generations with tables, neither says "went RED".
After refining the detector they classify (A). Consequence: **keyword
detectors systematically under-detect runs**, so this inventory's residuals
err toward class B. Any file below marked (B) might be (A) by evidence my
detector cannot see.

## Findings — narrow set (class-B behaviour/possibility claims)

1. **`post-plan013-counterfactuals-2026-08-22.md:74-77`, marked [PROVED]**:
   "an owning receiver cannot be fabricated when the framework exposes no
   public construction path." Established by interface reading (19 of 23
   receiver types declare no public initializer) plus shape checks on four
   downstream-blocked candidates. This is a possibility claim resting on
   absence-of-declaration. It is probably right — Swift initialization must
   go through declared initializers within the language's own rules — but the
   exact duplicate-key lesson applies: no one has attempted fabrication.
   **Settling construction:** a probe that attempts receiver acquisition
   through every exported symbol carrying an initializer-shaped mangle for
   the 19 types (including ObjC-exposed and reflective paths outside the
   parsed interface). Reachable today: yes, untagged for symbol enumeration;
   the construction attempt itself needs the existing dylib harness. Cost:
   one probe session.
2. **`swiftui-all-gap-upper-bound-2026-08-22.md`** correctly refuses to make
   the claim ("upper bound is UNMEASURED ... NOT A CEILING") — listed because
   it is the counter-example the fleet should copy: it declined to convert
   reading into yield arithmetic.
3. **Roadmap S/B/C/F rows (`generic-interop-roadmap-2026-08-14.md:190ff`)**:
   behaviour-oracle columns are labelled `[INFERRED]` throughout — honestly
   marked, not violations, but note the label means "no construction has been
   attempted" for every row still carrying it. That includes the S2 row this
   office's decomposition builds on.
4. Cleared after inspection: `inlinable-linkage-2026-08-07.md` (its
   "cannot" claims are tool-capacity facts about `swiftmangle`/`Classify` —
   text facts, soundly read); `t3-keypaths-subscripts-2026-08-17.md`
   (already self-corrected its own overclaims at :395-405); `swiftui-t37`
   (kill-criterion language, i.e. preregistration, not assertion);
   `status-decay-2026-08-23.md` and `s2-*` records (carry falsifiers by
   construction).

## Classification summary

| Class | Meaning | Status |
|---|---|---|
| A | established by something that could fail | majority of deep-read files; 72/127 behaviour-language files cite runs |
| B | established by reading | narrow-set finding #1 above; residual risk in the unsampled 100+ files, biased toward B by detector limits |
| C | mixed / undeterminable | everything only heuristic-screened |

## Falsifier for this inventory

If any file in `docs/specs/` contains a behaviour/possibility claim marked
PROVED whose record cites an attempted construction (not just a run of
unrelated tests), finding #1's "narrow set" is understated and this sweep's
detector missed it — which would also demonstrate, again, that keyword
detectors miss constructions named in unfamiliar vocabulary.

## What I did not establish

- That finding #1's claim is false — only that nothing in its record shows a
  fabrication was attempted.
- Any classification for the ~100 files screened solely by heuristic; several
  may hold narrow-set claims my behaviour-word list did not anticipate (the
  list itself came from one known instance — the next instance may use
  different words).
- Whether the refined run-detector's remaining 55→0 zero-run files are truly
  all clear; the detector's recall was demonstrated imperfect once already.
- Anything requiring a run: machine lane untouched per instruction.
