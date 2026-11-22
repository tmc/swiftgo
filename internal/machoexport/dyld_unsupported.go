//go:build !darwin

package machoexport

// ReadImage returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func ReadImage(path, prefix string) ([]Export, error) {
	return nil, ErrUnsupportedPlatform
}
