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

// Reexports returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func (Image) Reexports() ([]string, error) {
	return nil, ErrUnsupportedPlatform
}

// ReadExportsWithReexports returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func (Image) ReadExportsWithReexports(prefix string) ([]Export, error) {
	return nil, ErrUnsupportedPlatform
}

// SectionAddress returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func (Image) SectionAddress(segName, sectName string) (uintptr, uint64, bool, error) {
	return 0, 0, false, ErrUnsupportedPlatform
}

// ReadImage returns [ErrUnsupportedPlatform] on non-Darwin platforms.
func ReadImage(path, prefix string) ([]Export, error) {
	return nil, ErrUnsupportedPlatform
}
