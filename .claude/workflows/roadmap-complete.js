export const meta = {
  name: 'roadmap-complete',
  description: 'Drive the remaining generic-interop-roadmap-2026-08-14 milestones (B2 onward) to their gates and mutation teeth',
  whenToUse: 'Foundation (B0, C5/C6/Q1, M0, F0) and B1 are landed and verified, B2 is committed, and both worktrees are clean. This runs B2/B3 through R1.',
  phases: [
    { title: 'Preflight', detail: 'refuse to start on a dirty tree or an owned milestone' },
    { title: 'Core ABI', detail: 'B2 aggregates, B3a-c standard values, B4 inout and throws' },
    { title: 'Dispatch', detail: 'D1 witnesses, D2a selectors and blocks, D2b delegate realization' },
    { title: 'Generics', detail: 'T1 substitution, T2a/T2b existentials, T3 key paths' },
    { title: 'Callbacks', detail: 'C1a trampolines, C1b generated closures, C2ca registry, C2cb generated callbacks' },
    { title: 'Concurrency', detail: 'A1 async completion, A2 actors' },
    { title: 'Generator', detail: 'G1 source-fact model, G2 library contract' },
    { title: 'SwiftUI', detail: 'S1 through S6 against the M0 manifest, in the sibling repository' },
    { title: 'Apple', detail: 'F1 CryptoKit and CoreML closure, F2 SDK-wide accounting' },
    { title: 'Candidate', detail: 'R1 release candidate assembly' },
  ],
}

// ---------------------------------------------------------------------------
// Where this run starts, and what it refuses to start on top of.
//
// Landed and independently verified before this workflow (do not redo, do not
// re-derive): B0, C5/C6/Q1, M0, F0, B1. See docs/specs/*-2026-08-14.md.
//
// An external coordinator (session 61E9AE84) drives these milestones through
// iTerm worker sessions and owns the commits; ~/tmp/roadmap-complete/ledger.md
// is the shared state. The Preflight phase below reads that ledger and this
// run STOPS if any milestone is in flight -- two coordinators editing one
// worktree is the failure mode, not a race to be tolerated.
//
// Every phase ends in a coordinator checkpoint commit. That is not bookkeeping:
// R1 requires a clean candidate, and agents are forbidden to commit, so without
// checkpoints R1 can never be satisfiable.
// ---------------------------------------------------------------------------

const SPEC = 'docs/specs/generic-interop-roadmap-2026-08-14.md'
const SWIFTGO = '/Volumes/tmc/go/src/github.com/tmc/swiftgo'
const SIBLING = '/Volumes/tmc/go/src/github.com/tmc/swiftui'

// FROZEN facts from the landed milestones. Every one of these numbers came from
// an artifact read back from disk; an agent that contradicts one is wrong until
// it proves otherwise on the tree.
const FROZEN = `
LANDED AND FROZEN -- these are facts, not estimates. Do not re-derive them, and do
not silently change them; a denominator change requires a reviewed parser or input
change, never an adjusted expected number.

roadmap B0 (commits e1cc812, 4db2b52, 11ad2e0), RE-FROZEN 2026-08-14
  Fixture denominator: total 252, accepted 58, refused 194, 57 refusal-reason buckets.
  The re-freeze from 246 had two reviewed causes, both recorded in
  docs/specs/b0-fixture-ledger-2026-08-14.md: six added roadmap-B2 fixture declarations,
  and a swiftinterface parser fix. The parser had located a function's parameter list at
  the first "(" on the line, so "@inline(never) public func f(...)" parsed as one
  parameter of type "never" -- two identities were frozen corrupt at 246. Accepted
  membership was byte-identical across the re-freeze: 58 before, 58 after, none gained,
  none lost. THE 246 AND 227 DENOMINATORS ARE DEAD. Never cite either.
  Ledger: swiftgen/testdata/swiftfixture.ledger.json. Gate: TestB0LedgerGate.
  Regression tooth for the parser: TestParseAnchorsParametersAfterTheName.
  internal/fixture/fixture.swift is compiled by FOUR harnesses:
    swiftgen/swiftgen_darwin_test.go:60
    swiftcall/swiftcall_darwin_arm64_test.go:30
    internal/swiftuiprobe/e5_closure_darwin_test.go:284
    internal/swiftuiprobe/t33_synthetic_view_darwin_test.go:47
  All four must still pass after any fixture change.

roadmap B1 (commit 10c2b16) -- the call plan every ABI milestone extends
  package swiftcall, swiftcall/plan.go:
    Plan{Symbol string, Self SelfKind, IndirectResult bool, Args []ArgSpec,
         Hidden []ArgSpec, Result ResultSpec, Throws bool}
    ArgSpec{Kind (KindInt|KindFloat|KindVector), Width int, Align int,
            Reg int (0-7, -1 when Stack set), Stack int (0-7, -1 when Reg set),
            Ownership, Cleanup}
    ResultSpec{Kind (ResultNone|ResultInt|ResultFloat|ResultVector), Reg int (0-3),
               Ownership, Cleanup}
    Ownership: "" | Borrow | Copy | Take | Destroy | Retain | Release
    Cleanup:   "" | Release | Destroy
  SelfKind: SelfNone (x20 unwritten) | SelfPointer | SelfMetatype.
  Serialization: Plan.MarshalJSON, struct fields in declaration order, slices in
  source order, no map iteration. Generated packages embed each plan as a Go literal
  'var planX = swiftcall.Plan{...}' and every call site is
  'planX.Execute(symX, self, resultPtr, args)'.
  Executor rejection order (Plan.Execute), all BEFORE the trampoline: Validate
  (empty symbol; unknown self; arg with no width/align; neither or both of Reg/Stack;
  out-of-range Reg/Stack; stacked non-word; unknown result kind; out-of-range result
  Reg; indirect result with a register kind), then nil target, then argument count,
  then per-argument kind.
  Planned extension surface, all ADDITIVE: B2 fills Width/Align for packed sub-word
  values and admits KindVector; B3 fills Ownership/Cleanup and Hidden for collections
  and existentials; B4 fills Throws; T1/T2 fill Hidden with metadata and witness args;
  C1 adds the closure context; A1 adds the async context.

roadmap M0 (commit fe4bb96) -- the SwiftUI manifest S1-S6 are measured against
  package internal/census. Frozen SIBLING commit 9360e261.
  Root 452 rows; 10 overlays totalling 427; 879 rows overall.
  "full" is BINARY against this manifest. No row may be silently removed or
  reclassified, and no percentage may be published that is not read from it.

roadmap F0 (commit 3c6c3f8) -- the Apple scenarios F1 must generate
  18-declaration CryptoKit closure; 15-entry CoreML closure.
  Recorded censuses are CryptoKit 527 declarations / 0 accepted and CoreML 383 / 0
  accepted. SDK interfaces are arm64e-apple-macos27.0, which GENERATION correctly
  refuses while the CENSUS still counts them and publishes generation_refusal.
  Preserve that split: losing a denominator to a single error is the failure mode.

carryover C5/C6/Q1 (commits 9005552, 99d85fe, 379bdf0)
  Named platform refusal, compatibility replay gate, and repository vet are landed.
`

