# Foundation URL abstraction boundaries

The remaining URL-family refusals fall into mechanisms that cannot be inferred
from a parsed symbol or a successful direct call.

| Mechanism | Representative identities | Direct ABI boundary | Adapter needed |
| --- | --- | --- | --- |
| Generics | `URL.withUnsafeFileSystemRepresentation`, `URL.FormatStyle.init` | unresolved type metadata, witness tables, or `ResultType` | a concrete specialization or an explicit callback contract with scoped lifetime |
| Codable | `URL.ParseStrategy.init(from:)`, `URL.FormatStyle.encode(to:)`, `URLResource.init(from:)` | throwing `any Decoder`/`any Encoder` existentials | a compiled Swift adapter with a documented format and error contract |
| Reflection-adjacent extension members | `URLComponents.customMirror`, `URLQueryItem.customMirror`, `URLRequest.customMirror`; nested strategy `description` members | the census refuses these as extension members with conformance, before any `Mirror` value is lowered | first lift or qualify the extension-conformance route; only then define a copied, typed diagnostic result for genuinely reflective storage |
| Objective-C bridging | URL and URLComponents bridge entry points; resource identifier existentials | bridge hooks return `NSURL`/existential containers with object ownership | managed Objective-C wrappers, retain/release controls, and nil/foreign guards |
| Async | `URL.AsyncBytes.makeAsyncIterator`, `AsyncIterator.next()` | async context, iterator state, cancellation, and optional byte result | a Swift-owned task/stream adapter with cancellation and close semantics |
| Borrowed pointers | `URL.withUnsafeFileSystemRepresentation`, borrowed `Data`/`URL` arguments | pointer lifetime is scoped to a Swift closure; resilient values are borrowed | copy into owned Swift or Go storage inside the call and test post-call use |

The census keeps these rows refused even where a mangled symbol exists. The
plain `URL.description`, `URL.debugDescription`, `URLComponents.description`,
and `URLQueryItem.description` identities are accepted and are not examples
of this boundary. The refused `customMirror` and nested-strategy description
rows carry the recorded extension-conformance shape reason; they do not yet
demonstrate an unqualified `Mirror` representation.

A future admission must name a concrete specialization or adapter, compile it,
compare native semantics, and exercise negative controls for missing metadata,
wrong witness, closed storage, cancellation, or use-after-scope. A generic
signature, wrapper source file, or parser classification is not runtime
qualification.

The Codable identities are currently recorded as extension members before the
existential mechanism is reached. For example, `URL.ParseStrategy.init(from:)`
is reported with the nested-extension refusal string, while its underlying
boundary is the throwing `any Decoder` argument. The table names that
underlying mechanism; it does not rewrite the census reason or claim that
extension membership has already been lifted.
