# G2's join, made measured — 2026-08-25

## 0. What this record is about

G1 and G2 were consolidated in `swiftgen/g1g2_consolidation_darwin_test.go`
(landed at `da15282`). G1 graded PROVED. G2 graded PARTIAL, and its author
disclosed the reason:

> the requirement-to-test mapping in g2Coverage is ASSERTED, not measured — the
> gate proves the named test EXISTS, not that that test tests that property.
> That is a strictly weaker join than G1's, where the claim is the tooth itself.

An adversarial review then found a second hole the author had **not** disclosed:
G2's "planted positive 2" did not exercise the checker at all.

This slice closes both. It changes no product code. It changes G2's coverage
table, G2's checker, G2's planted positives, and adds three cases to the tagged
mutation suite.

## 1. The fake plant

The shipped `TestG2ContractIsConsolidated` "planted positive 2" was, verbatim,
two facts about its own INPUTS:

```go
if _, claimed := g2Coverage["planted-decoy-requirement"]; claimed { t.Fatal(...) }
t.Log("planted positive 2a: checker fired RED on ...")
if names["TestPlantedDecoyThatDoesNotExist"] { t.Fatal(...) }
t.Log("planted positive 2b: dangling-claim check rejects ...")
```

Neither statement calls the coverage checker. The log lines *say* the checker
fired; nothing in the code makes that true. The whole checking logic was inline
in the test body and therefore unreachable from the plant. Under the
planted-positive rule, a gate may not PASS unless its checker fired RED on a
planted violation in the SAME run — G2 was reporting PASS on the strength of two
`t.Log` calls.

**Fix.** The checker is extracted as `g2Violations(reqs, coverage, names,
bodies, manifest) []string`. Plant 2 now builds a coverage table carrying four
distinct planted defects, calls `g2Violations` on it, and requires the specific
violation message each defect must produce:

| planted defect | required message |
| --- | --- |
| a requirement the row states and nothing claims | `unclaimed requirement: planted-decoy-requirement` |
| a claim naming a test absent from the sources | `dangling claim: … TestPlantedDecoyThatDoesNotExist` |
| a claim naming a mutation absent from the manifest | `unmeasured claim: … a mutation case nobody ever wrote` |
| a claim naming the wrong gate for a real mutation | `mismatched gate: … reddens TestImportOpensNothing, requirement … claims TestSomeOtherGateEntirely` |

and then requires the same function to report **nothing** for the real table, so
the four hits are not a checker that fires on everything.

**Proof it fires.** `g2Violations` was mutated on a saved copy — `if true {
return nil }` inserted at its head, the target asserted present before mutating
and the mutation verified on disk — and the gate went RED at the planted
positive and nowhere else:

```
G2: 14 of 14 requirements carry a mutation claim, 0 exempt
planted positive 1: enumerator found planted-decoy-requirement
PLANTED-POSITIVE FAILURE: the checker did not fire on a planted violation.
    want a violation containing "unclaimed requirement: planted-decoy-requirement"
    got 0 violations: []
--- FAIL: TestG2ContractIsConsolidated (0.12s)
```

This is exactly the mutation the shipped plant 2 could not have seen: it never
called the checker, so a checker returning nothing forever was invisible to it.

## 2. The asserted mapping

`g2Coverage` mapped `requirement -> test name` and the gate checked only that
the name was present in the package's test sources. The value is now a
`g2Evidence`, and an entry must be one of three things:

- **MUTATION evidence** — a named case of the tagged mutation suite. The case is
  joined by name to `mutationManifest`, and **both** its recorded `test` and its
  recorded `gate` must be the ones the requirement claims. `mutationManifest` is
  in turn pinned to the tagged sources by `TestMutationManifestIsTheTaggedSuite`,
  and every tagged runner fails unless the *named gate* is what went RED (a
  build failure, an unapplied rewrite, or a different test failing are each
  refused as evidence). So "this test tests this property" is discharged by a
  measurement anyone can re-run.
- **SHARED-CHECKER evidence** — an untagged in-package mutation tooth. Naming
  the tooth would be the same existence claim as before, so the entry also names
  the checker FUNCTION, and the bodies of both the gate and the tooth must call
  it. That is what makes the tooth a measurement *of that gate*.
- **EXEMPT** — with a written reason. No requirement uses this.

`residue` is a per-entry note for a mutation that is real but narrower than the
requirement's words. It is printed on every run, so the gap cannot go quiet.

Three tagged mutation cases were **added** to `TestG2mManifestMutationTeeth`,
because three G2 requirements had no mutation anywhere in the tree:

