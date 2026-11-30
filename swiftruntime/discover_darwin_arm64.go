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

	// Swift 5+ ABI ContextDescriptorFlags kind mask (low 5 bits) and nominal
	// type kinds.
	contextDescKindMask = 0x1f
	contextDescClass    = 16
	contextDescStruct   = 17
	contextDescEnum     = 18

	// ContextDescriptorFlags.isGeneric (bit 7).
	contextDescFlagIsGeneric = 1 << 7

	// Swift 5+ ABI FieldDescriptor header and FieldRecord layout constants.
	fieldDescHeaderSize     = 16
	fieldRecordMinSize      = 12
	fieldFlagIsIndirectCase = 1 << 0
	fieldFlagIsVar          = 1 << 1

	// Swift 5+ ABI AssociatedTypeDescriptor header and record layout constants.
	assocTypeDescHeaderSize = 16
	assocTypeRecordMinSize  = 8
)

func (rt *Runtime) openSection(op, imagePath, section string) (uintptr, uint64, bool, error) {
	if rt == nil {
		return 0, 0, false, ErrClosed
	}
	if imagePath == "" {
		return 0, 0, false, errors.New("swiftruntime: empty image path")
	}
	rt.mu.Lock()
	closed := rt.api.lib == 0
	rt.mu.Unlock()
	if closed {
		return 0, 0, false, ErrClosed
	}

	img, err := machoexport.FindImage(imagePath)
	if err != nil {
		return 0, 0, false, fmt.Errorf("swiftruntime: %s %s: %w", op, imagePath, err)
	}
	sectAddr, sectSize, ok, err := img.SectionAddress("__TEXT", section)
	if err != nil {
		return 0, 0, false, fmt.Errorf("swiftruntime: %s %s: %w", op, imagePath, err)
	}
	return sectAddr, sectSize, ok, nil
}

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
	return rt.discoverConformances(imagePath, proto.Pointer())
}

// DiscoverAllConformances scans the already-loaded image at imagePath for all
// concrete non-generic protocol conformances in its __TEXT,__swift5_proto
// section, returning each matching type's metadata, protocol handle, and
// runtime witness table in section order.
//
// Generic conformances and non-nominal references are skipped. Images without
// a __TEXT,__swift5_proto section return an empty slice and nil error.
func (rt *Runtime) DiscoverAllConformances(imagePath string) ([]ConformanceRecord, error) {
	return rt.discoverConformances(imagePath, 0)
}

