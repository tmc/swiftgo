//go:build darwin || linux

// This file mirrors the libswiftCore entry points and the MetadataKind
// constants from the Swift runtime's ABI. It is the portion of the package a
// bootstrap generator could emit from the runtime's own headers; keep it free
// of logic.

package swiftruntime

import (
	"fmt"
	"strings"

	"github.com/ebitengine/purego"
)

// typeNamePair mirrors swift::TypeNamePair: a pointer to runtime-owned UTF-8
// and its length in bytes. The buffer is permanently cached by the runtime.
type typeNamePair struct {
	data   *byte
	length uint64
}

// A Kind is a Swift MetadataKind: the first word of a type metadata record.
// Values above KindLastEnumerated are Objective-C isa pointers, which the ABI
// defines as KindClass; [Type.Kind] reports those as KindClass.
type Kind uint32

const (
	KindClass                    Kind = 0x0
	KindStruct                   Kind = 0x200
	KindEnum                     Kind = 0x201
	KindOptional                 Kind = 0x202
	KindForeignClass             Kind = 0x203
	KindForeignReferenceType     Kind = 0x204
	KindOpaque                   Kind = 0x300
	KindTuple                    Kind = 0x301
	KindFunction                 Kind = 0x302
	KindExistential              Kind = 0x303
	KindMetatype                 Kind = 0x304
	KindObjCClassWrapper         Kind = 0x305
	KindExistentialMetatype      Kind = 0x306
	KindExtendedExistential      Kind = 0x307
	KindHeapLocalVariable        Kind = 0x400
	KindHeapGenericLocalVariable Kind = 0x500
	KindErrorObject              Kind = 0x501
	KindTask                     Kind = 0x502
	KindJob                      Kind = 0x503

	// KindLastEnumerated is the largest value the ABI assigns. A first word
	// above it is a class isa pointer.
	KindLastEnumerated Kind = 0x7ff
)

var kindNames = map[Kind]string{
	KindClass:                    "class",
	KindStruct:                   "struct",
	KindEnum:                     "enum",
	KindOptional:                 "optional",
	KindForeignClass:             "foreign class",
	KindForeignReferenceType:     "foreign reference type",
	KindOpaque:                   "opaque",
	KindTuple:                    "tuple",
	KindFunction:                 "function",
	KindExistential:              "existential",
	KindMetatype:                 "metatype",
	KindObjCClassWrapper:         "Objective-C class wrapper",
	KindExistentialMetatype:      "existential metatype",
	KindExtendedExistential:      "extended existential",
	KindHeapLocalVariable:        "heap local variable",
	KindHeapGenericLocalVariable: "heap generic local variable",
	KindErrorObject:              "error object",
	KindTask:                     "task",
	KindJob:                      "job",
}

// String returns the ABI name of the kind.
func (k Kind) String() string {
	if name, ok := kindNames[k]; ok {
		return name
	}
	return fmt.Sprintf("Kind(%#x)", uint32(k))
}

type library struct {
	lib                           uintptr
	dlsym                         func(uintptr, string) *byte
	conformsToProtocol            func(*byte, *byte) *byte
	getTypeName                   func(*byte, int32) typeNamePair
	getMangledTypeName            func(*byte) typeNamePair
	getTypeByMangledNameInContext func(string, uint64, *byte, *byte) *byte
	getObjCClassMetadata          func(uintptr) *byte
	demangle                      func(string, uint64, *byte, *uint64, uint32) *byte
	free                          func(*byte)
	missing                       []string
}

// bind registers every wishlist symbol. Required symbols must resolve or bind
// fails; optional symbols missing from an older runtime are recorded in
// missing, left nil, and guarded at their call sites.
func (l *library) bind() error {
	var requiredMissing []string
	l.missing = nil
	reg := func(fptr any, lib uintptr, name string, optional bool) {
		defer func() {
			if r := recover(); r != nil {
				if optional {
					l.missing = append(l.missing, name)
				} else {
					requiredMissing = append(requiredMissing, name)
				}
			}
		}()
		purego.RegisterLibFunc(fptr, lib, name)
	}
	reg(&l.dlsym, purego.RTLD_DEFAULT, "dlsym", false)
	reg(&l.conformsToProtocol, l.lib, "swift_conformsToProtocol", false)
	reg(&l.getTypeName, l.lib, "swift_getTypeName", false)
	reg(&l.getTypeByMangledNameInContext, l.lib, "swift_getTypeByMangledNameInContext", false)
	reg(&l.getMangledTypeName, l.lib, "swift_getMangledTypeName", true)
	reg(&l.getObjCClassMetadata, l.lib, "swift_getObjCClassMetadata", true)
	reg(&l.demangle, l.lib, "swift_demangle", true)
	reg(&l.free, purego.RTLD_DEFAULT, "free", false)
	if len(requiredMissing) > 0 {
		return fmt.Errorf("bind libswiftCore: missing required symbols: %s", strings.Join(requiredMissing, ", "))
	}
	return nil
}

// demangleLibrary mirrors the toolchain's libswiftDemangle. Each entry point
// writes at most length bytes into out and returns the length of the full
// demangled name, excluding the terminating NUL.
type demangleLibrary struct {
	lib             uintptr
	demangledName   func(string, []byte, uint64) uint64
	simplifiedName  func(string, []byte, uint64) uint64
	moduleName      func(string, []byte, uint64) uint64
	swiftConvention func(string) int32
}

func (l *demangleLibrary) bind() error {
	var missing []string
	reg := func(fptr any, name string) {
		defer func() {
			if r := recover(); r != nil {
				missing = append(missing, name)
			}
		}()
		purego.RegisterLibFunc(fptr, l.lib, name)
	}
	reg(&l.demangledName, "swift_demangle_getDemangledName")
	reg(&l.simplifiedName, "swift_demangle_getSimplifiedDemangledName")
	reg(&l.moduleName, "swift_demangle_getModuleName")
	reg(&l.swiftConvention, "swift_demangle_hasSwiftCallingConvention")
	if len(missing) > 0 {
		return fmt.Errorf("bind libswiftDemangle: missing required symbols: %s", strings.Join(missing, ", "))
	}
	return nil
}
