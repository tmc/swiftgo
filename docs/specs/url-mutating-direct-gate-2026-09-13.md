# Direct URL mutating method gate

`TestFoundationURLMutatingDirectGate` is the focused generated-package gate
for these exact Foundation symbols:

```
$s10Foundation3URLV19deletePathExtensionyyF
$s10Foundation3URLV21resolveSymlinksInPathyyF
```

Both plans pass the URL resilient receiver pointer and return `Void`. The
positive child gate creates a real file and a symlink, verifies that
`DeletePathExtension` changes a temporary file name to `name`, verifies that
`ResolveSymlinksInPath` changes the symlink URL to its target, checks both
methods on a closed receiver, and runs 256 create/mutate/close cycles. The
fixed arm passes with zero live-block delta.

The release negative control removes the generated URL `Close` destroy and
reruns the same child. It reports a live-block delta of 1536 instead of zero,
so the test fails semantically. The null control and the ownership mutant both
run the named child test; a build failure or skip is rejected by the harness.
