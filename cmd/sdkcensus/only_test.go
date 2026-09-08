package main

import "testing"

func TestOnlyFrameworkFilter(t *testing.T) {
	const classKit = "/SDK/System/Library/Frameworks/ClassKitUI.framework/Modules/ClassKitUI.swiftmodule/arm64e-apple-macos.swiftinterface"
	const musicKit = "/SDK/System/Library/Frameworks/MusicKit.framework/Modules/MusicKit.swiftmodule/arm64e-apple-macos.swiftinterface"
	tests := []struct {
		name string
		path string
		only string
		want bool
	}{
		{"selected framework", classKit, "ClassKitUI", true},
		{"other framework", musicKit, "ClassKitUI", false},
		{"default includes framework", musicKit, "", true},
		{"no framework path", "/SDK/usr/lib/swift.swiftinterface", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := includeFramework(frameworkName(tt.path), tt.only); got != tt.want {
				t.Errorf("includeFramework(%q, %q) = %v, want %v", tt.path, tt.only, got, tt.want)
			}
		})
	}
}
