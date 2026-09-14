# URL.Template description boundary

Both description getters remain refused; Value's getter is exercised only as
an oracle for the separately admitted text factory. These rows were past different
boundaries:

```text
Foundation.ext:URL.Template.description.getter
Foundation.ext:URL.Template.Value.description.getter
```

`URL.Template.description` and `URL.Template.Value.description` still carry
`unmeasured: property; no accessor symbol is mangled or called`. The nested
extension-target resolver recognizes both qualified receiver paths. The Value
getter is used only on the owned result of `text(String)` in the native gate;
that does not change its census refusal. These are not refusals of the returned
String. The installed SDK exposes the direct Template getter symbol
`$s10Foundation3URLV8TemplateV11descriptionSSvg` with SIL convention:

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
Foundation.URL.Template; extension target is missing or ambiguous`. It is a
required prerequisite for a Go caller to obtain a Template value; exposing a
getter without one would leave no valid receiver construction path. The
optional result is also a resilient nominal value whose representation has not
been measured by the generator.

A future narrow adapter could admit the constructor and getter together. It
would need nested accessor mangling, native valid/invalid template rows,
String-result ownership and embedded-NUL/Unicode controls, optional-result
handling, and a negative symbol-target control. Until those routes and the
	constructor's optional result are qualified, the Template getter remains
	unmeasured despite its measurable String result ABI.

`URL.Template.VariableName.description` is now accepted after the nested
extension-target resolver was taught to use its qualified nominal path. Its
runtime String-result and receiver-lifetime controls remain a separate
qualification task. The Value text path is qualified separately, while its
description row remains unqualified; Template still needs its own optional
construction path.
