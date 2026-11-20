//go:build !(darwin && arm64)

package swiftruntime

func populateSwiftError(*SwiftError) {}
