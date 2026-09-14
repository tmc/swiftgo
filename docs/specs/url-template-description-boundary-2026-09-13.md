# URL.Template description boundary

Template's description getter remains refused; Value's description getter now
has an admitted owned-value text route. These rows were past different
boundaries:

```text
Foundation.ext:URL.Template.description.getter
Foundation.ext:URL.Template.Value.description.getter
```

`URL.Template.description` still carries
`unmeasured: property; no accessor symbol is mangled or called`. The nested
extension-target resolver recognizes both qualified receiver paths. Value's
getter is emitted on the owned result of `text(String)`. These are not
refusals of the returned String. A SILGen probe against the pinned interface
resolves both direct routes, even though the generator does not yet admit the
Template pair:

```text
$s10Foundation3URLV8TemplateV11descriptionSSvg
$s10Foundation3URLV8TemplateV5ValueV11descriptionSSvg
$s10Foundation3URLV8TemplateVyAESgSScfC
```

The Template getter convention is:

```text
(@in_guaranteed URL.Template) -> @owned String
```

The adjacent failable constructor is likewise visible to SIL but remains
refused at extension-target lookup:

```text
URL.Template.init(_:) : (@owned String, @thin URL.Template.Type)
  -> @out Optional<URL.Template>
```

That constructor is refused as `unsupported-shape: member of extension
Foundation.URL.Template; extension target is missing or ambiguous`. This is
the first blocker in the current generator path: because the extension target
does not resolve, `receiverMemberOf` returns no receiver and the declaration
never reaches the receiver-group admission pass. Adding its identity to
`FailableInitializers` alone therefore cannot admit it. If the qualified
extension target is resolved later, `failableInitializerAdmitted` still has to
accept the measured `(String)` parameter contract and the generated binding
must allocate and inspect an `Optional<URL.Template>` result.

It is a required prerequisite for a Go caller to obtain a Template value;
exposing a getter without one would leave no valid receiver construction path.
The optional result is an indirect, resilient nominal value whose metadata,
value-witness operations, and spare/tag representation have not been measured
for `URL.Template`. The existing URL and URLComponents failable routes do not
transfer merely because their optional payloads are also resilient structs:
they each have a measured metadata route, optional container, tag inspection,
payload move, and destruction sequence. No such route exists for Template in
the generated package.

A future narrow adapter could admit the constructor and getter together. It
would need, in order, a qualified nested nominal path and metadata symbol,
exact failable `(owned String, thin Template.Type) -> out Optional<Template>`
mangling, native valid/invalid and normalization rows, optional tag and
payload ownership controls, and a negative symbol-target control. The getter
then needs String-result ownership and embedded-NUL/Unicode controls, closed
and foreign receiver checks, and repeated construct/get/close lifetime cycles.
The positive path must retain a nonnil result until its description has been
read; a balanced loop alone would not qualify retained-result ownership. Until
those routes and the constructor's optional result are qualified, the Template
getter remains unmeasured despite its measurable String result ABI.

`URL.Template.VariableName.description` is now accepted after the nested
extension-target resolver was taught to use its qualified nominal path. Its
runtime String-result and receiver-lifetime controls remain a separate
qualification task. The Value text path is qualified separately; Template
still needs its own optional construction path.

## URL.Template.Value literal constructors (2026-09-14)

The three conformance-provided constructors remain separate refused identities:

```text
Foundation.ext:URL.Template.Value.init(stringLiteral: Swift.String)
Foundation.ext:URL.Template.Value.init(arrayLiteral: Swift.String...)
Foundation.ext:URL.Template.Value.init(dictionaryLiteral: (Swift.String, Swift.String)...)
```

The current census reason for each is exactly:

```text
unsupported-shape: member of extension Foundation.URL.Template.Value; extension has conformance
```

The `stringLiteral` identity is not interchangeable with the admitted `text(String)` factory: it is an extension-conformance route, and the array and dictionary forms additionally require variadic element packing and tuple ownership. Lifting the conformance gate would still require measured constructor symbols, metadata and result ownership, variadic storage, Unicode/NUL controls, closed/lifetime controls, and wrong-symbol mutants. No admission is justified from the existing `Value` text route.
