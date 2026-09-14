# FormatStyle owned-value getter probe

The generated Foundation fixture already has owned wrappers and static
constructors for `ComponentDisplayOption` and `HostDisplayOption`. Each
wrapper allocates metadata-sized storage, uses the value witness table for
destruction, and exposes `Size` and `Close`. This is sufficient evidence that
the constructor values have an ownership path. It is not evidence that the
generator can attach instance members to those values: the six admitted
declarations are static accessors, and their generated functions obtain type
metadata, allocate witness-table storage, and return an owned value. They are
not Swift initializers in the declaration group used by the receiver binder.

It does not qualify the refused description or hash getters. The generated
fixture registers only the six static constructor symbols and has no symbol
registration, plan, or wrapper method for either nested type's
`description.getter` or `hashValue.getter`. A plan cannot be inferred from the
existing static-property plans: the getter needs an initialized borrowed
resilient receiver and returns either an owned String or an Int.

The direct getters remain separately measured. Their symbols are:

```text
$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV11descriptionSSvg
$s10Foundation3URLV11FormatStyleV22ComponentDisplayOptionV9hashValueSivg
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV11descriptionSSvg
$s10Foundation3URLV11FormatStyleV17HostDisplayOptionV9hashValueSivg
```

Their conventions are:

```text
ComponentDisplayOption.description:
  (@in_guaranteed ComponentDisplayOption) -> @owned String
ComponentDisplayOption.hashValue:
  (@in_guaranteed ComponentDisplayOption) -> Int
HostDisplayOption.description:
  (@in_guaranteed HostDisplayOption) -> @owned String
HostDisplayOption.hashValue:
  (@in_guaranteed HostDisplayOption) -> Int
```

The existing native constructor controls establish descriptions and in-process
hash/equality behavior, but they do not test a generated getter call, closed
receiver rejection, foreign-handle rejection, String result ownership, or a
wrong-symbol mutant. The ABI is explicit enough to name a narrow future route
for `description`: attach a getter to an owned value produced by one of the
measured static constructors, using the existing two-word owned String result
plan. That route must be gated separately from the generic init-less
owned-value path; admitting every value with a refused initializer would
change the safety boundary for unrelated resilient types.

The required gate is still absent: it needs positive and Unicode/NUL String
controls, closed and foreign receiver rejection, repeated constructor/getter/
close lifetime cycles, and a wrong-symbol mutation. Until that generator-level
route and gate exist, the exact census refusals remain in force. No direct
fixture edit is made here.
