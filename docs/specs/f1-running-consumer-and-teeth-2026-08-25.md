# F1 running consumer and the four mutation teeth — 2026-08-25

Status: F1 remains PARTIAL. This record closes two of the four gaps section 4
of `docs/specs/f1-closure-admission-2026-08-25.md` names, and says plainly
which two it does not.

Branch `fin/f1-teeth`, worktree `/Users/tmc/tmp/swiftgo-fin-f1`, from `ebbe131`.
New gate: `internal/cryptokit/f1_consumer_join_darwin_test.go`. Nothing else
changed; no frozen record was rewritten and no `want` was moved.

## 1. What was missing

Section 4 of the admission record states four gaps. Two are addressed here:

- `:174` — "**No running CryptoKit consumer for CK-F0-1.**"
- `:185` — "**No F1 mutation teeth for the F1 gate itself** … They are not
  'passing'; they are not run."

[PROVED: `grep -n` of `docs/specs/f1-closure-admission-2026-08-25.md`,
re-derived at this writing]

Two are NOT addressed and remain exactly as written: `:180` (no CoreML consumer
at all, 0/2 accepted) and the ownership-balance/complete-census publication for
the scenarios.

## 2. The running consumer, and what makes it a join rather than a claim

F1 admitted three of CK-F0-1's eighteen declarations under the `binding`
configuration. `internal/cryptokit` already CALLED three CryptoKit entry points
to compute a SHA-256 digest from Go — that is the K2 gate, landed long before
F1 — and nobody had asserted that those are the same three. Section 4.1 was
right to refuse the inference; the two facts sat side by side unjoined.

`TestF1CryptoKitRunningConsumer` joins them **on the mangled symbol**, which is
the only artefact both sides produce independently. One side is
`swiftgen.Generator.Generate` mangling a symbol from a swiftinterface
declaration in the F0-pinned SDK; the other is this package's committed
`swiftcall.Plan` resolving a symbol in the live framework image and jumping to
it. A join on a Go name, or on a hand-written table, would have proved nothing.

The expectation is not written in the test. It is read back from F1's own
frozen record (`swiftgen/testdata/f1/f1-closure-admission.json`, the
`CK-F0-1`/`binding` rows with `status == "accepted"`), so a planner change that
moves admission moves this gate's expectation with it — and the swiftgen F1
gate, which compares that same file against a live measurement, is what stops
the file from being edited to match a result.

Observed:

```
--- PASS: TestF1CryptoKitRunningConsumer (0.10s)
    CK-F0-1: 3 of 18 frozen closure declarations accepted, all 3 running:
    CryptoKit.SHA256.finalize->CryptoKit.SHA256.Digest        -> $s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF
    CryptoKit.SHA256.init()                                   -> $s9CryptoKit6SHA256VACycfC
    CryptoKit.SHA256.update:bufferPointer=…RawBufferPointer#false -> $s9CryptoKit6SHA256V6update13bufferPointerySW_tF
```

[PROVED: `GOWORK=off go test -count=1 -timeout 90m -run TestF1 -v
./internal/cryptokit/`, output observed]

The checker also runs the chain and compares the digest against FIPS 180-4 and
against `crypto/sha256`, and compares the digest storage size against
CryptoKit's own `SHA256Digest.byteCount`. So "running" means a call was made and
two implementations outside swiftgo agreed with the answer, not that a plan
struct existed.

### 2.1 What this does NOT claim

Only the SHA256 sub-path of CK-F0-1 runs. The scenario's oracle is HMAC-SHA256;
every HMAC declaration in the closure is still refused for `generic receiver
parent`, and `SymmetricKey.init<D>(data:)` is still the parser gap F0 named.
Fifteen of the eighteen declarations remain non-running. CoreML remains 0/2 with
no consumer. This record converts section 4.1's "no running consumer for either
scenario" into "a running consumer for the three accepted CryptoKit
declarations and for nothing else", which is a narrower statement than the
milestone wants.

## 3. The four teeth

