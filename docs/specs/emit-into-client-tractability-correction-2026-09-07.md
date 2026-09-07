# The emit-into-client refusal loses its attribute

This corrects SwiftGo `8373bd1bf69aa162f7f294ee09340830bbae4b01`'s
`emit-into-client` tractability basis. The raw refusal and `reachabilityFor`
remain unchanged. The classifier's refusal rule is unchanged.

**SOURCE-REFUTED:** extending the ordinary `@_alwaysEmitIntoClient` linkage
mechanism to `@backDeployed`. The emitter gives both attributes one reason at
`swiftinterface/swiftinterface.go:2824-2827`: "body is emitted into the client;
no ABI symbol exists to call". The retained detail format omits attributes,
so that reason cannot recover which attribute caused the refusal.

At Swift compiler source `0b01a01b4eac3d56c2c29d4686fb191762d0d2b7`:

- `lib/SIL/IR/SILDeclRef.cpp:528-529` assigns client-emitted linkage to a
  back-deployment thunk or fallback, identified by non-None
  `backDeploymentKind`. It does not assign that linkage to every original
  function carrying `@backDeployed`.
- `lib/SILGen/SILGen.cpp:1587-1598` emits the fallback and thunk.
  Lines 1640-1650 separately emit the original function.
- `lib/AST/Decl.cpp:2374-2445` recognizes explicit implementation export for
  always-client emission. The ordinary public original function uses Public
  linkage through `SILDeclRef.cpp:759-772`, and external/default visibility
  through `lib/IRGen/GenDecl.cpp:2338-2360`.
- `test/SILGen/back_deployed_attr_func.swift:8-41` explicitly expects non-ABI
  fallback/thunk entities and a separate original public function at its
  availability threshold. `test/IRGen/weak_import_back_deployed_attr.swift:12-22`
  expects the original symbol as weak below that threshold and ordinary above
  it. These source tests were **READ, NOT RUN** in this audit.

The ordinary AEIC function linkage fact is not refuted. The error is applying
it to a lossy refusal that also represents a different mechanism. The mixed
bucket becomes `ADDRESSABLE` under the Class contract's evidence default.
**UNMEASURED:** the attribute split, SDK symbol presence, target requirements,
and safe Go callability. This correction does not say all rows are back-deployed
or that every row can be bound. A future attribute-preserving measurement can
support a narrowly established AEIC subpartition. It must not infer attributes
from a reason that intentionally discarded them.

Retained modified-accd4ef corpus SHA-256:
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
Of 50,694 rows, 47,824 are refused with 3,626 reasons. Excluding 1,696
foreign-extension rows opaquely leaves 46,128 refusals and 3,439 reasons.
The complete literal emit-into-client population is 1,925 rows under one
reason: 1,050 properties, 571 functions, 303 initializers and one subscript.
Attributes are recorded in zero of 1,925 touched rows. This is a missing-field
count, not a zero count of either attribute subtype. Foreign scope is unresolved.
This retained measurement is not a new census of the repair commit.

Reproduce the bounded regression without an SDK scan:

```sh
SWIFTGO_EMIT_INTO_CLIENT_CORPUS=$HOME/tmp/claude-p0/census-detail-accd4ef.jsonl \
  GOMAXPROCS=4 GOWORK=off go test -count=1 -timeout 90m ./cmd/sdkcensus \
  -run '^TestEmitIntoClient'
```

In an isolated archive with the correction, both named tests passed with zero
skips. Restoring IMPOSSIBLE made both fail; suppressing the report caveat made
the corpus test fail. Each mutation was restored using `cp` and checked with
`diff -q`; both tests passed again. The live census parity exception has a
positive population guard and was compiled, not executed. No SDK scan, new
Swift build, runtime probe or frozen-fixture change occurred.

The audit stopped at this refutation. `obsoleted` and `not-a-callable` remain
unadjudicated. In particular, the six obsoleted rows' retained downstream
emit-into-client reason alone does not recover an AEIC attribute or certify
that mechanism for them.

Artifacts: `~/tmp/agent-collab/swiftgo/emit-mechanism-20260907-074417/`.
`reproduce.py` and `reproduction.log` retain exact source pins, hashes, excerpts
and complete touched rows. `green.jsonl`, `class-red.jsonl`, `report-red.jsonl`
and `restored.jsonl` retain focused test events.