// The two-repository rule. S1-S6 change the SIBLING checkout, not this one, and
// getting this wrong silently produces a "full SwiftUI" claim measured against a
// manifest of a repository nobody edited.
const REPOS = `
TWO REPOSITORIES, and they are not interchangeable:
  ${SWIFTGO}  -- the generic engine. Planner, runtime, generator, census, fixture.
  ${SIBLING}  -- the SwiftUI CONSUMER, a separate git repository. This is what the
                 roadmap M0 manifest measures: frozen at commit 9360e261, root 452
                 rows. Its ten embedded bridge dylibs and 392 @_cdecl declarations
                 across 29 Swift files are what S6 must remove.

Which milestones touch which:
  B2-B4, D1-D2, T1-T3, C1/C2, A1-A2, G1-G2, F1-F2  -> ${SWIFTGO} only.
  S1-S6                                            -> ${SIBLING} primarily, plus
    whatever generator changes in ${SWIFTGO} they require. Both may be dirty at once.
  R1                                               -> reads both; BOTH must be clean.

${SWIFTGO}/swiftui/ is the ENGINE-SIDE demo package. It is NOT the M0 target and
porting rows into it does not move the manifest. If you find yourself implementing a
452-row API inside ${SWIFTGO}, you are in the wrong repository.
`

const RULES = `
You are working on one milestone of ${SPEC} (read it in ${SWIFTGO}). Read that file's
sections 2, 5, 6 and 7 before you start; section 6 is the milestone table and it is the
contract you are being held to.

${REPOS}

STANDING RULES
- Go style is Russ Cox style: minimal interfaces, stdlib patterns, no backwards-compat
  hacks, no dead code left behind, table-driven tests, concise factual comments.
- No shims. Section 2 of the spec forbids a project-owned Swift artifact in the product
  path. If your slice appears to need one, that is a finding, not a workaround.
- DO NOT create git commits, stage anything, or switch branches, in EITHER repository.
  Leave the work in the tree; the coordinator checkpoints between phases.
- Never write go.sum directly. Never stage binary files.
- Temporary files go under ~/tmp/, never /tmp.
- Docs use evidence tags [PROVED] / [READ: path:lines] / [INFERRED]. An untagged
  technical claim is unsupported and must not be written.
- Milestone IDs collide between the two spec documents. In docs and code comments,
  always say "roadmap B2", "roadmap C1", etc., never a bare ID.

MUTATION TEETH: the repo's established shape is
    mutations := []struct{ name, old, new string }
the test FAILS if old is absent ("this mutation never applied and proves nothing"), the
artifact is read back from disk, and the test FAILS if the check PASSED after mutation.
Mutate a scratch copy, never a file under version control in place.

GATES you must run and report verbatim. Note the exact forms: gofmt -l EXITS ZERO even
when it names unformatted files, so assert on its output being empty, and go test without
-count=1 may hand you a cached pass for code you just changed.
    go build ./...
    go vet -unsafeptr=false ./...
    test -z "$(gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal)" || { gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal; false; }
    go test -count=1 ./...
If your milestone touched ${SIBLING}, run go build/vet/gofmt/test -count=1 there too and
report both sets.

REPORTING: report honestly. A RED gate reported as RED is a successful turn; a RED gate
reported as green is a failed one. Every number must come from a command you actually
ran -- never invent, round, or reuse a stale number. Roadmap B1 was REFUTED on its first
attempt for describing a test that did not exist; a verifier will re-run everything you
claim.
${FROZEN}`

const RESULT = {
  type: 'object',
  required: ['milestone', 'status', 'gate', 'tooth', 'filesChanged', 'evidence'],
  properties: {
    milestone: { type: 'string' },
    status: { type: 'string', enum: ['green', 'partial', 'red', 'blocked'] },
    gate: { type: 'string', description: 'the passing gate as stated in the spec, and the observed result with real numbers' },
    tooth: { type: 'string', description: 'each mutation tooth and its observed output; state explicitly that each made the check RED' },
    filesChanged: { type: 'array', items: { type: 'string' }, description: 'repo-qualified paths; say which repository each is in' },
    denominators: { type: 'string', description: 'any exact counts this slice froze or moved, read back from disk' },
    evidence: { type: 'string', description: 'command output supporting the claims above' },
    blockers: { type: 'string', description: 'what could not be finished and why; empty if none' },
    forNextMilestone: { type: 'string', description: 'facts the next slice needs: new plan fields, type names, symbol forms, pinned paths' },
  },
}

const VERDICT = {
  type: 'object',
  required: ['refuted', 'why'],
  properties: {
    refuted: { type: 'boolean' },
    why: { type: 'string' },
    unrunGates: { type: 'string', description: 'gates the implementer claimed that you could not reproduce' },
    toothless: { type: 'string', description: 'teeth that pass whether or not the mutation is applied' },
  },
}

// ---------------------------------------------------------------------------
// Preflight. This run edits a shared worktree that another coordinator may own.
// It refuses to start rather than duplicating in-flight work.
// ---------------------------------------------------------------------------

phase('Preflight')

const PREFLIGHT = {
  type: 'object',
  required: ['safe', 'why', 'swiftgoDirty', 'siblingDirty', 'inFlight'],
  properties: {
    safe: { type: 'boolean' },
    why: { type: 'string' },
    swiftgoDirty: { type: 'string', description: 'git status --porcelain output, verbatim' },
    siblingDirty: { type: 'string', description: 'git status --porcelain output for the sibling, verbatim' },
    inFlight: { type: 'string', description: 'any ledger row whose status is not green+verified and whose owner is set' },
    ledgerNextMilestone: { type: 'string', description: 'the first milestone the ledger shows as not yet green+verified' },
    baseline: { type: 'string', description: 'go test -count=1 ./... result in both repositories' },
  },
}

