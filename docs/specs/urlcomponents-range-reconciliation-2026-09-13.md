# URLComponents range refusal reconciliation

The census has eight and only eight URLComponents range getter rows. Every
row has the same direct reason, `unsupported property type`, followed by the
receiver-level conformance note:

| Identity | direct reason | receiver reason |
| --- | --- | --- |
| `Foundation.URLComponents.rangeOfScheme.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfUser.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfPassword.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfHost.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfPort.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfPath.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfQuery.getter` | unsupported property type | receiver parent has inheritance or conformance |
| `Foundation.URLComponents.rangeOfFragment.getter` | unsupported property type | receiver parent has inheritance or conformance |

The direct reason is the binding boundary; the receiver note is not evidence
that any one range is specially blocked by its component name. All eight
share the exact result type `Swift.Range<Swift.String.Index>?` and the same
ABI measured in `docs/specs/urlcomponents-range-boundary-2026-09-13.md`:
`(@in_guaranteed URLComponents) -> Optional<Range<String.Index>>`.
The eight symbols remain distinct; the boundary spec records each symbol and
the direct SIL calls. A shared result shape does not imply one symbol or one
safe lowering.

The existing range boundary spec therefore covers every census identity. No
range row is missing a separate scalar or collection adapter. A future
adapter must convert Swift String.Index values while retaining the originating
Swift String, then expose a documented Go range (for example UTF-8 offsets)
with native and bridged-NSString storage, Unicode and percent-encoding,
mutation, nil/empty, and lifetime controls. Raw register values would be an
unsupported representation claim.