`TestF1ConsumerMutationTeeth` runs the four mutations the roadmap's F1 row names
(`docs/specs/generic-interop-roadmap-2026-08-14.md:204`: "Rename each
fixture-isomorphic module, corrupt one value witness, remove one symbol, and
swap one selected type; each fails without adding a module exception").

Every tooth obeys four rules: it asserts its mutation target is PRESENT before
mutating; it mutates a SCRATCH COPY under `t.TempDir()` and never the tracked
tree and never reverts with git; it asserts WHICH finding fired, so a caught
mutation is distinguished from a build or parse error that would have failed
anyway; and it re-runs the null control in the same subtest, so a green control
is proved beside every red.

| tooth | mutation | observed RED |
| --- | --- | --- |
| rename the fixture-isomorphic module | whole pinned interface copied to scratch with `CryptoKit` → `FixtureKit`, and the probe made isomorphic so the renamed module's symbols resolve exactly when CryptoKit's do | `join: the planner mangled [$s10FixtureKit6SHA256V6update13bufferPointerySW_tF …], the running chain calls [$s9CryptoKit6SHA256V6update13bufferPointerySW_tF …]` |
| corrupt one value witness | the digest's value-witness size read is handed back one byte short (32 → 31) | `witness: the value witness table reports size 31 and CryptoKit reports byteCount 32` |
| remove one symbol | `$s9CryptoKit6SHA256V8finalizeAA0C6DigestVyF` made unresolvable in the probed image, after asserting it resolves | `admission: accepted [CryptoKit.SHA256.init() CryptoKit.SHA256.update:…], frozen [… finalize … init() … update …]` |
| swap one selected type | the frozen closure copied to scratch with the selected type SHA256 → SHA384 | `admission: accepted [CryptoKit.SHA384.finalize->… SHA384.init() SHA384.update:…], frozen [CryptoKit.SHA256.…]` |

[PROVED: same invocation as section 2, all four subtests observed]

Null control in the same run: `null control: green, 3 accepted and running`,
asserted before the teeth and again inside each subtest after its red.

**Why the rename tooth is the one that tests "without adding a module
exception".** The mutated module is a faithful copy of CryptoKit under another
name and its symbols are made to resolve, so a gate that caught it by refusing
an unknown module name — a module exception — would be caught by this tooth's
own assertion that the finding must be the `join:` line naming both symbol
spellings. It is not enough that the tooth goes red; it must go red for the
right reason.

**Honest scope on the value-witness tooth.** The system framework's real value
witness table lives on a read-only page and is not corrupted. What is corrupted
is the witness VALUE the checker consumes, at the seam the real read comes
through (`f1WitnessSize`). It proves the size comparison has force. It does not
prove the runtime would survive a genuinely corrupt table, and it is written in
the test's own comment as such.

## 4. Planted positives

`TestF1ConsumerPlantedPositives` runs in the same invocation as the gate.

- **Decoy (enumerator).** A nominal drawn from the LIVE parse at run time — not
  written into the test — is added to the closure with a declaration its value
  chain admits. The restricted accepted set must GROW and the checker must say
  so. Observed: `adding the live value chain "SHA3_256" admitted
  "CryptoKit.SHA3_256.init()"`, checker fired.
- **Violation (checker).** One running plan's symbol is replaced with a
  sibling's (`$s9CryptoKit6SHA384VACycfC`). Observed: the `join:` finding fired
  and named the planted symbol.

`f1ConsumerCheck` additionally refuses an empty accepted set outright — "a
consumer join over zero accepted declarations cannot fail" — because passing by
finding nothing is this project's dominant failure mode.

## 5. F1's grade afterwards

**Still PARTIAL.** Two of section 4's four gaps close; two do not. Specifically:

- 4.1 closes for the SHA256 sub-path only. 15 of 18 CK-F0-1 declarations and the
  scenario's actual HMAC oracle are still not running.
- 4.2 (no CoreML consumer at all) is untouched. The milestone says BOTH
  scenarios.
- 4.3 closes: the four teeth exist, run, and each was observed RED against a
  green null control in the same invocation.
- 4.4 (ownership balance, complete censuses for the scenarios) is untouched.

The roadmap's F1 acceptance is "Both cgo-disabled consumers match Swift,
balance ownership, publish complete censuses". One consumer of two, no ownership
balance, no scenario census. F1 is not green and is not upgraded here.

## 6. Falsifiers

This record is wrong if:

- the gate cannot be reproduced on a host carrying SDK build `26A5406c` (a host
  with another build SKIPS by name, which is not a pass);
- any of the four teeth passes on a run where its null control is red, or fires
  a finding other than the one its table row names;
- the three symbols in section 2 turn out not to be the symbols the running
  chain jumps to — the join itself is the falsifier and goes red;
- the accepted set the gate reads from the frozen record is empty, in which case
  `f1ConsumerCheck` refuses rather than passes.