const pre = await agent(`${RULES}

You are the PREFLIGHT for a workflow that is about to drive roadmap B2 onward. You
implement nothing. Decide whether it is SAFE to start, and default to unsafe.

1. Read ~/tmp/roadmap-complete/ledger.md. Report every row that is not "green + verified".
   If any row has an owner and a status of "in-flight", this run is UNSAFE: a live worker
   owns that milestone and starting here duplicates it.
2. git status --porcelain in ${SWIFTGO} and in ${SIBLING}. Report both verbatim.
   Uncommitted work in either is UNSAFE: the milestones below run in a shared worktree,
   their gates read the whole repository, and R1 later requires a clean candidate. The
   correct fix is for the coordinator to commit or discard first, NOT for this run to
   proceed on top of it.
3. Establish the baseline: go build ./..., go vet -unsafeptr=false ./..., the gofmt
   assertion, and go test -count=1 ./... in both repositories. A red baseline is UNSAFE --
   the run cannot distinguish damage it caused from damage it inherited.
4. Confirm the frozen facts above still read true on disk, in particular that
   swiftgen/testdata/swiftfixture.ledger.json reports total 252 / accepted 58 / refused 194
   and that ${SIBLING} is at commit 9360e261.

safe:true ONLY if the ledger shows nothing in flight, BOTH worktrees are clean, BOTH
baselines are green, and the frozen facts verify. Otherwise safe:false with the precise
reason and the precise action a human must take first.`,
  { label: 'preflight', phase: 'Preflight', schema: PREFLIGHT, effort: 'high' })

if (!pre?.safe) {
  log(`PREFLIGHT REFUSED: ${pre?.why ?? 'preflight agent returned nothing'}`)
  return { stoppedAt: 'Preflight', preflight: pre }
}
log(`preflight clear; ledger's next milestone is ${pre.ledgerNextMilestone}`)

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

// verify runs an adversarial reviewer against a milestone claim. Roadmap B1 shipped a
// fabricated test on its first attempt and was caught here; this stage is the reason
// the run is trustworthy, not overhead on top of it.
async function verify(id, claim, phaseName) {
  if (!claim) return { refuted: true, why: 'the implementing agent returned nothing' }
  return agent(`${RULES}

You are ADVERSARIALLY VERIFYING the claim below for roadmap milestone ${id}. You did not
write this code. Your default is skepticism: assume the claim is overstated until the
repository proves otherwise.

CLAIM:
${JSON.stringify(claim, null, 2)}

Against the real tree, not the claim text:
1. Re-run every gate, in every repository the claim says it touched. Use -count=1; a
   cached pass is not evidence. Assert gofmt output is EMPTY rather than trusting its exit
   status. Numbers differing from the claim refute it.
2. CONFIRM EVERY NAMED TEST ACTUALLY EXISTS AND RUNS. Read the source, run it with -v,
   and count the subtests. A test that is described but absent, or whose subtest count
   does not match the claim, refutes the milestone outright -- this is the specific
   failure that refuted roadmap B1's first attempt.
3. For every mutation tooth, apply the mutation yourself to a scratch copy and confirm
   the check goes RED. A tooth that passes with the mutation applied is toothless and
   refutes the milestone. Also confirm each tooth fails loudly when its 'old' string is
   absent.
4. Check for shims: any project-owned Swift artifact in the product path, any
   module-name branch in the ABI engine or generator, any expected value adjusted to
   match observed output rather than derived.
5. Confirm swiftgen/testdata/swiftfixture.ledger.json still reads total 252 / accepted 58
   / refused 194 unless this milestone deliberately and defensibly moved it, and that
   accepted + refused == total with no empty refusal reasons. A moved denominator needs a
   reviewed parser or input change recorded in the milestone doc -- an adjusted expected
   number refutes the milestone.
6. Confirm the work landed in the RIGHT REPOSITORY. An S-milestone that changed only
   ${SWIFTGO} did not move the M0 manifest and is refuted.
7. Confirm no commit was created and nothing was staged, in either repository.

Report refuted:true if ANY of the above fails, and name which.`,
    { label: `verify:${id}`, phase: phaseName, schema: VERDICT, effort: 'high' })
}

const done = []
const chainFacts = []
const CHAIN = () => chainFacts.length
  ? `\nFacts carried forward from earlier milestones in this run:\n${chainFacts.join('\n---\n')}\n`
  : ''

// milestone implements one row of section 6, then verifies it. On refutation it gets
// exactly one repair attempt with the verdict in hand -- the pattern that recovered B1.
// It records itself in `done` and carries its facts forward, so callers cannot forget to.
async function milestone(id, phaseName, brief) {
  const ask = `${RULES}

MILESTONE: roadmap ${id}

${brief}

Find this milestone's row in section 6 of ${SPEC}. Implement the "independently landable
slice" column, satisfy the "passing gate" column, and write the "mutation tooth" column
as real tests. Then write docs/specs/<lowercase-id>-2026-08-14.md recording the slice,
the gate with its observed numbers, and each tooth with its observed output.

Do not widen scope beyond this milestone's row. If an adjacent capability is tempting,
record it as a finding for the milestone that owns it.`

  let claim = await agent(ask, { label: id, phase: phaseName, schema: RESULT, effort: 'high' })
  let verdict = await verify(id, claim, phaseName)

  if (verdict?.refuted) {
    log(`${id}: refuted -- ${verdict.why}. One repair attempt.`)
    claim = await agent(`${ask}

YOUR PREVIOUS ATTEMPT WAS REFUTED BY AN INDEPENDENT VERIFIER:
${JSON.stringify(verdict, null, 2)}

The work is already in the tree. Fix exactly what the verdict names. Do not restart, do
not widen scope, and do not argue with the verdict -- if you believe it is wrong, prove
it with command output. Every test you name must exist and run.`,
      { label: `${id}-repair`, phase: phaseName, schema: RESULT, effort: 'high' })
    verdict = await verify(id, claim, phaseName)
  }

  if (verdict?.refuted) log(`${id}: STILL REFUTED after repair -- ${verdict.why}`)
  else log(`${id}: ${claim?.status ?? 'unknown'}`)

  const r = { id, claim, verdict }
  done.push(r)
  if (claim?.forNextMilestone) chainFacts.push(`${id}: ${claim.forNextMilestone}`)
  return r
}

// ok is the dependency gate. A milestone that is refuted, red, or blocked cannot be a
// foundation: building on it produces downstream work that looks green because it was
// never actually exercised against a working base.
const ok = r => !r.verdict?.refuted && r.claim?.status === 'green'

// need stops a dependent chain when its prerequisites are not green.
function need(chainName, ...prereqs) {
  const bad = prereqs.filter(r => !ok(r))
  if (!bad.length) return null
  const why = bad.map(r => `${r.id}=${r.verdict?.refuted ? 'refuted' : (r.claim?.status ?? 'unknown')}`).join(', ')
  log(`${chainName}: prerequisites not green (${why}); stopping this chain.`)
  return { chain: chainName, why }
}

