# Conformance lookup report resolution

On 2026-08-13 the uncommitted A2 retag in
`conformance-lookup-2026-08-07.md` was reviewed. The cited
`include/swift/Runtime/RuntimeFunctions.def:1925-1932` source is not present in
the checkout, the project tree, or the local Xcode/Swift developer locations.
The hunk was therefore reverted. The original call-site-only `[PROVED, with a
stated limit]` verdict remains the supported claim; no `[READ]` claim is made
without the cited source.
