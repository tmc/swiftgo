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

## Addendum — 2026-08-25, what the HMAC path and the SymmetricKey gap would each need

Requested after the slice landed. This is a STATEMENT OF REQUIREMENTS, not an
attempt to fix either. Nothing below was implemented, and no claim here is that
any of it works.

### A. `generic receiver parent` is a planner decision, not an unmeasured ABI

The two HMAC declarations in the CK-F0-1 closure are refused for `generic
receiver parent`. The refusal is unconditional and is taken before anything is
measured:

    swiftgen/swiftgen.go:1607   if d.ParentGeneric { return "generic receiver parent" }

[PROVED: `grep -n "generic receiver parent" swiftgen/*.go`, re-derived at this
writing; one site, no counterfactual, no probe]

Three facts say the blocker is that line and not the calling convention.

1. **The symbols exist.** The framework's own SDK stub exports direct entry
   points for both, so this is not a witness-table-slot case like a protocol
   requirement:

       $s9CryptoKit4HMACV18authenticationCode3for5usingAA020HashedAuthenticationE0VyxGqd___AA12SymmetricKeyVt10Foundation12DataProtocolRd__lFZ
         -> static CryptoKit.HMAC.authenticationCode<A where A1: Foundation.DataProtocol>(for: A1, using: CryptoKit.SymmetricKey) -> CryptoKit.HashedAuthenticationCode<A>

   [PROVED: `grep -o` over
   `…/MacOSX27.0.sdk/System/Library/Frameworks/CryptoKit.framework/CryptoKit.tbd`,
   demangled with `xcrun swift-demangle`. The stub is used because `nm` on a
   system framework is empty — the binary lives only in the dyld cache.]

2. **The machinery to call them was already measured.** T1b passes the hidden
   type-metadata arguments a generic Swift function requires, in ABI order
   (`docs/specs/t1b-generic-execution-2026-08-16.md`), and T1c obtains a BOUND
   GENERIC NOMINAL's metadata by calling the unbound nominal's accessor with one
   generic-argument register per type parameter, plus conformance witness tables
   from the runtime (`docs/specs/t1c-generic-metadata-2026-08-16.md`). `HMAC<H>`
   is exactly the bound-generic-nominal shape T1c names.

3. **What is therefore missing is a joined measurement, not a new capability:**
   nobody has measured a call whose RECEIVER PARENT is generic — where the
   metadata for `HMAC<SHA256>` is one hidden argument and the method's own `D`
   substitution is another. T1c measured generic nominals; T1b measured generic
   functions; the refusal at :1607 fires before either is consulted.

**The cheapest first step is a declaration the closure does not contain.** The
same interface prints a non-`D`-generic overload at line 140:

    public static func authenticationCode(for data: Swift::RawSpan, using key: CryptoKit::SymmetricKey) -> CryptoKit::HMAC<H>.CryptoKit::MAC
    $s9CryptoKit4HMACV18authenticationCode3for5usingAA020HashedAuthenticationE0VyxGs7RawSpanV_AA12SymmetricKeyVtFZ

Only `H` is generic there, so it needs ONE metadata argument and no `DataProtocol`
witness. It is the smallest thing that would turn `generic receiver parent` from
a blanket refusal into a measured verdict. It is NOT in F0's frozen closure, so
admitting it does not move CK-F0-1's 3/18 — whoever takes this must not report it
as if it did.

### B. `SymmetricKey.init<D>(data:)` — the parser gap, and what is behind it