// checkpoint is the coordinator's commit. Agents cannot commit, so without this the tree
// only ever grows dirtier and R1's clean-candidate requirement is unsatisfiable. It runs
// between phases, never concurrently with implementation work.
const checkpoints = []
async function checkpoint(name, ids) {
  const c = await agent(`You are the COORDINATOR checkpointing after the ${name} phase of the
roadmap run. You implement nothing and you fix nothing: if the tree is broken, say so and
commit nothing.

Milestones in this phase: ${ids.join(', ')}.

In ${SWIFTGO}, and in ${SIBLING} if it is dirty:
1. Re-run go build ./..., go vet -unsafeptr=false ./..., the gofmt-output-is-empty
   assertion, and go test -count=1 ./... . If ANY is red, commit NOTHING and report
   committed:false with the failure verbatim.
2. Review git status and git diff. Stage ATOMIC changes -- one commit per milestone where
   the diff separates cleanly, not one commit for the whole phase. Do not stage binary
   files. Do not stage anything under docs/specs if it is listed in .git/info/exclude.
3. Commit with ~/bin/git-auto-commit-message --auto. Run it AT MOST TWICE; if it still
   fails, stop retrying and write a golang-style commit message by hand
   (50-char summary, blank line, body). Never annotate a commit with 'Claude Code'.
4. Commit the two repositories SEPARATELY. They are separate git repositories and a
   sibling change never belongs in a swiftgo commit.
5. Report the resulting commit hashes and confirm both worktrees are clean afterward.

Then append this phase's rows to ~/tmp/roadmap-complete/ledger.md so an external
coordinator sees the same state.`,
    {
      label: `checkpoint:${name}`,
      phase: name,
      effort: 'medium',
      schema: {
        type: 'object',
        required: ['committed', 'detail'],
        properties: {
          committed: { type: 'boolean' },
          commits: { type: 'array', items: { type: 'string' } },
          clean: { type: 'boolean', description: 'both worktrees clean after the checkpoint' },
          detail: { type: 'string' },
        },
      },
    })
  checkpoints.push({ phase: name, ...(c ?? { committed: false, detail: 'checkpoint agent returned nothing' }) })
  log(`checkpoint ${name}: ${c?.committed ? (c.commits ?? []).join(' ') : `NOT COMMITTED -- ${c?.detail}`}`)
  return c
}

// ---------------------------------------------------------------------------
// Core ABI. Serial: B2 and B3 both widen the B1 plan, and B4 needs both.
// B3 is split because one turn cannot land enums, optionals, four collection
// families, ownership and variadics with real teeth on each.
// ---------------------------------------------------------------------------

phase('Core ABI')

const b2 = await milestone('B2', 'Core ABI', CHAIN() + `
Admit explicit frozen/resilient struct, tuple, homogeneous-float aggregate, sub-word stack,
and register/indirect return cutover fixtures ONE SHAPE AT A TIME. The fixture declarations
exist; they are currently refused with reasons including "tuple result; the register cutover
is unmeasured here", "unsupported-shape: stack arguments", and "unsupported-type: float or
vector argument needs v0-v7 lowering". Each shape you admit moves declarations out of those
buckets and into accepted -- the ledger must be re-frozen deliberately and the move must be
explained per shape, with accepted membership diffed before and after.

You fill ArgSpec.Width and ArgSpec.Align for packed sub-word values and admit KindVector.
Non-selected aggregate shapes RETAIN NAMED REASONS; they stay in the 252 denominator.

Tooth: move each cutover by one word; misalign one stack value; classify one non-trivial
value by SIZE instead of by VWT flags. Each differential must fail.

If preflight found B2 already committed, verify that and report green without redoing it.`)

const abiStop = need('Core ABI', b2)
if (abiStop) {
  await checkpoint('Core ABI', ['B2'])
  return { stoppedAt: 'B2', done, checkpoints }
}

const b3a = await milestone('B3a', 'Core ABI', CHAIN() + `
SLICE 1 OF 3 of roadmap B3. Optionals and enums ONLY: generated owned representations for
Optional, payload enums and no-payload enums. Leave String, Array, Dictionary, Set,
ownership beyond what enums require, and variadics to B3b and B3c -- do not widen.

Use runtime METADATA AND WITNESSES, never an assumed Go layout. swiftruntime/managed.go is
the precedent; read it first. This is where ArgSpec.Ownership and ArgSpec.Cleanup start
being filled -- they are empty in B1 because every accepted value there is trivial.

Gate includes ZERO ownership imbalance on every path.
Tooth: corrupt the enum tag; skip one destroy; double-destroy a copy.`)

const b3b = ok(b3a) ? await milestone('B3b', 'Core ABI', CHAIN() + `
SLICE 2 OF 3 of roadmap B3. String and Array ONLY, extending B3a's ownership work.
swiftarray and swiftstring are the existing precedents; read them first and extend rather
than reimplement. The fixture refuses these today as "unmeasured: Array parameter" (3) and
"String parameter" (2), among others.

Tooth: pass an array buffer as the value; skip one release; double-release an element.` )
  : (log('B3b skipped: B3a not green'), { id: 'B3b', claim: null, verdict: { refuted: true, why: 'B3a not green' } })

const b3c = ok(b3b) ? await milestone('B3c', 'Core ABI', CHAIN() + `
SLICE 3 OF 3 of roadmap B3. Dictionary, Set and Swift variadics, lowering variadics through
their array representation on top of B3b. The fixture refuses these today as
'parameter 0 has type "Swift.Set<Swift.Int>"' (1) and the Dictionary equivalent (1).

Tooth: reverse variadic order; skip one destroy on the dictionary path; pass the variadic
array by value.`)
  : (log('B3c skipped: B3b not green'), { id: 'B3c', claim: null, verdict: { refuted: true, why: 'B3b not green' } })

const b4 = ok(b3c) ? await milestone('B4', 'Core ABI', CHAIN() + `
Admit one trivial and one non-trivial inout call plus one value-returning and one void
throwing call, with Go error handling and writeback. You fill Plan.Throws, false in B1.

The fixture declarations exist and are refused today as "throws-unmeasured: throwing
declaration; x21 is read but no error is extracted or released" (2) and
"unsupported-shape: inout parameter; the caller's storage is unmeasured" (2).

Tooth: pass the value instead of its address; suppress x21; skip writeback; release the
error twice. Each control must fail, or be caught in an isolated child process.`)
  : (log('B4 skipped: B3c not green'), { id: 'B4', claim: null, verdict: { refuted: true, why: 'B3c not green' } })

await checkpoint('Core ABI', ['B2', 'B3a', 'B3b', 'B3c', 'B4'])

// ---------------------------------------------------------------------------
// Dispatch. D1 and D2 need B1 only, but they run SERIALLY: they share one dirty
// worktree and each one's gate reads the whole repository, so concurrent runs
// would observe each other's half-finished edits and could not tell whose
// failure they were looking at.
// ---------------------------------------------------------------------------

phase('Dispatch')

