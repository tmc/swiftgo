# URLComponents failable URL initializer boundary

`Foundation.URLComponents.init?(url:resolvingAgainstBaseURL:)` is one of the
remaining URLComponents identities outside the generated package. Its native
arm64e ABI is measured from Swift SIL:

```
$s10Foundation13URLComponentsV3url23resolvingAgainstBaseURLACSgAA0G0Vh_SbtcfC
(@in_guaranteed URL, Bool, @thin URLComponents.Type)
    -> @out Optional<URLComponents>
```

The URL argument is a borrowed pointer to resilient URL storage, the Bool is
the next integer argument, and the failable resilient result is written to the
indirect result buffer. The generated receiver path currently supports String,
scalar, and specifically measured optional-self parameters; it has no named
lowering for a non-optional resilient URL parameter. Refusing this initializer
is therefore a representation boundary, rather than evidence that its symbol
is absent.

The native differential control covers absolute URLs, relative URLs with a
base, both values of `resolvingAgainstBaseURL`, and paths. For example,
`../b?x=2` remains relative with `false` and resolves to
`https://example.com/b?x=2` with `true`; absolute URLs and `/absolute` retain
their spelling under both values. The same control constructs and destroys
2,000 optional URLComponents values across 1,000 cycles and reports checksum
`41500`, with no nil result or lifetime fault.

A qualifying Go route needs an explicit borrowed resilient-URL argument shape:
validate the source handle, pass its managed-value address, keep it alive over
the call, allocate the URLComponents optional result from metadata, inspect the
single-payload tag, and destroy both temporary optional storage and present
result exactly once. It also needs positive/negative URL and Bool differential
rows, nil and foreign/closed URL guards, and a repeated ownership control. The
current census refusal remains correct until those controls are implemented.
