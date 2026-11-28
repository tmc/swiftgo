//go:build darwin && arm64

package swiftruntime

import (
	"errors"
	"fmt"

	"github.com/tmc/swiftgo/internal/machoexport"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	// Swift 5+ ABI ProtocolConformanceFlags TypeReferenceKind shift & mask.
	confTypeRefKindShift = 3
	confTypeRefKindMask  = 0x7

	// TypeReferenceKind values for nominal type descriptors.
	typeRefDirectNominal   = 0
	typeRefIndirectNominal = 1

	// ContextDescriptorFlags.isGeneric (bit 7).
	contextDescFlagIsGeneric = 1 << 7
)

// DiscoverConformances scans the already-loaded image at imagePath for
// concrete non-generic conformances to proto (for example,
// DeveloperToolsSupport.PreviewRegistry) by reading its __TEXT,__swift5_proto
// section. It returns each matching type's metadata and runtime witness table
// in section order.
//
// Generic conformances and non-nominal references are skipped because they
// have no single concrete type metadata without generic arguments. Images
// without a __TEXT,__swift5_proto section return an empty slice and nil error.
func (rt *Runtime) DiscoverConformances(imagePath string, proto Protocol) ([]ConformanceRecord, error) {
	if rt == nil {
		return nil, ErrClosed
	}
	if imagePath == "" {
		return nil, errors.New("swiftruntime: empty image path")
	}
	if !proto.Valid() {
		return nil, errors.New("swiftruntime: invalid protocol")
	}

	rt.mu.Lock()
	closed := rt.api.lib == 0
	rt.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}

	img, err := machoexport.FindImage(imagePath)
	if err != nil {
		return nil, fmt.Errorf("swiftruntime: discover conformances %s: %w", imagePath, err)
	}
	sectAddr, sectSize, ok, err := img.SectionAddress("__TEXT", "__swift5_proto")
	if err != nil {
		return nil, fmt.Errorf("swiftruntime: discover conformances %s: %w", imagePath, err)
	}
	if !ok || sectSize < 4 {
		return nil, nil
	}

	protoAddr := proto.Pointer()
	var out []ConformanceRecord
	for off := uint64(0); off+4 <= sectSize; off += 4 {
		confDesc := readRelPtr(sectAddr + uintptr(off))
		if confDesc == 0 {
			continue
		}
		if readRelIndirectablePtr(confDesc) != protoAddr {
			continue
		}

		flags := *(*uint32)(rawPointer(confDesc + 12))
		typeRefKind := (flags >> confTypeRefKindShift) & confTypeRefKindMask
		var typeDesc uintptr
		switch typeRefKind {
		case typeRefDirectNominal:
			typeDesc = readRelPtr(confDesc + 4)
		case typeRefIndirectNominal:
			slot := readRelPtr(confDesc + 4)
			if slot != 0 {
				typeDesc = *(*uintptr)(rawPointer(slot))
			}
		default:
			continue
		}
		if typeDesc == 0 {
			continue
		}

		// Skip generic nominal types: their access function expects generic
		// argument registers and cannot be invoked with only request=0.
		tdFlags := *(*uint32)(rawPointer(typeDesc))
		if (tdFlags & contextDescFlagIsGeneric) != 0 {
			continue
		}

		accessFn := readRelPtr(typeDesc + 12)
		if accessFn == 0 {
			continue
		}
		var args [7]uintptr // args[0] = MetadataRequest(0) = complete
		metaPtr, _, _, _, err := swiftcall.Call(accessFn, 0, &args, 1)
		if err != nil || metaPtr == 0 {
			continue
		}

		typ, err := rt.TypeFromPointer(metaPtr)
		if err != nil {
			continue
		}
		wt, err := typ.WitnessTable(proto)
		if err != nil || wt == 0 {
			continue
		}

		name := readCStringLimit(readRelPtr(typeDesc+8), 4096)
		out = append(out, ConformanceRecord{
			Type:         typ,
			WitnessTable: wt,
			Name:         name,
		})
	}
	return out, nil
}

func readRelPtr(base uintptr) uintptr {
	off := *(*int32)(rawPointer(base))
	if off == 0 {
		return 0
	}
	return uintptr(int64(base) + int64(off))
}

func readRelIndirectablePtr(base uintptr) uintptr {
	off := *(*int32)(rawPointer(base))
	if off == 0 {
		return 0
	}
	target := uintptr(int64(base) + int64(off&^1))
	if (off & 1) != 0 {
		return *(*uintptr)(rawPointer(target))
	}
	return target
}

func readCStringLimit(addr uintptr, max int) string {
	if addr == 0 {
		return ""
	}
	var buf []byte
	for i := range max {
		b := *(*byte)(rawPointer(addr + uintptr(i)))
		if b == 0 {
			break
		}
		buf = append(buf, b)
	}
	return string(buf)
}