const d1 = await milestone('D1', 'Dispatch', CHAIN() + `
Dispatch closure. Generate final-class/direct, static-metatype, measured dispatch-thunk and
protocol-witness calls, and parse protocol declarations and requirement order. Non-final
dynamic dispatch STAYS A NAMED REFUSAL until separately measured -- the fixture currently
refuses it as "non-final class property dispatch is unmeasured" (1). Do not guess vtable
rules.

The existing low-level cases are swiftruntime/witness_call_darwin_test.go and
swiftruntime/witness_index_darwin_test.go, plus docs/specs/witness-convention-2026-08-07.md
and docs/specs/witness-index-2026-08-07.md. This milestone is the GENERATED gate over them.
You fill Plan.Hidden with witness arguments.

Gate: named fixture requirements cover nullary, arguments, mutation, throwing, stack spill
and associated metadata/witness inputs; direct Swift agrees.
Tooth: select the adjacent witness word; omit the self witness; swap metadata with witness;
call a static member with zero x20.`)

const d2a = await milestone('D2a', 'Dispatch', CHAIN() + `
SLICE 1 OF 2 of roadmap D2. Selectors and blocks ONLY. Lower one @objc method through a
TYPED SELECTOR PLAN and one capturing Objective-C block through the measured block layout.
An @objc declaration is NEVER called as SwiftCC; every plan here stays distinct from the
SwiftCC plan.

The measured block premise is docs/specs/callbacks.md:83-134 and
docs/specs/block-lifetime-2026-08-07.md. The fixture refuses the block case today as
"callback-block: function-type parameter; a block must be fabricated with its descriptor".

Leave Go-owned Objective-C class and protocol realization to D2b -- do not widen.
Tooth: put self in x20; omit the selector; use a global-block ISA for a capturing block;
drop the copy/dispose helpers.`)

const d2b = ok(d2a) ? await milestone('D2b', 'Dispatch', CHAIN() + `
SLICE 2 OF 2 of roadmap D2. Go-owned Objective-C class and protocol realization for the
delegate callbacks the frameworks lifecycle needs, on top of D2a's selector plans.

Tooth: register the wrong method encoding; realize a class twice; respond to a protocol
requirement that was never registered; call after close.`)
  : (log('D2b skipped: D2a not green'), { id: 'D2b', claim: null, verdict: { refuted: true, why: 'D2a not green' } })

await checkpoint('Dispatch', ['D1', 'D2a', 'D2b'])

// ---------------------------------------------------------------------------
// Generics. Serial: T2 opens what T1 substitutes, T3 keys off both.
// ---------------------------------------------------------------------------

phase('Generics')

const genericsStop = need('Generics', d1)
let t1 = null, t2a = null, t2b = null, t3 = null
if (!genericsStop) {
  t1 = await milestone('T1', 'Generics', CHAIN() + `
Parse generic signatures into requirements and substitutions; instantiate one generic
nominal and call one generic function using EXPLICIT metadata and conformance arguments.
Substitution and witness order are recorded in Plan.Hidden and must be mutable independently.

The fixture refuses these today as "generic: generic signature" (3) and "generic receiver
parent" (3). docs/specs/generics.md and docs/specs/conformance-lookup-resolution-2026-08-13.md
are the measured prior art.

Gate: two concrete substitutions with DIFFERENT LAYOUTS produce correct results from the
same generated wrapper; conditional conformance presence and absence are both tested.
Tooth: swap generic metadata order; reuse the first substitution's witness for the second;
admit an unsatisfied requirement.`)

  t2a = ok(t1) ? await milestone('T2a', 'Generics', CHAIN() + `
SLICE 1 OF 2 of roadmap T2. Existentials with INLINE payloads only: build, pass, return,
open, copy and destroy one existential whose payload fits inline. Leave boxed payloads and
opaque results to T2b.

The fixture refuses these today as 'parameter 0 has type "any swiftfixture.CustomValueProtocol"'.
docs/specs/error-existential-2026-08-07.md is prior art.

Gate: type identity, witness dispatch, payload behavior, copy and destruction match Swift.
Tooth: corrupt the existential metadata word and the witness word -- separately.`)
    : (log('T2a skipped: T1 not green'), { id: 'T2a', claim: null, verdict: { refuted: true, why: 'T1 not green' } })

  t2b = ok(t2a) ? await milestone('T2b', 'Generics', CHAIN() + `
SLICE 2 OF 2 of roadmap T2. BOXED existential payloads, opaque results derived from the
descriptor and recorded argument order, and erasing a concrete View to AnyView.

The fixture refuses the opaque case as 'result type "some swiftfixture.CustomValueProtocol"
has no measured Go lowering'. swiftui-t14-anyview-identity-2026-08-08.md is prior art.

Gate: the boxed path matches Swift for identity, dispatch, copy and destruction, and the
T2a inline path still passes unchanged.
Tooth: corrupt the opaque index and the descriptor argument order -- separately; treat a
boxed payload as inline.`)
    : (log('T2b skipped: T2a not green'), { id: 'T2b', claim: null, verdict: { refuted: true, why: 'T2a not green' } })

  t3 = ok(t2b) ? await milestone('T3', 'Generics', CHAIN() + `
Construct and own the key-path forms selected public APIs require, and generate ordinary
subscript getter and setter calls. Coroutine-only subscripts REMAIN REFUSED -- the fixture
refuses "unsupported accessor _read" (1) today and that must stay a named refusal.

The fixture refuses the key-path case as "key-path: key path parameter; its accessors are
local symbols and the value is runtime-built".

Tooth: swap root/value metadata; change a key-path component; call the setter entry as a
getter; route a coroutine accessor as an ordinary call.`)
    : (log('T3 skipped: T2b not green'), { id: 'T3', claim: null, verdict: { refuted: true, why: 'T2b not green' } })

  await checkpoint('Generics', ['T1', 'T2a', 'T2b', 'T3'])
}

// ---------------------------------------------------------------------------
// Callbacks. Serial, and split: the trampoline catalogue and the generated
// closure surface fail in different ways and deserve separate teeth.
// ---------------------------------------------------------------------------

phase('Callbacks')

const c1a = await milestone('C1a', 'Callbacks', CHAIN() + `
SLICE 1 OF 2 of ROADMAP C1 (nonescaping closures), NOT the completion document's C1.

Represent native thick closures as function/context pairs and add CHECKED-IN reverse
trampolines for the finite signature catalogue. Generation of closure parameters and
returns is C1b -- this slice is the representation and the trampolines.

HARD-WON HAZARD, read before writing any trampoline: a tail-jumping Go asm trampoline can
hand Swift a Go pointer in a callee-saved register. Commit 9beda62 "swiftui: preserve R27
across Swift callback trampolines" and docs/specs/trampoline-mutation-2026-08-13.md plus its
followup are the precedent. Do not rediscover this the expensive way.

Tooth: zero the context; swap function and context; clobber a callee-saved register across
the trampoline. Each must fail in an ISOLATED CHILD process.`)

