# Tractability partition and deployment target

Measured 2026-09-06 in the checkout
`/Volumes/tmc/go/src/github.com/tmc/swiftgo` on m4max.local, macOS 26.6.2
(25G83), arm64, Swift 6.3.3, SDK MacOSX 26.5, target 26.0.
Baseline commit: `accd4efde6ad071ab65b869c9c6b5b5fb795c5fa`.
Item 2 is commit `db6a8e81922eee2699b84bfff590410e341facc4`.
The classifier was measured as uncommitted code on that baseline; the target
commit landed while the final gate was running, without changing its sources.
Exact candidate sources and Git blob IDs are retained in
`~/tmp/agent-collab/swiftgo/20260906-FD08D5CA-mutations/final-candidate/`.
This record accompanies the classifier commit, not a different worktree's code.

## Counts and corrections

The live census walks 147 frameworks and enumerates 50,694 declarations:
2,870 accepted and 47,824 refused, across 3,626 distinct refusal reasons.
The classifier covers all 47,824 refused rows:

| Class | Rows |
| --- | ---: |
| IMPOSSIBLE | 7,652 |
| OUT-OF-SCOPE, provisional pending item 1 | 3,903 |
| ADDRESSABLE | 36,269 |

The handoff candidate reproduced 7,705 / 3,903 / 36,216 after moving 153
introduced-later rows to ADDRESSABLE. The original brief expected
7,858 / 3,903 / 36,063 before that correction. There is one further correction:
all 53 `no-symbol` rows say `no declaration name`.

`swiftinterface.Classify` emits that reason when a parsed function has an empty
name, before any symbol lookup. Its comment and the operator-angle-bracket
parser test describe this failure mode. The candidate's claim that it had
searched an export table was false. A symbol search failure would be NOT-FOUND,
not impossible; these rows do not even establish a search. Their callability
is UNMEASURED, and their first blocker is naming/parsing. They are ADDRESSABLE
under the partition's conservative rule, without predicting acceptance.

`reachabilityFor` and `unreachableReasons` are unchanged. The independent
census verdict remains 7,858 unreachable. The reconciliation is:

    7,652 impossible + 153 introduced later + 53 nameless = 7,858

The 624 inlinable rows remain ADDRESSABLE. The source-backed linkage record
`inlinable-linkage-2026-08-07.md` distinguishes them from always-emit-into-client.
Its 39/700 apparent AEIC export matches were overload-name collisions, not
39 AEIC exports. The older `reachability.md` inlinable statement conflicts with
that later record; this append-only correction follows the linkage evidence.

## Deployment target

The retained baseline detail file is
`~/tmp/claude-p0/census-detail-accd4ef.jsonl`, SHA-256
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
All 1,658 unavailable rows split mechanically as follows:

- 1,495 unavailable on macOS and 4 unavailable on every platform.
- 153 introduced later: 2 in 26.1, 17 in 26.2, 133 in 26.4 and 1 in 26.5.
- 6 obsoleted in 15.0, all Charts buildPartialBlock rows.

The retained 26.5 detail file has SHA-256
`be699a84eeddca14b46fceae0eed4e818d382bca94981b4ff74accf2e262f571`.
Joining all 153 introduced-later baseline rows by `(framework, index)` touches
153 rows: 39 become accepted, 113 reach other non-unreachable blockers, and
1 reaches `deinitializer is not callable from Go`. None retain the
introduced-later refusal. The target knob clears the first blocker, not all
blockers. These artifacts were measured by the predecessor in the same checkout
at the baseline plus target changes and independently rejoined by the successor.

The retained 14.0 detail file has SHA-256
`95bef62e1ede363b68d23b7c82cb7a9cf664320d0dda18507ef508b812979a0d`.
Joining all 6 obsoleted rows touches 6 rows, and every one becomes
emit-into-client. Their impossible classification rests on that downstream
linkage mechanism, not on the word obsoleted.

The live ClassKitUI gate independently touches 19 declarations at each target:
accepted 0 → 2, refused 19 → 17, introduced-later 9 → 0. Replacing the generator's
`MinimumMacOS: r.Target` with the constant `"26.0"` was observed failing this
gate: introduced-later stayed 9 and accepted stayed 0.

## Mutation evidence

All mutations used scratch copies under
`~/tmp/agent-collab/swiftgo/20260906-FD08D5CA-mutations/`, with backup copies and
`diff -q` restoration. The original scratch base is detached `accd4ef` plus the
four handoff census files. These are mutation tests, not program measurements.

| Mutation | Observed failure |
| --- | --- |
| inlinable → IMPOSSIBLE | Both census gates, 624 affected rows |
| deployment-target → IMPOSSIBLE | Both census gates, 153 affected rows |
| loose `parameter ` rule | Invented-reason gate |
| blank async decision quote | Citation gate; only 2 of 3 verified |
| rename a mechanism without changing its rules | Rule-to-mechanism gate |
| no-symbol → IMPOSSIBLE in corrected candidate | Nameless-declaration gate |
| constant target 26.0 | Deployment-target gate |

The loose-rule arm was also rerun by replacing a tight rule, not just adding a
broad one. The invented-reason gate first demonstrates the old rules absorbing
all seven probes, then requires the new classifier to refuse all seven.

A CLI failure-path probe substituted one invented refusal for the SDK result;
the report printed one unclassified row and exited nonzero. This synthetic
probe is not a census. Its first attempt used the physical `/Volumes/...` path
in a Go overlay while Go compiled the lexical `/Users/tmc/go/...` path. The
mutation did not apply, a real census ran, and the probe assertion failed.
That attempt is retained as `unknown-cli-overlay-missed.log`, not counted as a
mutation success. Using the path from `go env GOMOD` applied the substitution
and produced the expected failure in `unknown-cli.log`.

The final unmutated package run passed all tests and examples in 153.061s.
It classified 47,824/47,824 rows and compared all 3,626 distinct reasons,
printing `7652 + 153 + 53 = 7858`. The log is `census-green.log` in the
retained mutation directory.

Reproduce the package gates with:

```sh
GOWORK=off CGO_ENABLED=0 GOMAXPROCS=4 go test -count=1 -timeout 90m ./cmd/sdkcensus -v
```

The two census gates share one fresh SDK walk per test process; subsequent
invocations perform a new walk. Unknown or conflicting rules remain
unclassified and make the command fail. No default class absorbs them.

## Item 1 remains escalated

The 1,696 foreign-module-extension rows comprise 624 declared in SwiftUI or
SwiftUICore and 1,072 elsewhere. This join was independently repeated over all
1,696 rows. The cited decision explicitly scopes itself to SwiftUI framework
binding; a quote-presence test does not decide whether to broaden that scope.
The report therefore labels this classification provisional.

No scope decision is made here. With the nameless-row correction, the existing
provisional accounting is ADDRESSABLE 36,269. A SwiftUI-only reading would move
1,072 rows and yield 37,341, not move all 1,696. Neither number predicts binding
success. Items 2, 5 and the frozen-value probe do not depend on that decision.
