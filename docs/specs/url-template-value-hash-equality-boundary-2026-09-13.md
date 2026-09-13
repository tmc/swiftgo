# URL.Template.Value hash and equality boundary

This slice covers the two related Value identities:

```text
Foundation.URL.Template.Value.hashValue.getter
Foundation.URL.Template.Value.==:a=Foundation.URL.Template.Value#false:b=Foundation.URL.Template.Value#false->Swift.Bool
```

The census refuses `hashValue` as `property accessor is unresolved or
unsupported` and `==` because its name is not spellable as a Go identifier.
The measured symbols and conventions are:

```text
$s10Foundation3URLV8TemplateV5ValueV04hashD0Sivg
  (@in_guaranteed URL.Template.Value) -> Int
$s10Foundation3URLV8TemplateV5ValueV2eeoiySbAG_AGtFZ
  (@in_guaranteed URL.Template.Value,
   @in_guaranteed URL.Template.Value,
   @thin URL.Template.Value.Type) -> Bool
```

Native `.text` controls using equal Unicode values and a differing embedded-NUL
value found repeated hash reads stable within one process, equal values with
equal hashes, and equality results `true` then `false`. Hash values are
process-seeded and are not compared across launches.

These rows cannot be admitted independently of a Value construction contract.
The `.text` constructor is itself blocked by the nested extension target;
`list` and `associativeList` additionally need concrete Sequence metadata and
witnesses. A future narrow text-only adapter would need a named equality
method, in-process hash/equality controls, result and value ownership, closed
and foreign handles, and a negative symbol-target mutant. It must not imply
support for collection or literal constructors. No implementation is landed.