const c1b = ok(c1a) ? await milestone('C1b', 'Callbacks', CHAIN() + `
SLICE 2 OF 2 of roadmap C1. Generate one synchronous closure parameter and one closure
return over C1a's representation. Panics must not unwind through Swift.

The fixture refuses these today as "callback-swift: function-type parameter; a Swift closure
is a function pointer and a context, and no reverse trampoline exists" (2) and
"closure-return: returns a function; Go cannot invoke it and its lifetime is unstated" (1).

Tooth: return through the wrong trampoline; allow a panic to escape; invoke a returned
closure after its owner is gone. Each must fail in an ISOLATED CHILD process.`)
  : (log('C1b skipped: C1a not green'), { id: 'C1b', claim: null, verdict: { refuted: true, why: 'C1a not green' } })

const c2a = ok(c1b) ? await milestone('C2ca', 'Callbacks', CHAIN() + `
SLICE 1 OF 2 of ROADMAP C2 (escaping callbacks), NOT the completion document's C2.

Add the BOUNDED, generation-safe callback registry plus Swift copy/destroy hooks for
escaping closure contexts. This slice is the registry and its lifetime rules; generated
call sites are C2cb. docs/specs/callbacks.md is prior art.

Gate: the registry is bounded, a generation number is never reused, entries release
EXACTLY ONCE after cancellation and after close, and lookups are REJECTED after close.
Tooth: remove the registry retain; reuse a generation number; omit destroy; exceed the
bound silently.`)
  : (log('C2ca skipped: C1b not green'), { id: 'C2ca', claim: null, verdict: { refuted: true, why: 'C1b not green' } })

const c2b = ok(c2a) ? await milestone('C2cb', 'Callbacks', CHAIN() + `
SLICE 2 OF 2 of roadmap C2. Generate Button-like and repeated asynchronous callbacks over
the C2ca registry. swiftui-t17-callback-routing-2026-08-08.md is prior art.

Gate: a callback survives the initiating call, may arrive on a FOREIGN THREAD, reenters Go
safely, and is rejected after close.
Tooth: invoke after close; deliver on a foreign thread without the registry lookup; drop a
repeated callback's re-arm.`)
  : (log('C2cb skipped: C2ca not green'), { id: 'C2cb', claim: null, verdict: { refuted: true, why: 'C2ca not green' } })

await checkpoint('Callbacks', ['C1a', 'C1b', 'C2ca', 'C2cb'])

// ---------------------------------------------------------------------------
// Concurrency. Serial: A2 builds on A1's completion path, and both need the
// callback registry to deliver anything back into Go.
// ---------------------------------------------------------------------------

phase('Concurrency')

const concStop = need('Concurrency', c2b)
let a1 = null, a2 = null
if (!concStop) {
  a1 = await milestone('A1', 'Concurrency', CHAIN() + `
Execute one non-actor async fixture from Go and deliver success and error completion with
NO custom Swift adapter and NO global-executor takeover. The fixture refuses it today as
"async: async signature" (1).

The reachability premise is docs/specs/concurrency.md:50-99;
docs/specs/executor-donation-2026-08-07.md and async-probe-2026-08-07.md are the prior
probes -- read all three, they record what was already measured and what was refused.
You add the async context to the plan.

Gate: completion reaches Go from the runtime-selected thread; result and error ownership
balances; cancellation completes; shutdown leaves no task and no callback registry entry.
Tooth: omit the x22/async context setup as measured; drop the completion wake; complete
twice; cancel without releasing.`)

  a2 = ok(a1) ? await milestone('A2', 'Concurrency', CHAIN() + `
Generate one actor-isolated call and one @MainActor call, and integrate main-thread
execution with the EXISTING SwiftUI pump without focus activation. The fixture refuses the
actor case today as "actor-isolated: actor-isolated declaration" (1).

docs/specs/s2-lifecycle-2026-08-13.md and swiftui-t34-visible-host-2026-08-09.md describe
the pump you must integrate with rather than replace.

Gate: concurrent actor calls preserve Swift ordering; a suspending call admits reentry
exactly as Swift does; main-actor work executes on the main thread; cancellation and
shutdown pass.
Tooth: run the main-actor call on a worker; bypass actor enqueue; prohibit valid reentry;
stop the pump without its wake event.`)
    : (log('A2 skipped: A1 not green'), { id: 'A2', claim: null, verdict: { refuted: true, why: 'A1 not green' } })

  await checkpoint('Concurrency', ['A1', 'A2'])
}

// ---------------------------------------------------------------------------
// Generator. G1 owns swiftinterface, G2 owns the generated package. They are
// logically independent but run SERIALLY for the same shared-worktree reason as
// Dispatch: G2's gate regenerates and diffs the whole output tree, which cannot
// be distinguished from G1's in-flight parser edits.
// ---------------------------------------------------------------------------

phase('Generator')

const g1 = await milestone('G1', 'Generator', CHAIN() + `
Complete interface and symbol model. Retain protocol, associated type, generic requirement,
ownership, isolation, availability, opaque-result, extension, accessor and interface-header
facts in swiftinterface.

AVAILABILITY AND INTERFACE-HEADER FACTS ALREADY LANDED as commits f41e814 and 2e5da89 and
count toward this gate. Read swiftinterface/header.go and swiftinterface/availability.go
and EXTEND that work; do not redo it. Header.Validate already refuses on provenance,
architecture, platform (macos and macosx are the same platform; arm64e is genuinely
different and correctly refused), module mismatch and missing library evolution.

Add symbol forms ONLY when a compiled fixture and the demangler pin them. A guessed symbol
form is exactly the failure this milestone exists to prevent -- and it has already happened
once here: the parameter-list parser guessed, and froze 'parameter 0 has type "never"' into
the ledger. TestParseAnchorsParametersAfterTheName is that regression's tooth; keep it.

Gate: the complete 252-declaration B0 fixture and the selected SDK inputs parse
deterministically, and every accepted call plan traces each symbol and each hidden argument
back to a retained source fact.
Tooth: delete each retained fact from the on-disk input in separate tests; acceptance must
change to a NAMED REFUSAL, never to a guessed default.`)

const g2 = await milestone('G2', 'Generator', CHAIN() + `
Generated library contract. This subsumes the superseded completion document's C3 (explicit
generated Open) and C4 (deterministic owned output).

Emit an explicit library/runtime handle, typed owned and borrowed wrappers, an explicit
Close, a compatibility manifest, a deterministic owned-output manifest, and generated
differentials for roadmap B1 through A2.

Section 8 of the spec is the API contract: constructors return an owned value and an error;
Close is idempotent; methods on zero or closed values return an error WITHOUT entering
Swift; borrowed views name their owner and cannot be retained beyond it; values are not
safe for concurrent use unless the generated type says so.

Gate: import performs no image load and no panic; a missing image, symbol or version
returns an error; two handles share neither symbols nor values; regeneration removes ONLY
owned stale files.
Tooth: restore init-time loading; resolve a symbol globally; use a value after handle close;
seed both an owned and an unowned stale file -- the owned one must be removed and the
unowned one must survive.`)