func (rt *Runtime) discoverConformances(imagePath string, filterProto uintptr) ([]ConformanceRecord, error) {
	sectAddr, sectSize, ok, err := rt.openSection("discover conformances", imagePath, "__swift5_proto")
	if err != nil {
		return nil, err
	}
	if !ok || sectSize < 4 {
		return nil, nil
	}

	var out []ConformanceRecord
	for off := uint64(0); off+4 <= sectSize; off += 4 {
		confDesc := readRelPtr(sectAddr + uintptr(off))
		if confDesc == 0 {
			continue
		}
		protoDesc := readRelIndirectablePtr(confDesc)
		if protoDesc == 0 {
			continue
		}
		if filterProto != 0 && protoDesc != filterProto {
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
		proto := ProtocolFromPointer(protoDesc)
		wt, err := typ.WitnessTable(proto)
		if err != nil || wt == 0 {
			continue
		}

		name := readCStringLimit(readRelPtr(typeDesc+8), 4096)
		protoName := readCStringLimit(readRelPtr(protoDesc+8), 4096)
		out = append(out, ConformanceRecord{
			Type:         typ,
			Protocol:     proto,
			WitnessTable: wt,
			Name:         name,
			ProtocolName: protoName,
		})
	}
	return out, nil
}

// DiscoverTypes scans the already-loaded image at imagePath for nominal types
// (classes, structs, and enums) by reading its __TEXT,__swift5_types section.
// For concrete non-generic types, Type is populated by invoking the type's
// metadata accessor with MetadataRequest(0); for generic types, Type is left
// zero.
//
// Images without a __TEXT,__swift5_types section return an empty slice and nil
// error.
func (rt *Runtime) DiscoverTypes(imagePath string) ([]DiscoveredType, error) {
	sectAddr, sectSize, ok, err := rt.openSection("discover types", imagePath, "__swift5_types")
	if err != nil {
		return nil, err
	}
	if !ok || sectSize < 4 {
		return nil, nil
	}

	var out []DiscoveredType
	for off := uint64(0); off+4 <= sectSize; off += 4 {
		typeDesc := readRelPtr(sectAddr + uintptr(off))
		if typeDesc == 0 {
			continue
		}
		flags := *(*uint32)(rawPointer(typeDesc))
		var kind Kind
		switch flags & contextDescKindMask {
		case contextDescClass:
			kind = KindClass
		case contextDescStruct:
			kind = KindStruct
		case contextDescEnum:
			kind = KindEnum
		default:
			continue
		}

		generic := (flags & contextDescFlagIsGeneric) != 0
		name := readCStringLimit(readRelPtr(typeDesc+8), 4096)

		var typ Type
		if !generic {
			if accessFn := readRelPtr(typeDesc + 12); accessFn != 0 {
				var args [7]uintptr // args[0] = MetadataRequest(0) = complete
				metaPtr, _, _, _, err := swiftcall.Call(accessFn, 0, &args, 1)
				if err == nil && metaPtr != 0 {
					if t, err := rt.TypeFromPointer(metaPtr); err == nil {
						typ = t
					}
				}
			}
		}

		out = append(out, DiscoveredType{
			Name:       name,
			Kind:       kind,
			Generic:    generic,
			Descriptor: typeDesc,
			Type:       typ,
		})
	}
	return out, nil
}

// DiscoverProtocols scans the already-loaded image at imagePath for Swift
// protocols by reading its __TEXT,__swift5_protos section.
//
// Images without a __TEXT,__swift5_protos section return an empty slice and
// nil error.
func (rt *Runtime) DiscoverProtocols(imagePath string) ([]DiscoveredProtocol, error) {
	sectAddr, sectSize, ok, err := rt.openSection("discover protocols", imagePath, "__swift5_protos")
	if err != nil {
		return nil, err
	}
	if !ok || sectSize < 4 {
		return nil, nil
	}

	var out []DiscoveredProtocol
	for off := uint64(0); off+4 <= sectSize; off += 4 {
		protoDesc := readRelPtr(sectAddr + uintptr(off))
		if protoDesc == 0 {
			continue
		}
		name := readCStringLimit(readRelPtr(protoDesc+8), 4096)
		out = append(out, DiscoveredProtocol{
			Name:       name,
			Descriptor: protoDesc,
			Protocol:   ProtocolFromPointer(protoDesc),
		})
	}
	return out, nil
}

// DiscoverFieldDescriptors scans the already-loaded image at imagePath for
// Swift reflection field descriptors by reading its __TEXT,__swift5_fieldmd
// section.
//
// Images without a __TEXT,__swift5_fieldmd section return an empty slice and
// nil error. Corrupt or truncated descriptors return an error.
func (rt *Runtime) DiscoverFieldDescriptors(imagePath string) ([]DiscoveredFieldDescriptor, error) {
	sectAddr, sectSize, ok, err := rt.openSection("discover field descriptors", imagePath, "__swift5_fieldmd")
	if err != nil {
		return nil, err
	}
	if !ok || sectSize < fieldDescHeaderSize {
		return nil, nil
	}

	var out []DiscoveredFieldDescriptor
	for off := uint64(0); off+fieldDescHeaderSize <= sectSize; {
		descAddr := sectAddr + uintptr(off)
		mangledTypeName := readMangledNameLimit(readRelPtr(descAddr), 4096)
		superclass := readMangledNameLimit(readRelPtr(descAddr+4), 4096)
		kind := *(*uint16)(rawPointer(descAddr + 8))
		recSize := uint64(*(*uint16)(rawPointer(descAddr + 10)))
		numFields := uint64(*(*uint32)(rawPointer(descAddr + 12)))

		recordsOff := off + fieldDescHeaderSize
		remaining := sectSize - recordsOff
		if recSize < fieldRecordMinSize {
			if numFields > 0 {
				return out, fmt.Errorf("swiftruntime: discover field descriptors %s: corrupt field record size %d at offset %d", imagePath, recSize, off)
			}
			recSize = fieldRecordMinSize
		}
		if numFields > remaining/recSize {
			return out, fmt.Errorf("swiftruntime: discover field descriptors %s: truncated descriptor at offset %d (%d fields of %d bytes, %d bytes remaining)", imagePath, off, numFields, recSize, remaining)
		}

		var fields []DiscoveredField
		if numFields > 0 {
			fields = make([]DiscoveredField, 0, numFields)
			for i := range numFields {
				recAddr := sectAddr + uintptr(recordsOff+i*recSize)
				flags := *(*uint32)(rawPointer(recAddr))
				fieldType := readMangledNameLimit(readRelPtr(recAddr+4), 4096)
				fieldName := readCStringLimit(readRelPtr(recAddr+8), 4096)
				fields = append(fields, DiscoveredField{
					Name:            fieldName,
					MangledTypeName: fieldType,
					Var:             (flags & fieldFlagIsVar) != 0,
					IndirectCase:    (flags & fieldFlagIsIndirectCase) != 0,
				})
			}
		}

		out = append(out, DiscoveredFieldDescriptor{
			MangledTypeName: mangledTypeName,
			Superclass:      superclass,
			Kind:            kind,
			Fields:          fields,
		})
		off = recordsOff + numFields*recSize
	}
	return out, nil
}

// DiscoverAssociatedTypes scans the already-loaded image at imagePath for
// Swift associated-type reflection descriptors by reading its
// __TEXT,__swift5_assocty section.
//
// Images without a __TEXT,__swift5_assocty section return an empty slice and
// nil error. Corrupt or truncated descriptors return an error.
func (rt *Runtime) DiscoverAssociatedTypes(imagePath string) ([]DiscoveredAssociatedTypeDescriptor, error) {
	sectAddr, sectSize, ok, err := rt.openSection("discover associated types", imagePath, "__swift5_assocty")
	if err != nil {
		return nil, err
	}
	if !ok || sectSize < assocTypeDescHeaderSize {
		return nil, nil
	}

	var out []DiscoveredAssociatedTypeDescriptor
	for off := uint64(0); off+assocTypeDescHeaderSize <= sectSize; {
		descAddr := sectAddr + uintptr(off)
		conformingType := readMangledNameLimit(readRelPtr(descAddr), 4096)
		protocolType := readMangledNameLimit(readRelPtr(descAddr+4), 4096)
		numAssoc := uint64(*(*uint32)(rawPointer(descAddr + 8)))
		recSize := uint64(*(*uint32)(rawPointer(descAddr + 12)))

		recordsOff := off + assocTypeDescHeaderSize
		remaining := sectSize - recordsOff
		if recSize < assocTypeRecordMinSize {
			if numAssoc > 0 {
				return out, fmt.Errorf("swiftruntime: discover associated types %s: corrupt record size %d at offset %d", imagePath, recSize, off)
			}
			recSize = assocTypeRecordMinSize
		}
		if numAssoc > remaining/recSize {
			return out, fmt.Errorf("swiftruntime: discover associated types %s: truncated descriptor at offset %d (%d records of %d bytes, %d bytes remaining)", imagePath, off, numAssoc, recSize, remaining)
		}

		var items []DiscoveredAssociatedType
		if numAssoc > 0 {
			items = make([]DiscoveredAssociatedType, 0, numAssoc)
			for i := range numAssoc {
				recAddr := sectAddr + uintptr(recordsOff+i*recSize)
				name := readCStringLimit(readRelPtr(recAddr), 4096)
				subst := readMangledNameLimit(readRelPtr(recAddr+4), 4096)
				items = append(items, DiscoveredAssociatedType{
					Name:                name,
					SubstitutedTypeName: subst,
				})
			}
		}

		out = append(out, DiscoveredAssociatedTypeDescriptor{
			ConformingTypeName: conformingType,
			ProtocolTypeName:   protocolType,
			AssociatedTypes:    items,
		})
		off = recordsOff + numAssoc*recSize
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

// readMangledNameLimit reads a NUL-terminated Swift reflection mangled name
// starting at addr, skipping inline symbolic-reference payloads (4 bytes after
// 0x01..0x17, 8 bytes after 0x18..0x1f) which may contain zero bytes.
func readMangledNameLimit(addr uintptr, max int) string {
	if addr == 0 {
		return ""
	}
	var buf []byte
	for i := 0; i < max; {
		b := *(*byte)(rawPointer(addr + uintptr(i)))
		if b == 0 {
			break
		}
		buf = append(buf, b)
		i++
		var extra int
		switch {
		case b >= 0x01 && b <= 0x17:
			extra = 4
		case b >= 0x18 && b <= 0x1f:
			extra = 8
		}
		for j := 0; j < extra && i < max; j++ {
			buf = append(buf, *(*byte)(rawPointer(addr + uintptr(i))))
			i++
		}
	}
	return string(buf)
}
