# F1 closure admission — 2026-08-25

Status: F1 PARTIAL. This record does two things and claims nothing more.

1. It corrects the section-5 gate ledger's F0 row. F0 is not "never started":
   it is landed, on disk, and its gate and mutation teeth run green on this
   host. See section 1.
2. It takes the F1 measurement nobody had taken — what the planner actually
   does with the declarations F0 froze — and publishes it per declaration with
   the planner's own refusal reason. See sections 2 and 3.

It does NOT claim a running F1 consumer for either scenario. Section 4 states
precisely what remains.

## 1. F0 is landed; the ledger row is wrong

`docs/specs/section5-gate-ledger-2026-08-25.md:311` reads
`| F0 | NO EVIDENCE | Apple-scenario selection never started |` and `:312`
reads `| F1 | NO EVIDENCE | depends on F0 |`. [PROVED: `grep -n` of that file,
re-derived at this writing]

The F0 selection exists and runs. On this host, in worktree
`/Users/tmc/tmp/swiftgo-finish-f0f1` at branch `finish/f0f1`:

```
$ GOWORK=off go test -count=1 -timeout 90m -run 'F0' -v ./swiftgen/
--- PASS: TestF0SelectionGate (0.03s)
--- PASS: TestF0SelectionMutationTeeth (0.16s)
    change_input_declaration_(CryptoKit_swiftinterface)
    change_input_declaration_(CoreML_ObjC_header)
    SDK_interface_hash_(CryptoKit)
    SDK_interface_hash_(CoreML)
    model_hash_(CoreML_asset)
    oracle_output_hash_vector_(CryptoKit)
    expected_identity_(CryptoKit)
    expected_identity_(CoreML)
--- PASS: TestF0SDKPinMutationTeeth (0.05s)
ok  	github.com/tmc/swiftgo/swiftgen	0.510s
```

[PROVED: command output above, observed]

Those eight subtests are exactly the four mutation classes F0's tooth names —
input declaration, SDK interface hash, model hash, expected identity — each
required to make selection readback fail before generation. The frozen
selection is `swiftgen/testdata/f0/f0-selection.json`; the gate is
`swiftgen/selection_gate_test.go`; the record is
`docs/specs/f0-apple-selection-2026-08-14.md`.

The ledger row is superseded. The correction banner naming lines 311-312 is
appended to the ledger itself.

## 2. What F1 measures and why it did not exist

F0 froze two declaration closures by identity and index and deliberately made
no generatability claim: at freeze time both SDK interfaces were refused
wholesale for their `arm64e-apple-macos27.0` target, so every closure
declaration was refused for a reason that had nothing to do with the
declaration (`f0-apple-selection-2026-08-14.md` section 2).

The roadmap's F1 requirement is that the accepted count FOR THE SELECTED
SCENARIO stop being zero. That is a number, and nobody had produced it.

`swiftgen/coreaiclosure_admission_darwin_test.go` produces it. For each frozen
closure it runs the planner over the live pinned SDK interface and joins the
planner's Accepted/Refused sets to the closure **by identity, not by index**.
Index is a position in a parse; identity is the declaration. A join on index
reports a status for whatever moved into the slot.

Two planner configurations are published, because publishing one would
mislead in one direction or the other:

- `census` — declarations only, counting `Requirements`, real symbol probe:
  exactly what `cmd/swiftgo census` runs (`cmd/swiftgo/census.go:145-150`,
  re-derived with `grep -n "Generator{" cmd/swiftgo/census.go`).
- `binding` — the same, plus the interface's protocols and typealiases, plus
  the value chain of every nominal struct **the frozen closure itself names**.
  That list is derived from the closure by rule
  (`f1ClosureValueChains`), not chosen by hand: a hand-picked value-chain list
  is the self-defined-population failure this project keeps killing.

## 3. The measurement

Frozen record: `swiftgen/testdata/f1/f1-closure-admission.json`, read back from
disk by the gate and compared row by row. SDK build `26A5406c`.

| scenario | module | config | closure accepted / indexed denominator | module accepted / total |
| --- | --- | --- | --- | --- |
| CK-F0-1 | CryptoKit | census | 0 / 18 | 24 / 570 |
| CK-F0-1 | CryptoKit | binding | **3 / 18** | 27 / 570 |
| ML-F0-1 | CoreML | census | 0 / 2 | 2 / 433 |
| ML-F0-1 | CoreML | binding | 0 / 2 | 2 / 433 |

[PROVED: `GOWORK=off go test -count=1 -timeout 90m -run TestF1Closure -v
./swiftgen/`, output observed]

**Denominator honesty.** The indexed denominator is the number of *indexed
swiftinterface declarations* in the closure: 18 for CK-F0-1, and 2 for ML-F0-1.
F0's `closure_denominator` for ML-F0-1 is 15 — 2 indexed declarations plus 13
ObjC selector entries. This gate measures interface-declaration admission and
therefore reports against 2, not 15. It does not measure the ObjC selector
closure at all. Reporting 0/15 here would imply a measurement of the selectors
that was not taken.