await checkpoint('Generator', ['G1', 'G2'])

// ---------------------------------------------------------------------------
// SwiftUI. Serial against the M0 manifest, IN THE SIBLING REPOSITORY.
// ---------------------------------------------------------------------------

phase('SwiftUI')

const SWIFTUI = () => CHAIN() + `
THIS MILESTONE CHANGES ${SIBLING}, a separate git repository, plus whatever generator
support it needs in ${SWIFTGO}. Work that lands only in ${SWIFTGO} does not move the M0
manifest and does not satisfy this gate.

Measured against the roadmap M0 manifest in package internal/census: frozen sibling commit
9360e261, root 452 rows, 10 overlays totalling 427, 879 rows overall. Every row you
implement is a row in that manifest. No row may be silently removed or reclassified, and
the word "full" is BINARY against it -- never an estimate, never a percentage you computed
any other way. Report the row count you moved, read back from the manifest.
`

const swiftuiStop = need('SwiftUI', g2)
let s6 = null
if (!swiftuiStop) {
  await milestone('S1', 'SwiftUI', SWIFTUI() + `
Replace hand-written symbol constants for text, images, shapes, basic controls, simple
modifiers and AnyView erasure with GENERATED call plans.
Gate: the named root examples render the same semantic and accessibility tree and the same
snapshots, and the old custom bridge is ABSENT for these rows. Accepted SwiftUI identities
are pinned.
Tooth: swap two modifier symbols; use wrong-order generic metadata; omit one value destroy.`)

  await milestone('S2', 'SwiftUI', SWIFTUI() + `
Generate stacks, groups, conditionals, tuples, dynamic collections, builders expressed as
Go composition, and identity/key-path inputs, using the EXISTING SwiftUI generic types.
swiftui-t18-nested-composition, t23-foreach, t29-keyed-foreach and t36-foreach-growth are
the measured prior art.
Gate: empty, one, many, mixed, growing, shrinking, duplicate-key and replacement trees match
the Swift oracle and survive repeated teardown.
Tooth: use the wrong tuple metadata; reuse a child after consume; corrupt collection
identity; skip a growth element.`)

  await milestone('S3', 'SwiftUI', SWIFTUI() + `
Implement Go-owned typed state and generated Binding<Value> closures for ALL M0 state value
classes, plus text editing, toggle, picker, slider, stepper, focus and validation callbacks.
swiftui-t22-binding, t28-binding-values, t30-binding-toggle and t27-state-graph are prior art.

Gate: programmatic set, PHYSICAL USER EDIT, Swift-to-Go callback, Go-to-Swift replacement,
selection, focus, close and post-close rejection pass for every selected value class.
Physical means macOS accessibility or real input against an ordinary production build --
programmatic callback invocation alone is NOT sufficient (spec section 5.3).
axmcp is available for driving and reading the UI; use it to self-verify rather than asking
a human to look at the screen. If axmcp is disconnected, ask for a reconnect and report
status "partial" -- do NOT substitute a programmatic callback and call the gate green.
Tooth: bypass invalidation; swap get/set contexts; suppress a callback; reuse a closed
registry entry; mutate without a generation change.`)

  await milestone('S4', 'SwiftUI', SWIFTUI() + `
Add navigation paths, sheets, alerts, popovers, menus, environment values, preferences,
transactions and animations required by M0.
Gate: representative multi-step examples observe presentation, dismissal, environment
propagation, navigation mutation, animation completion and restoration through accessibility
or state readback.
Tooth: route a dismissal to the wrong presentation; drop an environment value; reverse a
navigation update; remove animation completion.`)

  await milestone('S5r', 'SwiftUI', SWIFTUI() + `
This is ROADMAP S5, NOT the completion document's S5.

Replace project-owned Swift app delegates with Go/AppKit lifecycle plus direct SwiftUI
hosting, and implement the selected windows, settings, menu-bar, commands, document or
scene behavior, and accessibility modifiers.

Retained prior evidence, read all of it: docs/specs/s5-local-reverify-2026-08-14.md,
s5-compatibility-handoff-2026-08-13.md, s2-lifecycle-2026-08-13.md,
swiftui-t34-visible-host-2026-08-09.md and swiftui-t35-demo-hardware-input-2026-08-09.md.

Gate: ORDINARY PRODUCTION APPLICATIONS cover launch, multiple windows, menu commands,
activation-independent automated lifecycle gates, accessibility actions and readback, quit
and teardown on the selected OS matrix.
Tooth: wrong command routing; wrong window ownership; lost wake event; early host release;
missing accessibility attribute.`)

  await checkpoint('SwiftUI slices', ['S1', 'S2', 'S3', 'S4', 'S5r'])

  // S6 is a parity CLOSE, not a slice: "port every remaining root row" is unbounded
  // until the manifest says it is zero. Iterate in manifest-moving batches and stop
  // when the manifest stops moving -- then report the residue plainly rather than
  // reclassifying rows to let the gate pass.
  let round = 0
  let lastRemaining = null
  while (round < 6) {
    round++
    const r = await milestone(`S6-round${round}`, 'SwiftUI', SWIFTUI() + `
ROOT PARITY CLOSE, round ${round}. ${lastRemaining === null
      ? 'First, read the M0 manifest and report exactly how many of the 452 root rows are unimplemented.'
      : `The previous round reported ${lastRemaining} unimplemented root rows.`}

Port as many remaining root rows and root examples as you can land WITH TEETH in this turn.
Do not attempt all 452 in one turn and do not claim rows you did not exercise. Report the
unimplemented row count read back from the manifest at the START and at the END of your
turn, in the denominators field, as "start=N end=M".

Only when the count reaches ZERO: remove root bridge loading and the Swift build fallback,
and confirm the bridge directory is ABSENT.

Gate for the final round only: the root manifest is 100% implemented (all 452 root rows),
all examples pass, the bridge directory is absent, and artifact inspection passes. If ANY
row remains unresolved the gate is RED and the word "full" is NOT claimed -- report the
unresolved rows plainly rather than reclassifying them into a category that lets the gate
pass.
Tooth: restore one bridge symbol dependency; skip one example; remove one manifest row.`)
    s6 = r
    const m = /end\s*=\s*(\d+)/i.exec(r.claim?.denominators ?? '')
    const remaining = m ? Number(m[1]) : null
    log(`S6 round ${round}: remaining root rows ${remaining ?? 'UNREPORTED'}`)
    if (remaining === 0) break
    if (remaining !== null && remaining === lastRemaining) {
      log(`S6 stalled at ${remaining} unimplemented root rows; stopping the parity loop.`)
      break
    }
    lastRemaining = remaining
    await checkpoint(`S6 round ${round}`, [`S6-round${round}`])
  }

  await checkpoint('SwiftUI', ['S6'])
}

