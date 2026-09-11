//go:build darwin && arm64

package swiftuiprobe

// staticImage holds one complete Swift type, protocol, conformance record,
// and witness table. The offsets are part of the assembly ABI and are checked
// against the loaded image by TestT36StaticRelocations.
const (
	staticRecordOff   = 0
	staticConfOff     = 8
	staticTableOff    = 24
	staticModuleOff   = 48
	staticTypeOff     = 64
	staticProtocolOff = 92
	staticVWTOff      = 168
	staticMetadataOff = 264
	staticSize        = 280
)

func staticRecordAddr() uintptr
