# URL.Template nested-extension blocker

The URL.Template `description`, `VariableName.description`, and
`Value.text`/`Value.description` rows share one generator blocker. Their
extension target is a nested nominal (`URL.Template` or one of its nested
types), so the parser marks `ExtensionNested`. Extension resolution then
returns the exact reason `nested extension` before it can establish a nominal
kind or mangling context.

The resolver's order is material: `ResolveExtensionProvenance` rejects
`ExtensionNested` before module qualification, conformance, or nominal lookup.
The member binding path separately requires a resolved extension and restricts
description accessors to the measured one-module spelling. A narrow
VariableName or Value getter implementation therefore cannot be achieved by
adding a symbol or plan alone; it needs a nested extension receiver model and
a mangling rule that carries the complete `Foundation.URL.Template.*` nominal
path.

Direct SIL remains callable for the individual operations. For example,
`Value.text` is a static constructor returning an indirect resilient Value,
and `Value.description` returns an owned String from a borrowed Value. Native
String controls pass, but they do not establish the missing declaration model,
receiver ownership, or generated closed/foreign/lifetime controls.

Changing the resolver to treat nested extensions as ordinary extensions would
broaden admission across the framework's nested extension census and could
produce plausible but incorrectly mangled symbols. The safe implementation
requires an explicit nested-nominal test fixture, identity-level symbol
differentials for each target, and ownership/negative controls before any
admission. No source implementation is made in this probe.