// ---------------------------------------------------------------------------
// Apple frameworks. Independent of each other, serial for the shared-worktree
// reason; F2 additionally needs G1's parser.
// ---------------------------------------------------------------------------

phase('Apple')

const f1 = await milestone('F1', 'Apple', CHAIN() + `
Apple framework closure. Generate and RUN the roadmap F0 CryptoKit scenario (18-declaration
closure) and CoreML scenario (15-entry closure) through the SAME planner and runtime with NO
module-specific ABI code. The selection is frozen in commit 3c6c3f8 and
docs/specs/f0-apple-selection-2026-08-14.md; read it and generate exactly what it names.

Gate: both consumers are cgo-disabled, match Swift, balance ownership, publish complete
censuses, and have no custom Swift artifact. The selected scenarios must stop being
0-accepted; the surrounding module censuses (CryptoKit 527, CoreML 383) keep their
denominators and their generation_refusal reasons.

Tooth: rename each fixture-isomorphic module; corrupt one value witness; remove one symbol;
swap one selected type. Each must fail WITHOUT you adding a module exception -- if making a
tooth pass requires a module-name branch in the ABI engine, that branch is itself the
failure (spec section 5.2, "no module exceptions").`)

const f2 = ok(g1) ? await milestone('F2', 'Apple', CHAIN() + `
SDK-wide accounting. Discover EVERY public .swiftinterface in the selected macOS SDK, parse
it, classify it, and emit per-module and aggregate reports. Generating every accepted
declaration is NOT required for this accounting gate.

The existing census machinery is cmd/swiftgo/census.go; GENERALIZE it rather than starting
over. It already handles the recorded tension you must preserve: SDK interfaces are
arm64e-apple-macos27.0, which generation correctly refuses, while the census still counts
them and publishes the refusal as generation_refusal. Losing a denominator to a single
error is the failure mode this gate exists to prevent.

Gate: every discovered input has provenance, exact indexed accounting, a stable reason
histogram, and deterministic replay. A parser failure is reported as MODULE FAILURE, never
as zero declarations.
Tooth: truncate one interface; remove one header; duplicate one declaration index; change
discovery order. The first three must fail; the fourth must PRESERVE OUTPUT BYTES EXACTLY.`)
  : (log('F2 skipped: G1 not green'), { id: 'F2', claim: null, verdict: { refuted: true, why: 'G1 not green' } })

await checkpoint('Apple', ['F1', 'F2'])

// ---------------------------------------------------------------------------
// Release candidate. Requires a clean candidate, which only exists because the
// checkpoints above committed. If the last checkpoint did not commit, R1 cannot
// run and saying otherwise would be the exact dishonesty this run guards against.
// ---------------------------------------------------------------------------

phase('Candidate')

const ledger = done.map(r =>
  `${r.id}: ${r.claim?.status ?? 'unknown'}${r.verdict?.refuted ? ` [REFUTED: ${r.verdict.why}]` : ''}`).join('\n')

const lastCheckpoint = checkpoints[checkpoints.length - 1]
if (!lastCheckpoint?.committed || lastCheckpoint?.clean === false) {
  log(`R1 cannot run: no clean candidate. Last checkpoint: ${lastCheckpoint?.detail ?? 'none'}`)
  return {
    stoppedAt: 'R1 precondition',
    why: 'R1 requires a clean candidate and the final checkpoint did not produce one',
    milestones: done.map(r => ({ id: r.id, status: r.claim?.status, refuted: !!r.verdict?.refuted })),
    checkpoints,
  }
}

const r1 = await agent(`${RULES}

MILESTONE: roadmap R1, generic release candidate.

Milestone ledger from this run (Foundation and B1 landed before it and are committed):
${ledger}

Run ALL generic, SwiftUI, Apple-framework, compatibility, artifact, mutation and OS-matrix
gates from a clean candidate, in BOTH repositories, and publish the support envelope and
the refusal ledger.

Gate: section 5 is green; roadmap M0 root parity is 100% of 452 rows; F1 is green; F2
accounting is complete; no binary is staged; every evidence path and input is reproducible.
Tooth: delete one result; alter one denominator; insert one custom dylib; omit one OS row --
candidate validation must fail on each.

KNOWN EXTERNAL BLOCKER: the runtime matrix requires at least TWO arm64 macOS rows (K=2)
named by product version, build, hardware, SDK, Swift runtime and Go version. Only one row
exists on this machine. You CANNOT satisfy this by relabelling the single row, by simulating
a second row, or by weakening the requirement. If no second runner has been supplied, R1 is
BLOCKED: report status "blocked", publish everything else, and name the missing input
precisely.

DO NOT tag, release, or describe the project as complete. Cut D is the only completion and
it requires this gate to be genuinely green. Do not describe the narrow operation set as
swiftgo complete under any circumstances.

Write docs/specs/r1-candidate-2026-08-14.md with the full refusal ledger and support envelope.`,
  { label: 'R1', phase: 'Candidate', schema: RESULT, effort: 'high' })

done.push({ id: 'R1', claim: r1, verdict: await verify('R1', r1, 'Candidate') })

const refuted = done.filter(r => r.verdict?.refuted).map(r => r.id)
const notGreen = done.filter(r => r.claim?.status !== 'green').map(r => `${r.id}=${r.claim?.status ?? 'unrun'}`)
const uncommitted = checkpoints.filter(c => !c.committed).map(c => c.phase)

log(`run complete: ${done.length} milestones; refuted: ${refuted.join(', ') || 'none'}; not green: ${notGreen.join(', ') || 'none'}`)

return {
  landedBeforeThisRun: ['B0', 'C5-C6-Q1', 'M0', 'F0', 'B1'],
  milestones: done.map(r => ({
    id: r.id,
    status: r.claim?.status,
    refuted: !!r.verdict?.refuted,
    why: r.verdict?.why,
    gate: r.claim?.gate,
    denominators: r.claim?.denominators,
    blockers: r.claim?.blockers,
  })),
  checkpoints,
  refuted,
  notGreen,
  uncommitted,
  // Cut D is completion. It requires every milestone green, nothing refuted, and every
  // phase actually committed -- a green run over an uncommitted tree is not a candidate.
  cutD: refuted.length === 0 && notGreen.length === 0 && uncommitted.length === 0,
}
