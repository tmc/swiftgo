# URLComponents `url(relativeTo:)` optional result

This slice binds the exact Foundation `URLComponents.url(relativeTo:)` entry
point. It accepts a resilient `URLComponents` receiver, a borrowed optional
`URL` argument, and an owned optional `URL` indirect result. The optional
storage is allocated from runtime metadata; no spare-bit representation is
assumed.

The Go method is emitted as `URL`, with an overload suffix when the receiver
already has a `Url` name. `nil` constructs `Optional.none`; a nonnil base is
copied into `Optional.some` and checked against the same library handle. Both
temporary optionals are destroyed on every return path.

Qualification at the 2026-09-12 SDK passed the native differential for
relative, absolute, nil-base, and invalid-component cases, 5,000 repeated
calls with a zero malloc-zone block delta, and all 19 admission mutants. The
focused gate is `TestURLComponentsURLGate`; its mutation receipt is
`TestURLComponentsURLMutationTeeth`.

This does not widen optional-result support generally. Other optional URL
methods, failable initializers, bookmark routes, and generic or throwing
methods retain their existing identity-specific gates.
