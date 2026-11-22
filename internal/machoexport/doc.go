// Package machoexport parses Mach-O export tries and reads exported symbols
// from already-loaded Mach-O images on Darwin without cgo or subprocesses.
//
// [ParseTrie] is portable across all platforms and performs iterative,
// bounds-checked traversal with root prefix pruning so callers interested in
// Swift symbols ("_$s") skip unrelated C and Objective-C exports immediately.
//
// [ReadImage] locates a loaded 64-bit Mach-O image via dyld on Darwin, reads
// its LC_DYLD_EXPORTS_TRIE (or LC_DYLD_INFO / LC_DYLD_INFO_ONLY) section from
// memory, and resolves runtime symbol addresses. On non-Darwin platforms
// [ReadImage] returns [ErrUnsupportedPlatform].
package machoexport
