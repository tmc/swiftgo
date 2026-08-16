export const meta = {
  name: 'roadmap-b0',
  description: 'B0: expanded fixture catalogue and machine-readable plan ledger',
  phases: [
    { title: 'Catalogue', detail: 'enumerate call-plan classes and current coverage' },
    { title: 'Build', detail: 'ledger tool and expanded fixture, in parallel' },
    { title: 'Freeze', detail: 'teeth, re-pinned denominators, full suite' },
  ],
}

const REPO = '/Volumes/tmc/go/src/github.com/tmc/swiftgo'
const RULES = `
Repository rules you MUST follow:
- Go style is Russ Cox style: minimal interfaces, stdlib patterns, no backwards-compat hacks,
  table-driven tests, concise factual comments. No marketing prose.
- Never write go.sum directly. Never stage binary files. DO NOT create git commits.
- Temporary files go under ~/tmp/, never /tmp.
- Docs use evidence tags [PROVED] / [READ: path:lines] / [INFERRED]. An untagged technical claim
  is unsupported and must not be written.
- Mutation teeth in this repo look like: mutations := []struct{ name, old, new string }; the test
  FAILS if old is absent ("this mutation never applied and proves nothing"); the artifact is read
  back from disk; the test FAILS if the differential passed.
- Build constraints are //go:build darwin && arm64.
- Run: go build ./... ; go vet -unsafeptr=false ./... ; gofmt -l <dirs>
Working directory: ${REPO}
The governing spec is docs/specs/generic-interop-roadmap-2026-08-14.md (untracked but present).
`

const CATALOGUE = {
  type: 'object',
  required: ['classes', 'notes'],
  properties: {
    notes: { type: 'string' },
    classes: {
      type: 'array',
      items: {
        type: 'object',
        required: ['id', 'description', 'milestone', 'covered', 'swiftDeclaration', 'expectedVerdict'],
        properties: {
          id: { type: 'string', description: 'stable short id, e.g. arg_int_register' },
          description: { type: 'string' },
          milestone: { type: 'string', description: 'roadmap milestone that admits it: B1,B2,B3,B4,D1,D2,T1,T2,T3,C1,C2,A1,A2' },
          covered: { type: 'boolean', description: 'true if a fixture declaration already exercises this class today' },
          existingDecl: { type: 'string', description: 'name of the existing fixture declaration, if covered' },
          swiftDeclaration: { type: 'string', description: 'the public Swift declaration to add if not covered; empty if covered' },
          expectedVerdict: { type: 'string', enum: ['accepted', 'refused'], description: 'what B0 expects TODAY, before eligibility widens' },
          expectedReason: { type: 'string', description: 'for refused: the stable reason substring expected today' },
        },
      },
    },
  },
}

phase('Catalogue')
const cat = await agent(`${RULES}

You are scouting milestone B0 of the roadmap. Read docs/specs/generic-interop-roadmap-2026-08-14.md
sections 5.1 and 6 (the milestone table) carefully, then read internal/fixture/fixture.swift,
swiftgen/swiftgen.go, swiftinterface/*.go, swiftcall/, swiftruntime/ and
swiftgen/swiftgen_darwin_test.go.

Produce the complete catalogue of CALL-PLAN CLASSES that B0 must cover: "one fixture declaration
for every currently claimed and planned call-plan class". Planned classes come from milestones
B1-B4, D1-D2, T1-T3, C1-C2, A1-A2 and the 5.1 gate table (integer, float, vector, packed stack,
aggregate, indirect, self/metatype, context, witness, error, task, return cutovers; trivial and
non-trivial structs, tuples, enums, Optional, String, Array, Dictionary, class references,
existentials, opaque values; generics; dispatch forms; selectors and blocks; closures; errors;
concurrency).

For each class say whether internal/fixture/fixture.swift ALREADY has a declaration exercising it
(name it), and if not, give the exact public Swift declaration text to add. Declarations must
compile under swiftc -language-mode 5 -enable-library-evolution as part of the existing fixture
module, and must be deterministic and self-checking-friendly (pure functions of their arguments
where possible).

Critically: state the expected verdict TODAY for each new declaration. B0 does not widen
eligibility, so nearly every new declaration must be REFUSED with an existing stable reason.
Read the actual refusal reasons swiftgen emits (grep the reason strings in swiftgen/swiftgen.go)
and use those exact substrings -- do not invent reasons. If you are unsure a given new declaration
would be refused rather than accidentally accepted, say so in notes.

Do not edit any file. Return the catalogue only.`, { schema: CATALOGUE, effort: 'high' })

log(`catalogue: ${cat.classes.length} classes, ${cat.classes.filter(c => !c.covered).length} need new declarations`)

phase('Build')
const CATALOGUE_JSON = JSON.stringify(cat, null, 2)

