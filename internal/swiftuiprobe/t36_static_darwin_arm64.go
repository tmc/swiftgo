//go:build darwin && arm64

package swiftuiprobe

// t36StaticImage holds one complete Swift type, protocol, conformance record,
// and witness table. The offsets are part of the assembly ABI and are checked
// against the loaded image by TestT36StaticRelocations.
const (
	t36RecordOff   = 0
	t36ConfOff     = 8
	t36TableOff    = 24
	t36ModuleOff   = 48
	t36TypeOff     = 64
	t36ProtocolOff = 92
	t36VWTOff      = 168
	t36MetadataOff = 264
	t36StaticSize  = 280
)

func t36StaticRecordAddr() uintptr
