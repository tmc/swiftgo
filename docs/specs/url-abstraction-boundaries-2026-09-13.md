# Foundation URL abstraction boundaries

The remaining URL-family refusals fall into mechanisms that cannot be inferred
from a parsed symbol or a successful direct call.

| Mechanism | Representative identities | Direct ABI boundary | Adapter needed |
| --- | --- | --- | --- |
| Generics | `URL.withUnsafeFileSystemRepresentation`, `URL.FormatStyle.init` | unresolved type metadata, witness tables, or `ResultType` | a concrete specialization or an explicit callback contract with scoped lifetime |
| Codable | `URL.ParseStrategy.init(from:)`, `URL.FormatStyle.encode(to:)`, `URLResource.init(from:)` | throwing `any Decoder`/`any Encoder` existentials | a compiled Swift adapter with a documented format and error contract |
| Mirror/reflection | `URL.description`, `customMirror` and nested strategy metadata | reflection values and metatypes have no qualified Go representation | a copied, typed diagnostic result, never raw `Mirror` storage |
| Objective-C bridging | URL and URLComponents bridge entry points; resource identifier existentials | bridge hooks return `NSURL`/existential containers with object ownership | managed Objective-C wrappers, retain/release controls, and nil/foreign guards |
| Async | `URL.AsyncBytes.makeAsyncIterator`, `AsyncIterator.next()` | async context, iterator state, cancellation, and optional byte result | a Swift-owned task/stream adapter with cancellation and close semantics |
| Borrowed pointers | `URL.withUnsafeFileSystemRepresentation`, borrowed `Data`/`URL` arguments | pointer lifetime is scoped to a Swift closure; resilient values are borrowed | copy into owned Swift or Go storage inside the call and test post-call use |

The census keeps these rows refused even where a mangled symbol exists. A
future admission must name a concrete specialization or adapter, compile it,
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
