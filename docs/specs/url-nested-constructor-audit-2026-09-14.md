# URL nested constructor and value audit

This audit checks the nested URL-family rows whose refusal is naming,
extension-target lookup, or an unresolved accessor against the installed
MacOSX26.5 Foundation interface. It does not turn a native Swift call into a
Go admission.

## Component raw-value enum

`Foundation.URL.FormatStyle.Component` is declared in the interface as a
resilient nested `enum Component : Swift.Int` with eight cases. Its direct
symbols are:

```text
$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueAGSgSi_tcfC
(Int, @thin Component.Type) -> @out Optional<Component>
$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueSivg
(@in_guaranteed Component) -> Int
$s10Foundation3URLV11FormatStyleV9ComponentO11descriptionSSvg
(@in_guaranteed Component) -> @owned String
```

The native probe accepted raw values `1, 2, 4, 8, 16, 32, 64, 128` and
returned `nil` for `0, 3, 5, 6, 7, 100`. The corresponding descriptions were
`scheme`, `username`, `password`, `host`, `port`, `path`, `query`, and
`fragment`. The enum's observed size/stride/alignment is `1/1/1`, but that is
not a representation contract for this resilient type.

The census still refuses `rawValue`, `description`, and the failable raw-value
initializer. The initializer's reason is `receiver parent is not a resilient
struct`; the two accessors carry `property accessor is unresolved or
unsupported`. Those are distinct blockers. The five dependent display-option
constructors that take `Component` remain blocked by the missing Component Go
lowering. The existing raw-value boundary records the required invalid-value,
optional-result, and layout controls; this audit adds the observed
case-to-description mapping.

## VariableName has a usable native constructor, but not a complete route

The direct native routes measured by `swiftc -emit-silgen` are:

```text
$s10Foundation3URLV8TemplateV12VariableNameVyAGSScfC
(@owned String, @thin VariableName.Type) -> @out VariableName
$s10Foundation3URLV8TemplateV12VariableNameV11descriptionSSvg
(@in_guaranteed VariableName) -> @owned String
$s10Foundation3URLV8TemplateV12VariableNameV9hashValueSivg
(@in_guaranteed VariableName) -> Int
$s10Foundation3URLV8TemplateV12VariableNameV2eeoiySbAG_AGtFZ
(@in_guaranteed VariableName, @in_guaranteed VariableName,
 @thin VariableName.Type) -> Bool
```

The interface declares `init(_ key: Swift.String)` and the census accepts
the constructor and `hashValue` identity. `description` and `==` remain
separate refused identities. Native construction using ASCII, Unicode (`世界`), an
embedded NUL, and a 220-byte string showed exact `String` round trips,
`description` equality, and equality with a separately constructed copy. Hash
values were stable for repeated reads in one process; they are process-seeded
and are not cross-process expected values.

This does not qualify the remaining `==` identity: the census refusal is
`name is not spellable as a Go identifier`. The description getter is a separate extension identity refused as
`unsupported-shape: member of extension Foundation.URL.Template.VariableName;
extension target is missing or ambiguous`. A narrow Go adapter could reuse the accepted
constructor and hash representation, but it still needs a named equality
method, same-library and closed/foreign checks, borrowed argument lifetime
controls, and a wrong-symbol mutant. No global operator rename is justified.

## Template and Value remain constructor gaps

`URL.Template.init?(String)` is an indirect optional resilient result and is
refused as `unsupported-shape: member of extension Foundation.URL.Template;
extension target is missing or ambiguous`. `URL.Template.Value` has
`text`, `list`, and `associativeList` factories, but their extension target is
also refused as `unsupported-shape: member of extension
Foundation.URL.Template.Value; extension target is missing or ambiguous` (the
literal factories additionally carry `extension has conformance`). `Template` therefore has no accepted Go
constructor that can serve as a receiver path for its description, hash, or
operator rows, and `Value` has no accepted constructor for its corresponding
rows.

A native probe accepted the current Swift initializer for empty, plain, and
placeholder strings and canonicalized a malformed opening brace to a percent
escape. That behavior is a warning against treating a hand-written string
parser as an oracle: a Go route would need the exact Swift construction and
invalid/normalization cases, plus optional-result recovery and ownership
controls. The native constructor result alone does not qualify the generated
binding.

The current refusal ledger and the existing per-identity Template, Value, and
VariableName boundary specifications remain the source of truth for these
rows. No generator or census change is made by this audit.
