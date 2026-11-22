//go:build !darwin

package machoexport

// Image is an opaque handle to a loaded Mach-O image.
type Image struct{}

// FindImage returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func FindImage(path string) (Image, error) {
	return Image{}, ErrUnsupportedPlatform
}

// ReadExports returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func (Image) ReadExports(prefix string) ([]Export, error) {
	return nil, ErrUnsupportedPlatform
}

// ReadImage returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func ReadImage(path, prefix string) ([]Export, error) {
	return nil, ErrUnsupportedPlatform
}
