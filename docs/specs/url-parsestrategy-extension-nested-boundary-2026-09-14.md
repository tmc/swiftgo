# URL.ParseStrategy nested extension boundary

The current census contains three extension-scope identities whose receiver
belongs to `Foundation.URL.ParseStrategy`:

```text
Foundation.ext:URL.ParseStrategy.description.getter
Foundation.ext:URL.ParseStrategy.hashValue.getter
Foundation.ext:URL.ParseStrategy.==:
  a=Foundation.URL.ParseStrategy.ComponentParseStrategy<Component>#false:
  b=Foundation.URL.ParseStrategy.ComponentParseStrategy<Component>#false
  ->Swift.Bool
```

All three are refused with the exact reason
`unsupported-shape: member of extension Foundation.URL.ParseStrategy; nested
extension`. This is the nested-extension classifier boundary. It is separate
from the type-scope `URL.ParseStrategy.hashValue.getter` and `URL.ParseStrategy.==`
rows, whose reasons are property-accessor and identifier naming respectively.

`ComponentParseStrategy<Component>` is also recorded as a non-function
extension declaration (`not a function; only functions are bound`), so it is
not an admitted constructor or a usable receiver wrapper. The generated
package contains no symbol plan for any of these three extension-scope rows.
Consequently there is no safe receiver path to qualify by calling the
description or hash getter, or by comparing two values. The existing
`URL.ParseStrategy` constructor itself remains refused: it requires eight
nested `ComponentParseStrategy<String|Int>` values and a complete resilient
value and ownership contract.

A future admission must first resolve the extension/nested declaration shape
and provide a measured receiver construction path. It then needs the
corresponding exact symbol and SIL convention, same-library and foreign/closed
receiver controls, and retained-value lifetime checks. Equality additionally
needs the two-argument result control; hash additionally needs process-local
hash/equality controls. Measuring a direct type-scope accessor does not qualify
these extension-scope identities.
