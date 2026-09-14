# URL.Template description boundary

Two description getters remain refused under the extension-target boundary:

```text
Foundation.ext:URL.Template.description.getter
Foundation.ext:URL.Template.Value.description.getter
```

Their refusal is `unsupported-shape: member of extension Foundation.URL.Template;
extension target is missing or ambiguous` (with the corresponding receiver
name). These are extension-target resolution/mangling boundaries, not refusals
of the returned String. The installed SDK exposes the direct Template getter symbol
`$s10Foundation3URLV8TemplateV11descriptionSSvg` with SIL convention:

```text
(@in_guaranteed URL.Template) -> @owned String
```

The adjacent failable constructor is likewise visible to SIL:

```text
URL.Template.init(_:) : (@owned String, @thin URL.Template.Type)
  -> @out Optional<URL.Template>
```

That constructor is refused under the same extension-target ambiguity. It is a
required prerequisite for a Go caller to obtain a Template value; exposing a
getter without one would leave no valid receiver construction path. The
optional result is also a resilient nominal value whose representation has not
been measured by the generator.

A future narrow adapter could admit the constructor and getter together. It
would need native valid/invalid template rows, String-result ownership and
embedded-NUL/Unicode controls, optional-result handling, and a negative
symbol-target control. Until the extension target is resolved and the
constructor's optional result is qualified, the direct getter remains refused
despite its measurable String result ABI.

`URL.Template.VariableName.description` is now accepted after the nested
extension-target resolver was taught to use its qualified nominal path. Its
runtime String-result and receiver-lifetime controls remain a separate
qualification task. The `Value` and `Template` receivers still need their own
construction paths.
