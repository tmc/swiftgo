# FormatStyle owned-value getter probe

The generated Foundation fixture already has owned wrappers and static
constructors for `ComponentDisplayOption` and `HostDisplayOption`. Each
wrapper allocates metadata-sized storage, uses the value witness table for
destruction, and exposes `Size` and `Close`. This is sufficient evidence that
the constructor values have an ownership path.

It does not qualify the refused description or hash getters. The generated
fixture registers only the six static constructor symbols and has no symbol
registration, plan, or wrapper method for either nested type's
`description.getter` or `hashValue.getter`. A plan cannot be inferred from the
existing static-property plans: the getter needs an initialized borrowed
resilient receiver and returns either an owned String or an Int.

The direct getters remain separately measured:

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
wrong-symbol mutant. Adding one of these methods therefore requires a
generator-level symbol/planning change plus a focused positive, closed,
foreign, lifetime, and negative control gate. No direct fixture edit is made
here; the current probe stops at the exact missing emitted route.

