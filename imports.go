package swiftgo

// Import represents a parsed Swift import.
type Import struct {
	Module     string // e.g., "MLX", "MLXNN", "XCTest"
	IsTestable bool   // true if @testable import
}
