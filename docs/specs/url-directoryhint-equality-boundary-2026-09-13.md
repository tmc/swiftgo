# URL.DirectoryHint equality boundary

The exact remaining identity is:

```text
Foundation.URL.DirectoryHint.==:
  a=Foundation.URL.DirectoryHint#false:
  b=Foundation.URL.DirectoryHint#false->Swift.Bool
```

The census reason is `name is not spellable as a Go identifier`. Its symbol is
`$s10Foundation3URLV13DirectoryHintO2eeoiySbAE_AEtFZ`; SIL measures:

```text
(@in_guaranteed URL.DirectoryHint,
 @in_guaranteed URL.DirectoryHint,
 @thin URL.DirectoryHint.Type) -> Bool
```

This is a small enum equality operator, but the equality row alone does not
provide a safe Go value constructor. The related URL path APIs take
DirectoryHint alongside StringProtocol-generic arguments, whose generic
witness rows are separately refused. DirectoryHint's hash/hashValue rows are
also refused, so adding one renamed operator would not establish a usable
value family.

A narrow future adapter could expose `DirectoryHintEqual` after named
constructors for the documented enum cases are admitted. It would need
same-library and closed-handle checks only if the enum is wrapped as a managed
value; a direct scalar representation would instead require measured enum
case construction and a negative symbol-target control. No implementation is
landed here because the existing generator has no operator naming contract
and no DirectoryHint constructor gate.

