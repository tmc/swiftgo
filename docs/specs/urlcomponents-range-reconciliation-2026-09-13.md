# URLComponents range refusal reconciliation

The census has eight and only eight URLComponents range getter rows. Every
row has the same direct reason, `unsupported property type`, followed by the
receiver-level conformance note:

This remains the current generated Foundation census at package snapshot
728 accepted / 6008 refused / 6736 total (interface SHA-256
`576e8b754983055486e4e0d742bc67668b9396c47aa172f9cd1e37bc5e27b298`). The
following list is an identity-level audit, rather than a count inferred from
the property names in the interface.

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

Consequently this slice is documentation-only at the current generator
boundary. There is no safe opt-in or generated route to stage until the
adapter contract is implemented and qualified; changing the census refusal
string or adding these names to a binding list would only turn the measured
unsupported result into an unmeasured representation.