### 3.1 The three accepted, and the fifteen not

Accepted under `binding` (CK-F0-1):

- `CryptoKit.SHA256.init()`
- `CryptoKit.SHA256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false`
- `CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest`

So **the CryptoKit accepted count for the selected scenario is no longer
zero**, and the reason it moved is stated: admitting the SHA256 value chain
that the closure itself names. The census configuration still reports 0, which
is why both rows are published.

The remaining fifteen refusals, verbatim from the planner, are the F1 work
list. Grouped by mechanism:

| mechanism | refusals |
| --- | --- |
| `not a function; only functions are bound` (nominal type rows) | 5 |
| `generic receiver parent` | 3 |
| `unsupported-shape: member of extension …` | 3 |
| `inlinable declaration; no function mangler names its symbol` | 2 |
| `property accessor is unresolved or unsupported` | 1 |
| `generic: generic signature` | 1 |

[PROVED: `swiftgen/testdata/f1/f1-closure-admission.json`, CK-F0-1/binding
rows]

The two CoreML rows refuse as `not a function; only functions are bound`
(`MLMultiArray.init` via extension) and `unsupported-shape: member of
extension CoreML.MLModel`.

### 3.2 Planted positives

`TestF1ClosureAdmissionPlantedPositives` runs in the same package and the same
invocation:

- **Decoy (enumerator).** An identity drawn from the LIVE parse at run time —
  not written into the test — is appended to the closure. The join must
  produce a row for it whose status is not `absent`. Observed:
  `CK-F0-1: decoy "CryptoKit.HPKE.KDF" found with status "refused"` and
  `ML-F0-1: decoy "CoreML..MLShapedArraySlice<Scalar>" found with status
  "refused"`. A join that matched nothing, or that silently dropped unknown
  identities, fails here.
- **Violation (checker).** One measured row's status is flipped and the
  comparator must go RED and must name the violated identity. Observed:
  3 findings per scenario, naming `CryptoKit..HMAC<H>` and the CoreML
  `MLMultiArray.init` identity respectively.

[PROVED: command output above, observed in the same run as the report]

### 3.3 A refuted first attempt, kept

The first measurement built the Generator from `ParseModuleFile` alone and
died with `generate CryptoKit: declaration accounting: refused index 11 has
unnamed refusal` (`CryptoKit.SHA3_256.init()`). That looked like a generator
defect. It was not: parsing alone leaves every `Decl.Verdict` empty, and an
empty `Verdict` is not `VerdictDirect` (`swiftinterface/swiftinterface.go:45`,
`VerdictDirect Verdict = "direct"`), so `receiverRefusalKind` fell through to
`verdictReason(d)` and returned `""`. `cmd/swiftgo` classifies before building
a Generator (`cmd/swiftgo/main.go:115-118`); the measurement did not. The
prediction "the planner cannot census the F0-pinned SDK" is recorded here
beside its refutation, and the classify loop carries the note in
`measureClosure`.

## 4. What F1 still does NOT have

Stated flatly, because a partial reported as complete is worse than no work:

1. **No running CryptoKit consumer for CK-F0-1.** The scenario's oracle is
   HMAC-SHA256 over a fixed key. Every HMAC declaration in the closure is
   refused (`generic receiver parent`), and `SymmetricKey.init<D>(data:)` is a
   parser gap F0 already named. The three accepted declarations cover the
   scenario's SHA256 sub-path only. A differential over that sub-path exists
   independently in `internal/cryptokit/sha256_gate_darwin_test.go` (Go vs Swift
   vs NIST vs `crypto/sha256`) but it is not framed against, or joined to, the
   F0 closure — connecting them is unfinished work, not a claim made here.
2. **No CoreML consumer at all.** 0/2 accepted, and the sync prediction entry
   the oracle binds is an ObjC selector not printed in the swiftinterface. The
   class-heavy workload F1 calls for has no admitted entry point today.
3. **No F1 mutation teeth for the F1 gate itself** in the shape the milestone
   names — rename a fixture-isomorphic module, corrupt a value witness, remove
   a symbol, swap a selected type. Those teeth are about a *running* consumer;
   with no running consumer for either scenario there is nothing for them to
   bite. They are not "passing"; they are not run.
4. **No ownership-balance or complete-census publication for the scenarios**,
   for the same reason.

The one thing F1 can now say that it could not yesterday: the selected
CryptoKit scenario's accepted count is 3/18 and not 0, the measurement is on
disk with per-declaration reasons, and it is guarded by a decoy and a planted
violation that both fired.

## 5. Falsifiers

This record is wrong if:

- the F0 gate output in section 1 cannot be reproduced on a host carrying SDK
  build `26A5406c` (a host with another build SKIPS by name, which is not a
  pass);
- the closure admission numbers in section 3 differ from a fresh run against
  the frozen record — the gate itself is the falsifier and goes red;
- the three accepted CryptoKit declarations turn out not to be callable, which
  admission does not claim and section 4.1 says explicitly.

## Addendum — 2026-08-25, record re-derived after the swiftinterface body-suppression fix (integration by analyzer 8A8CFC97)