- `stale owned files are never removed` → `TestG2mStaleOwnedRemovedUnownedKept`
- `regeneration sweeps the output directory instead of reading ownership` →
  `TestG2mStaleOwnedRemovedUnownedKept`
- `the manifest records the directory's previous contents` →
  `TestG2mRepeatedGenerationIsByteIdentical`

## 3. Vacuity guards

- the enumerator refuses fewer than 14 requirements (pre-existing);
- the recorded mutation index must hold at least 50 cases;
- the function-body index must hold at least 50 bodies;
- the count of requirements carrying a **measured** claim must equal the count
  of requirements enumerated. A table that quietly converted itself into
  exemptions is RED.

## 4. Drift, both directions

Verified against the real on-disk row, mutated in place from a saved copy and
restored byte-identical to `ebbe131` (sha `864b8ad2…`):

- **added** `a fifteenth requirement nobody has gated` to the gate cell →
  `unclaimed requirement: a fifteenth requirement nobody has gated` and
  `only 14 of 15 … carry a measured claim`. RED.
- **removed** `two handles do not share symbols or values` → RED on the
  shrinking-enumerator guard.
- **renamed** it to `two handles are independent`, holding the count at 14 so
  the shrink guard cannot be what fires → `unclaimed requirement: two handles
  are independent` **and** `drifted claim: two handles do not share symbols or
  values is claimed here but the G2 row no longer states it`. RED in both
  directions in one run.

## 5. The per-requirement table

`M` = tagged mutation evidence, joined to `mutationManifest`. `S` = shared-checker
evidence. `NEW` marks a mutation case this slice added.

| # | requirement | k | test carrying the mutation | mutation | gate it must redden |
| --- | --- | --- | --- | --- | --- |
| 1 | an explicit library/runtime handle | M | TestG2hHandleMutationTeeth | handle generation not checked | TestCallAfterClose |
| 2 | typed owned/borrowed wrappers | M | TestG2hHandleMutationTeeth | value handle identity not checked | TestCrossHandleValue |
| 3 | explicit close | M | TestG2hHandleMutationTeeth | class Close refused after its handle closed | TestG2hCloseOrderHandleThenValue |
| 4 | compatibility manifest | S | TestG2RuntimeCompatibilityMutation | splices out the whole `if swiftcall.RequireMacOS` statement | TestG2RuntimeCompatibilityGate (shared checker `g2CheckEnforcement`) |
| 5 | deterministic owned-output manifest | M NEW | TestG2mManifestMutationTeeth | the manifest records the directory's previous contents | TestG2mRepeatedGenerationIsByteIdentical |
| 6 | generated differentials for B1–A2 | M | TestDifferentialCatchesAWrongBinding | inverted Bool result | runMutationTeeth |
| 7 | Import has no side effects | M | TestG2hHandleMutationTeeth | init-time image loading restored | TestImportOpensNothing |
| 8 | missing image/symbol/version returns an error | M | TestG2VersionMutationTeeth | the generated Open checks the host after it has loaded the image | TestGeneratedOpenChecksTheHostBeforeLoading |
| 9 | two handles do not share symbols or values | M | TestG2hHandleMutationTeeth | handle state shared between opens | TestHandlesAreIndependent |
| 10 | regeneration removes only owned stale files | M NEW | TestG2mManifestMutationTeeth | regeneration sweeps the output directory instead of reading ownership | TestG2mStaleOwnedRemovedUnownedKept |
| 11 | Restore init-time loading | M | TestG2hHandleMutationTeeth | init-time image loading restored | TestImportOpensNothing |
| 12 | resolve a symbol globally | M | TestG2SymbolScopeMutationTeeth | a handle's symbol resolved through the global namespace | TestG2TwoImagesResolveIndependently |
| 13 | use a value after handle close | M | TestG2hHandleMutationTeeth | value generation not checked | TestValueOutlivesItsHandle |
| 14 | seed owned/unowned stale files | M NEW | TestG2mManifestMutationTeeth | stale owned files are never removed | TestG2mStaleOwnedRemovedUnownedKept |

Nothing is exempt. Every one of the 14 has a mutation, so no requirement is
covered by an existence claim any more.

### 5.1 Observed RED

Every mutation above was RUN, not merely recorded. `runGateTeeth` and
`TestG2mManifestMutationTeeth`'s loop now quote the `--- FAIL:` line they saw,
so the evidence is in the log rather than in the runner's word for it. From
`go test -count=1 -tags swiftgenmutation -timeout 90m -v ./swiftgen/`:

