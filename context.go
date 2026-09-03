package swiftgo

// Context holds context for translation operations.
type Context struct {
	// PackageName is the Go package name for generated code.
	PackageName string

	// ReceiverName is the name to use for 'self' translation.
	// Defaults to "o" if empty.
	ReceiverName string

	// HelperClasses are helper class names detected in the source.
	HelperClasses []string

	// HelperFuncs are helper function names detected in the source.
	HelperFuncs []string

	// MLXPackage is the import path/alias for the MLX package.
	// Defaults to "mlx" if empty.
	MLXPackage string
}

// GetReceiverName returns the receiver name, defaulting to "o".
func (c *Context) GetReceiverName() string {
	if c == nil || c.ReceiverName == "" {
		return "o"
	}
	return c.ReceiverName
}

// GetMLXPackage returns the MLX package alias, defaulting to "mlx".
func (c *Context) GetMLXPackage() string {
	if c == nil || c.MLXPackage == "" {
		return "mlx"
	}
	return c.MLXPackage
}