SUPERSEDES the `module_total` and per-row `index` values recorded in section 3
and frozen in `swiftgen/testdata/f1/f1-closure-admission.json` as of `a0ad182`.
Nothing else in this document is superseded.

WHY. This branch froze its record against the parser at `31c867d`. Landing it
onto `main-pi-session` puts it on the body-suppression parser (`d58d7dd`, from
path-b's `e117754`), which stops printed statement bodies from being read as
declaration scopes. The frozen totals were therefore stale on arrival, and the
gate went red on exactly that: `CK-F0-1: module total 565, frozen 570`.

RE-DERIVED, NOT PREDICTED. The record was rewritten with the mechanism the gate
documents for a deliberate planner change (`SWIFTGO_F1_ADMISSION_WRITE=1`), then
re-compared in the same run. No number here was forecast before it was measured;
the two numeric predictions attempted elsewhere today were both refuted, and this
addendum does not attempt a third.

| | frozen at `a0ad182` | re-derived | delta |
|---|---|---|---|
| CK-F0-1 module_total | 570 | 565 | −5 |
| ML-F0-1 module_total | 433 | 432 | −1 |
| CK-F0-1 closure accepted | 3 / 18 | 3 / 18 | unchanged |
| ML-F0-1 closure accepted | 0 / 2 | 0 / 2 | unchanged |

THE CHANGE IS POSITIONAL, AND THAT WAS CHECKED RATHER THAN ASSUMED. The diff of
the frozen file touches only `module_total` and `index`. Grepping the same diff
for `identity`, `status` or `accepted` returns zero changed lines. No row changed
its verdict, so this re-derivation moves no acceptance claim.

THE REMOVED DECLARATIONS WERE ENUMERATED, NOT INFERRED FROM THE COUNT. The same
CryptoKit interface was parsed by both parser generations through one instrument
(`swiftinterface.ParseFile`, invoked from an identical throwaway dump test in a
worktree at `31c867d` and in this branch) and the two outputs were diffed by
identity:

    522 decls at 31c867d -> 517 decls here; 5 removed, 0 added

    ||init|unknown
    |aesGCMOverhead|var|unknown
    |chachaPolyOverhead|var|unknown
    |hasher|var|unknown
    |hasher|var|unknown

Every removed entry has an empty parent and `Scope == unknown`, and each is
recognisable as body text: two `var hasher` locals from `hash(into:)` bodies,
two overhead constants, and one unnamed fragment of a `self.init(...)` call.
Zero declarations were added. That is the invariant this fix had to satisfy —
*every declaration it removes is unknown-scope* — and it is stated here as a
measurement over the enumerated set, not as a property argued from the total
falling by the expected amount.

(The 522/517 figures are the raw `File.Decls` length for one interface file and
are not the same population as the gate's 570/565 module totals, which the F1
measurement derives differently. They are reported as what they are: the
instrument that identifies *which* declarations left, not a second witness for
the module total.)

WHAT THIS DOES NOT CLAIM. F1 remains PARTIAL exactly as section 4 states. The
four mutation teeth are still absent, there is still no running consumer for
either scenario, and 3 of 18 is a non-zero count rather than a closure. This
addendum re-derives a denominator; it does not upgrade a milestone.

## Addendum — 2026-08-25, the four teeth are built and one running consumer exists (branch fin/f1-teeth)

SUPERSEDES section 4 item 3 at `:185` ("**No F1 mutation teeth for the F1 gate
itself** … They are not 'passing'; they are not run."), and NARROWS section 4
item 1 at `:174` ("**No running CryptoKit consumer for CK-F0-1.**") and the
summary clause at `:269` ("the four mutation teeth are still absent, there is
still no running consumer for either scenario"). [Line numbers re-derived with
`grep -n` against this file at this writing, before this banner was appended.]

Nothing else in this document is superseded. Section 4 items 2 and 4 stand as
written, and F1 is NOT upgraded: it remains PARTIAL.

WHAT CHANGED. `internal/cryptokit/consumer_join_darwin_test.go` joins the
three accepted CK-F0-1 declarations to the three CryptoKit entry points this
project already calls, **on the mangled symbol** — the one artefact the planner
and the running chain produce independently. The chain then runs and its digest
is checked against FIPS 180-4 and `crypto/sha256`. The four mutation teeth the
roadmap's F1 row names (rename a fixture-isomorphic module, corrupt one value
witness, remove one symbol, swap one selected type) bite that join; each was
observed RED beside a green null control in the same invocation, and each
asserts WHICH finding fired so a caught mutation is not confused with a build
error.

WHAT IS STILL MISSING. Only the SHA256 sub-path runs: fifteen of eighteen
CK-F0-1 declarations and the scenario's own HMAC-SHA256 oracle do not, CoreML
is still 0/2 with no consumer, and no ownership balance or scenario census is
published. Section 4.1's rule that admission does not imply callability is
unchanged — what changed is that for three declarations, callability was
measured rather than inferred.

The record is `docs/specs/f1-running-consumer-and-teeth-2026-08-25.md`.