```
--- PASS: TestG2hHandleMutationTeeth (93.52s)          # 8/8 cases caught
    observed RED: --- FAIL: TestImportOpensNothing            (#7, #11)
    observed RED: --- FAIL: TestHandlesAreIndependent         (#9)
    observed RED: --- FAIL: TestCallAfterClose                (#1)
    observed RED: --- FAIL: TestCallAfterClose
    observed RED: --- FAIL: TestValueOutlivesItsHandle        (#13)
    observed RED: --- FAIL: TestCrossHandleValue              (#2)
    observed RED: --- FAIL: TestG2hCloseOrderHandleThenValue  (#3)
    observed RED: --- FAIL: TestG2hCloseOrderHandleThenValue
--- PASS: TestG2mManifestMutationTeeth (23.98s)        # 7/7 cases caught
    observed RED: --- FAIL: TestG2mCommitInterruptionIsRefusedNotInherited
    observed RED: --- FAIL: TestG2mOwnedNamesCannotLeaveTheOutputDirectory
    observed RED: --- FAIL: TestG2mWriteNeverEmitsADocumentItsReaderRefuses
    observed RED: --- FAIL: TestG2mWriteNeverEmitsADocumentItsReaderRefuses
    observed RED: --- FAIL: TestG2mStaleOwnedRemovedUnownedKept       (#14, NEW)
    observed RED: --- FAIL: TestG2mStaleOwnedRemovedUnownedKept       (#10, NEW)
    observed RED: --- FAIL: TestG2mRepeatedGenerationIsByteIdentical  (#5,  NEW)
--- PASS: TestG2SymbolScopeMutationTeeth (7.50s)       # #12, both cases caught
--- PASS: TestG2VersionMutationTeeth (11.29s)          # #8,  all three caught
--- PASS: TestDifferentialCatchesAWrongBinding (138.65s)  # #6, 13/13 caught
```

`TestG2RuntimeCompatibilityMutation` (#4) is untagged and passed in the ordinary
run; it splices out the `if swiftcall.RequireMacOS` statement, re-parses to
prove the mutation still compiles (so a build-fail red cannot be mistaken for
the tooth), and requires `g2CheckEnforcement` — the same function
`TestG2RuntimeCompatibilityGate` calls — to name cryptokit.

`TestG2SymbolScopeMutationTeeth` and `TestG2VersionMutationTeeth` run through
`runTreeMutationTeeth`, which was not given the quoting line; their gate
identity is enforced by that runner's own `--- FAIL: <gate>` requirement.

Two of the three NEW cases failed on their first run — `the mutation is not in
the file on disk` — because they were written as INSERTIONS and the runner's
post-write check requires the anchored text to be *gone*. That is the runner
refusing a rewrite it could not confirm, working exactly as intended; both were
reshaped into true replacements and re-run.

## 6. Grade: PARTIAL, with three named residues

Every requirement now carries a **measured** claim, which the shipped version
did not. G2 is nonetheless **not** graded PROVED, for three reasons:

1. **Two mutations are narrower than their requirement's words.** #6's mutation
   proves the generated differential catches a wrong binding; it does not prove
   the differential spans every slice from B1 to A2. #8's mutation covers only
   the *version* third of "missing image/symbol/version"; the other two thirds
   are `dlopen`/`dlsym` refusals in swiftcall that the generated `Open` relays
   rather than produces, and no mutation of generated output tells relaying an
   error from producing one. Both are recorded as `residue` on the entry and
   printed on every run.

2. **The join is by RECORD, not by execution.** This is where G2 stays weaker
   than G1, and it is the same shape of weakness the original author named,
   moved one step further out. G1's gate holds the tooth itself: `factCases` is
   the deletion table, in-process, and the gate reads it directly. G2's gate
   cannot run a mutation — the mutations regenerate a fixture package and fork a
   child `go test`, which is why they live behind the `swiftgenmutation` tag.
   So the untagged gate verifies the *join* (requirement → case → recorded gate,
   with `mutationManifest` pinned to the tagged sources by
   `TestMutationManifestIsTheTaggedSuite`), and the *measurement* happens when
   someone runs the tagged suite. A tagged suite nobody runs would leave the
   join structurally sound and empirically stale. The residue is exactly: **the
   untagged run does not itself observe the red.**

3. #11 and #7 share one mutation, and #10 and #14 are two mutations against one
   gate. Neither is a defect — the row genuinely states the tooth for #7 twice,
   and "removes only owned stale files" genuinely has two halves — but it means
   the 14 requirements are carried by 12 distinct mutations, not 14.

**Grade: PARTIAL (measured).** The upgrade from the shipped state is that no
requirement's coverage is asserted any more; the residue is that the untagged
gate reads a record of the measurement rather than taking it.