const built = await parallel([
  () => agent(`${RULES}

You are implementing HALF of milestone B0: the machine-readable PLAN LEDGER.

The roadmap says B0 must "generate a machine-readable ledger before changing eligibility" and its
gate is: "The new exact denominator, identity list, and reason histogram are read back from disk;
every declaration is indexed once."

Implement the ledger. Design notes:
- swiftgen already emits conformance.json with total/accepted/refused, index and identity per
  declaration. The ledger is the FROZEN, checked-in expectation of that accounting for the fixture
  module: exact total, the ordered identity list, the per-declaration expected verdict, and the
  reason histogram (reason -> count).
- Add a "swiftgo ledger" mode: it should be able to WRITE the ledger from a generated
  conformance.json, and CHECK a conformance.json against a checked-in ledger, reporting the exact
  first divergence (missing index, duplicate index, changed identity, changed verdict, changed
  histogram bucket). Follow the shape of cmd/swiftgo/census.go. Prefer extending cmd/swiftgo with a
  new subcommand file cmd/swiftgo/ledger.go plus the comparison logic in a package the tests can
  call directly (swiftgen is the natural home).
- The comparison must be total: it must fail if the conformance has an index the ledger lacks AND
  if the ledger has one the conformance lacks. accepted+refused==total and index-uniqueness are
  checked on both sides.
- Deterministic output: stable key order, newline-terminated, no timestamps.
- Update the cmd/swiftgo package doc and usage strings.

Write unit tests for the comparison logic (table-driven, in swiftgen) covering: identical, missing
index, duplicate index, changed identity, verdict flip, histogram drift.

Do NOT touch internal/fixture/fixture.swift -- another agent is editing it concurrently. Do not
generate or check in the fixture ledger file itself; a later step does that once the expanded
fixture exists. Do not create git commits.

Run: go build ./... && go vet -unsafeptr=false ./... && gofmt -l cmd swiftgen && go test ./swiftgen/ -run Ledger -v

Report: files added/changed, the exact ledger JSON schema you chose (field names), the CLI usage
lines, and the test output.`, { label: 'ledger-tool', phase: 'Build', effort: 'high' }),

  () => agent(`${RULES}

You are implementing the other HALF of milestone B0: the EXPANDED FIXTURE.

Here is the call-plan class catalogue produced by a scouting agent:

${CATALOGUE_JSON}

Add to internal/fixture/fixture.swift one public declaration for every class marked covered:false.
Rules:
- Group the additions by milestone with a short comment header per group naming the call-plan
  classes the group exercises. Match the existing file's comment style and naming conventions --
  read the file first and follow what is already there.
- The file must still compile. Verify by actually building it the same way the test harness does:
  find how internal/fixture/fixture.swift is compiled (grep the repo for fixture.swift and for
  swiftc invocations) and run that build yourself.
- B0 does NOT widen eligibility. Do not touch swiftgen, swiftinterface, swiftcall or swiftruntime.
  New declarations must flow through the existing classifier and come out refused with existing
  reasons.
- If a catalogue entry would not compile or is redundant with an existing declaration, drop it and
  say which and why in your report.

After adding, regenerate the fixture accounting and report the NEW EXACT NUMBERS: total
declarations, accepted count, refused count, and the full reason histogram, read from the generated
conformance.json on disk. Do not guess these -- run the generator. The previous numbers were
total 227 / accepted 58 / refused 169; they WILL change and the new ones are the B0 denominator.

The pinned expectations in swiftgen/swiftgen_darwin_test.go (TestGenerateFixture pins exact sorted
bound names, wantAccepted, and the ordered wantIdentities) will break. Re-freeze them to the new
observed values, but ONLY after confirming the accepted set is unchanged in membership -- if any
previously accepted declaration became refused, or any new declaration was accepted, STOP and
report it as a finding instead of re-pinning over it.

Do not create git commits.

Report: declarations added (count and ids), the new exact total/accepted/refused, the full reason
histogram, whether the accepted membership changed, and the build/test output.`, { label: 'fixture-expand', phase: 'Build', effort: 'high' }),
])

const [ledgerReport, fixtureReport] = built

phase('Freeze')
const freeze = await agent(`${RULES}

You are closing milestone B0. Two agents have landed work in the tree already:

LEDGER TOOL REPORT:
${ledgerReport || '(the ledger agent failed; inspect the tree to see what exists)'}

FIXTURE EXPANSION REPORT:
${fixtureReport || '(the fixture agent failed; inspect the tree to see what exists)'}

Your job:
1. Reconcile. Read what actually landed; do not trust the reports. Fix any conflict between the
   two changes.
2. Generate and check in the fixture ledger from the real generated conformance.json, at a path
   consistent with the repo's testdata conventions.
3. Write the B0 gate test: it must read the ledger and the freshly generated conformance.json BACK
   FROM DISK and assert the exact denominator, the identity list, the reason histogram, and that
   every declaration is indexed exactly once.
4. Write the B0 mutation teeth, exactly as the roadmap specifies: "Delete one declaration after
   recording the ledger and duplicate another index; both make exact accounting RED." Each tooth
   must fail if its mutation string is absent, must operate on a scratch copy (never mutate a file
   under version control in place -- a prior session learned this the hard way), and must fail if
   the check PASSED after mutation.
5. Run the full gates: go build ./... ; go vet -unsafeptr=false ./... ;
   gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime internal ;
   go test ./... (report every package line).
6. Write docs/specs/b0-fixture-ledger-2026-08-14.md recording: the frozen denominator, the class
   catalogue coverage table, the reason histogram, the gate, the teeth and their observed output.
   Use the [PROVED]/[READ]/[INFERRED] evidence tags. Every number must come from a command you ran.

Do NOT create git commits. Do not stage anything.

Report honestly: if a gate is RED, say so with the output. Report the frozen exact numbers, the
teeth output verbatim, and anything you could not finish.`, { effort: 'high' })

return { catalogue: cat.notes, classes: cat.classes.length, freeze }
