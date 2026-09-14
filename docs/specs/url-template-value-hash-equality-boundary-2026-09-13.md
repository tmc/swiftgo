# URL.Template.Value hash and equality boundary

This slice covers the two related Value identities:

```text
Foundation.URL.Template.Value.hashValue.getter
Foundation.URL.Template.Value.==:a=Foundation.URL.Template.Value#false:b=Foundation.URL.Template.Value#false->Swift.Bool
```

The census now accepts `hashValue` through the owned `text(String)` result
route. `==` remains refused because its name is not spellable as a Go
identifier.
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

The admitted `text(String)` route supplies the construction contract and
owned-value lifetime for `hashValue`. Its gate checks in-process stability;
hash values remain process-seeded and are not compared across launches. The
admission does not imply support for equality, collection, or literal
constructors. Equality still needs a named method and its own differential
controls.