F0 named this as an F1 blocker (`f0-apple-selection-2026-08-14.md:123`). The
gap is still open and still where F0 said:

    swiftinterface/swiftinterface.go:1026   } else if declAt = strings.Index(line, "init("); declAt != -1 {

with the tree's own note twenty lines above it at `:922`:

    // NOTE: this exclusion and the kind scan below both match only
    // the literal "init(" form. Generic initializers ("init<F>(...")
    // are NOT recognized. initDeclAt (which handled both forms) was
    // dropped during a rebase conflict resolution; a follow-up slice
    // must restore it.

[PROVED: `grep -n '"init("' swiftinterface/swiftinterface.go`, re-derived at
this writing. F0's cited range `:314-317` no longer names these lines — the
citation drifted; the current sites are `:922` and `:1026`.]

The interface prints the declaration at line 445 as
`public init<D>(data: D) where D : Foundation::ContiguousBytes`, and its symbol
exists:

    $s9CryptoKit12SymmetricKeyV4dataACx_tc10Foundation15ContiguousBytesRzlufC
      -> CryptoKit.SymmetricKey.init<A where A: Foundation.ContiguousBytes>(data: A) -> CryptoKit.SymmetricKey

So restoring `initDeclAt` makes the declaration VISIBLE — countable, refusable
by name, and no longer silently absent from the census. It does not make it
callable: the call still needs one metadata argument for `D` and a
`ContiguousBytes` conformance witness, which is T1c's runtime-instantiated
witness case. **These are two separate slices and should not be reported as
one.** A parser fix that lands alone should be reported as "the declaration is
now counted", never as "the key constructor is bound".

### C. What this addendum does not establish

No call was attempted. Neither symbol was executed. The claim is only that the
symbols are exported, that the refusal for the HMAC pair is an unconditional
planner line rather than a measurement, and that the parser gap is where F0 said
it is with drifted line numbers re-derived. Whether a generic-receiver-parent
call works on this host is unmeasured and is exactly the thing the next slice
would have to measure.

## ADDENDUM (2026-08-25, coordinator 8A8CFC97) — the ledger's F1 reason is STALE

Verified independently by a session that built none of this, at
`main-pi-session` after the finishing-run merges.

### What the ledger says, and why it is now wrong

`section5-gate-ledger-2026-08-25.md:894` grades F1 **PARTIAL** with this reason:
"no running consumer, and the four milestone teeth are not run". R1 clause 3
(:914) repeats it: "four milestone teeth not run (no running consumer)".

**Both halves of that reason are discharged.** `fin/f1-teeth` (`600e5d8`) is an
ancestor of HEAD — verified with `git merge-base --is-ancestor`, not assumed —
and the gates it landed run and pass here:

    TestF1CryptoKitRunningConsumer            PASS (0.12s)
    TestF1ConsumerPlantedPositives            PASS (0.39s)
    TestF1ConsumerMutationTeeth               PASS (0.64s)
      rename_the_fixture-isomorphic_module    PASS
      corrupt_one_value_witness               PASS
      remove_one_symbol                       PASS
      swap_one_selected_type                  PASS

Four subtests, which are the four milestone teeth this record's title names.
A running consumer exists and the four teeth run.

### F1 nonetheless stays PARTIAL — for the two reasons THIS record already named

Section 1 above says plainly which two gaps it does not close, and they still
stand:

- `f1-closure-admission-2026-08-25.md:180` — no CoreML consumer at all, 0/2
  accepted.
- The ownership-balance / complete-census publication for the scenarios.

Measured here, the CoreAI arm is three skips:

    TestF1CoreAIClassStatic                   SKIP
    TestF1ClassStaticOwnershipIsObservable    SKIP
    TestF1ModelChainReachability              SKIP
    TestF1SkipIsGatedByTheFrameworkItNames    PASS
    TestF1GeneratedFilesMatchTheirManifest    PASS

Worth noting what that fourth line does: the skip is itself gated by a passing
test asserting the skip is caused by the named framework's absence. That is a
self-announcing skip rather than a silent one — a skip is still not coverage,
but this one cannot masquerade as a result.

### The correction, stated precisely

F1's GRADE does not change: PARTIAL, correctly. What changes is its REASON, and
the reason is what a future reader acts on. Anyone reading the current ledger
line would go build a running consumer that already exists and re-run four teeth
that already run. The remaining work is the CoreML arm and the ownership-balance
publication — narrower, and different in kind.

This is the third stale claim found in the same ledger during this run: the
census oracle demand-path gap (closed by `ee1ebe2` before it was cited), R1
clause 6's basis ("`cmd/speclint` still does not exist" — it was landed since),
and now this. The pattern is not carelessness in the audit; it is that an audit
document is a photograph, and the tree kept moving. **A reason quoted from a
ledger must be re-derived at HEAD before anyone is dispatched against it.**
