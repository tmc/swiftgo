package machoexport

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrUnsupportedPlatform is returned by [ReadImage] on non-Darwin platforms.
var ErrUnsupportedPlatform = errors.New("machoexport: reading loaded images requires darwin")

// Mach-O export symbol flags from <mach-o/loader.h>.
const (
	exportFlagKindMask        uint64 = 0x03
	exportFlagKindRegular     uint64 = 0x00
	exportFlagKindThreadLocal uint64 = 0x01
	exportFlagKindAbsolute    uint64 = 0x02
	exportFlagWeakDefinition  uint64 = 0x04
	exportFlagReexport        uint64 = 0x08
	exportFlagStubAndResolver uint64 = 0x10
)

// Defensive bounds for parsing untrusted export tries.
const (
	maxTrieDepth     = 1024
	maxSymbolLen     = 64 << 10
	minTotalBytesCap = 4 << 20
	maxExpansionMult = 64
)

var (
	errTruncated       = errors.New("machoexport: truncated export trie")
	errULEB128Overflow = errors.New("machoexport: uleb128 overflow")
)

// Export describes one exported symbol parsed from a Mach-O export trie.
type Export struct {
	// Name is the symbol name with at most one leading '_' stripped
	// (for example "$s8MyModule3addyS2i_SitF").
	Name string

	// RawName is the exact symbol string stored in the export trie
	// (for example "_$s8MyModule3addyS2i_SitF").
	RawName string

	// Flags is the raw Mach-O EXPORT_SYMBOL_FLAGS bitmask.
	Flags uint64

	// Offset is the symbol's offset from the image's Mach-O header for regular
	// exports, the stub offset for stub-and-resolver exports, or the absolute
	// address for EXPORT_SYMBOL_FLAGS_KIND_ABSOLUTE exports.
	Offset uint64

	// Address is the resolved runtime address in the loaded image for normal
	// exports (header + Offset, or Offset for absolute exports). It is 0 for
	// re-exports, stub-and-resolver entries, and exports parsed directly from
	// raw trie bytes via [ParseTrie].
	Address uintptr

	// Reexport reports whether EXPORT_SYMBOL_FLAGS_REEXPORT (0x08) is set.
	Reexport bool

	// StubAndResolver reports whether EXPORT_SYMBOL_FLAGS_STUB_AND_RESOLVER (0x10) is set.
	StubAndResolver bool
}

type trieFrame struct {
	off     int
	baseLen int
	edge    []byte
	depth   int
}

// ParseTrie iteratively walks a Mach-O export trie in data and returns all
// exported symbols whose raw trie name starts with prefix, sorted by Name.
//
// Edges that cannot match prefix are pruned immediately without descending
// into their subtrees. ParseTrie validates bounds, ULEB128 encodings, cycles,
// and traversal budgets so malformed input returns an error rather than
// panicking, looping, or exhausting memory.
func ParseTrie(data []byte, prefix string) ([]Export, error) {
	if len(data) == 0 {
		return nil, nil
	}

	// Each byte offset in data can represent at most one trie node. Tracking
	// visited node offsets in a compact bitset prevents both cycles and
	// exponential DAG blowup in O(len(data)) time.
	visited := make([]uint64, (len(data)+63)/64)

	maxTotalBytes := len(data) * maxExpansionMult
	if maxTotalBytes < minTotalBytesCap {
		maxTotalBytes = minTotalBytesCap
	}
	var totalBytes int

	stack := make([]trieFrame, 1, 64)
	stack[0] = trieFrame{off: 0, baseLen: 0, edge: nil, depth: 0}
	nameBuf := make([]byte, 0, 256)

	var exports []Export

	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if f.off < 0 || f.off >= len(data) {
			return nil, fmt.Errorf("machoexport: trie node offset %d out of range [0,%d)", f.off, len(data))
		}
		wordIdx := f.off >> 6
		bit := uint64(1) << (uint(f.off) & 63)
		if visited[wordIdx]&bit != 0 {
			return nil, fmt.Errorf("machoexport: cycle or duplicate node at offset %d", f.off)
		}
		visited[wordIdx] |= bit

		if f.depth > maxTrieDepth {
			return nil, fmt.Errorf("machoexport: trie depth exceeds limit %d", maxTrieDepth)
		}
		if f.baseLen+len(f.edge) > maxSymbolLen {
			return nil, fmt.Errorf("machoexport: symbol length exceeds limit %d", maxSymbolLen)
		}
		nameBuf = append(nameBuf[:f.baseLen], f.edge...)

		pos := f.off
		termSize, n, err := readULEB128(data[pos:])
		if err != nil {
			return nil, fmt.Errorf("machoexport: node %d terminal size: %w", f.off, err)
		}
		pos += n
		if termSize > uint64(len(data)-pos) {
			return nil, fmt.Errorf("machoexport: node %d terminal size %d exceeds remaining %d bytes", f.off, termSize, len(data)-pos)
		}

		if termSize > 0 {
			term := data[pos : pos+int(termSize)]
			pos += int(termSize)
			if len(nameBuf) >= len(prefix) {
				exp, err := parseTerminal(term, nameBuf)
				if err != nil {
					return nil, fmt.Errorf("machoexport: node %d terminal info: %w", f.off, err)
				}
				totalBytes += len(exp.RawName)
				if totalBytes > maxTotalBytes {
					return nil, fmt.Errorf("machoexport: export name bytes exceed budget %d", maxTotalBytes)
				}
				exports = append(exports, exp)
			}
		}

		if pos >= len(data) {
			return nil, fmt.Errorf("machoexport: node %d missing child count: %w", f.off, errTruncated)
		}
		childCount := int(data[pos])
		pos++

		curLen := len(nameBuf)
		nextDepth := f.depth + 1
		startStack := len(stack)

		for range childCount {
			nul := bytes.IndexByte(data[pos:], 0)
			if nul < 0 {
				return nil, fmt.Errorf("machoexport: node %d unterminated edge label: %w", f.off, errTruncated)
			}
			edge := data[pos : pos+nul]
			pos += nul + 1

			childOff, n, err := readULEB128(data[pos:])
			if err != nil {
				return nil, fmt.Errorf("machoexport: node %d child offset: %w", f.off, err)
			}
			pos += n
			if childOff >= uint64(len(data)) {
				return nil, fmt.Errorf("machoexport: node %d child offset %d out of range [0,%d)", f.off, childOff, len(data))
			}

			if !edgeMatchesPrefix(curLen, edge, prefix) {
				continue
			}
			stack = append(stack, trieFrame{
				off:     int(childOff),
				baseLen: curLen,
				edge:    edge,
				depth:   nextDepth,
			})
		}

		// Reverse newly pushed siblings so LIFO pop visits them in edge order.
		slices.Reverse(stack[startStack:])
	}

	slices.SortFunc(exports, func(a, b Export) int {
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(a.RawName, b.RawName); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Offset, b.Offset); c != 0 {
			return c
		}
		return cmp.Compare(a.Flags, b.Flags)
	})
	return exports, nil
}

// edgeMatchesPrefix reports whether appending edge to a prefix of length curLen
// (which already matches prefix[:min(curLen, len(prefix))]) remains compatible
// with prefix.
func edgeMatchesPrefix(curLen int, edge []byte, prefix string) bool {
	if curLen >= len(prefix) {
		return true
	}
	rem := prefix[curLen:]
	n := len(edge)
	if n > len(rem) {
		n = len(rem)
	}
	for i := range n {
		if edge[i] != rem[i] {
			return false
		}
	}
	return true
}

func parseTerminal(term []byte, rawName []byte) (Export, error) {
	flags, n, err := readULEB128(term)
	if err != nil {
		return Export{}, fmt.Errorf("flags: %w", err)
	}
	term = term[n:]

	raw := string(rawName)
	exp := Export{
		Name:    strings.TrimPrefix(raw, "_"),
		RawName: raw,
		Flags:   flags,
	}

	switch {
	case flags&exportFlagReexport != 0:
		_, n, err := readULEB128(term) // library ordinal
		if err != nil {
			return Export{}, fmt.Errorf("reexport ordinal: %w", err)
		}
		term = term[n:]
		if bytes.IndexByte(term, 0) < 0 {
			return Export{}, fmt.Errorf("reexport import name: %w", errTruncated)
		}
		exp.Reexport = true
	case flags&exportFlagStubAndResolver != 0:
		stubOff, n, err := readULEB128(term)
		if err != nil {
			return Export{}, fmt.Errorf("stub offset: %w", err)
		}
		term = term[n:]
		if _, _, err := readULEB128(term); err != nil { // resolver offset
			return Export{}, fmt.Errorf("resolver offset: %w", err)
		}
		exp.Offset = stubOff
		exp.StubAndResolver = true
	default:
		off, _, err := readULEB128(term)
		if err != nil {
			return Export{}, fmt.Errorf("symbol offset: %w", err)
		}
		exp.Offset = off
	}
	return exp, nil
}

func readULEB128(data []byte) (uint64, int, error) {
	var val uint64
	var shift uint
	for i, b := range data {
		if shift == 63 && b > 1 {
			return 0, 0, errULEB128Overflow
		}
		if shift > 63 {
			return 0, 0, errULEB128Overflow
		}
		val |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return val, i + 1, nil
		}
		shift += 7
	}
	return 0, 0, errTruncated
}

// Mach-O 64-bit header and load-command constants from <mach-o/loader.h>.
const (
	mhMagic64         uint32 = 0xfeedfacf
	machHeader64Size         = 32
	lcSegment64       uint32 = 0x19
	lcDyldInfo        uint32 = 0x22
	lcDyldInfoOnly    uint32 = 0x80000022
	lcDyldExportsTrie uint32 = 0x80000033

	segmentCommand64Size    = 72
	linkeditDataCommandSize = 16
	dyldInfoCommandSize     = 48
	maxLoadCommandsSize     = 64 << 20
	maxExportTrieSize       = 256 << 20
)

type macho64ExportLayout struct {
	textVMAddr       uint64
	linkeditVMAddr   uint64
	linkeditVMSize   uint64
	linkeditFileOff  uint64
	linkeditFileSize uint64
	exportOff        uint32
	exportSize       uint32
	hasExportInfo    bool
}

func parseMachO64Header(hdr []byte) (ncmds, sizeofcmds uint32, err error) {
	if len(hdr) < machHeader64Size {
		return 0, 0, errors.New("machoexport: truncated mach_header_64")
	}
	magic := binary.LittleEndian.Uint32(hdr[0:4])
	if magic != mhMagic64 {
		return 0, 0, fmt.Errorf("machoexport: unsupported Mach-O magic %#x (want %#x)", magic, mhMagic64)
	}
	ncmds = binary.LittleEndian.Uint32(hdr[16:20])
	sizeofcmds = binary.LittleEndian.Uint32(hdr[20:24])
	if sizeofcmds > maxLoadCommandsSize {
		return 0, 0, fmt.Errorf("machoexport: load commands size %d exceeds limit %d", sizeofcmds, maxLoadCommandsSize)
	}
	return ncmds, sizeofcmds, nil
}

func parseMachO64LoadCommands(cmds []byte, ncmds uint32) (macho64ExportLayout, error) {
	var (
		layout         macho64ExportLayout
		hasText        bool
		hasLinkedit    bool
		hasExportsTrie bool
		hasDyldInfo    bool
		dyldInfoOff    uint32
		dyldInfoSize   uint32
	)

	var off uint64
	for i := range ncmds {
		if off+8 > uint64(len(cmds)) {
			return macho64ExportLayout{}, fmt.Errorf("machoexport: load command %d truncated", i)
		}
		cmd := binary.LittleEndian.Uint32(cmds[off : off+4])
		cmdsize := binary.LittleEndian.Uint32(cmds[off+4 : off+8])
		if cmdsize < 8 || off+uint64(cmdsize) > uint64(len(cmds)) {
			return macho64ExportLayout{}, fmt.Errorf("machoexport: load command %d invalid size %d", i, cmdsize)
		}
		lc := cmds[off : off+uint64(cmdsize)]
		off += uint64(cmdsize)

		switch cmd {
		case lcSegment64:
			if len(lc) < segmentCommand64Size {
				return macho64ExportLayout{}, fmt.Errorf("machoexport: LC_SEGMENT_64 command %d too small (%d)", i, len(lc))
			}
			segname := cStringBytes(lc[8:24])
			vmaddr := binary.LittleEndian.Uint64(lc[24:32])
			vmsize := binary.LittleEndian.Uint64(lc[32:40])
			fileoff := binary.LittleEndian.Uint64(lc[40:48])
			filesize := binary.LittleEndian.Uint64(lc[48:56])
			switch segname {
			case "__TEXT":
				hasText = true
				layout.textVMAddr = vmaddr
			case "__LINKEDIT":
				hasLinkedit = true
				layout.linkeditVMAddr = vmaddr
				layout.linkeditVMSize = vmsize
				layout.linkeditFileOff = fileoff
				layout.linkeditFileSize = filesize
			}
		case lcDyldExportsTrie:
			if len(lc) < linkeditDataCommandSize {
				return macho64ExportLayout{}, fmt.Errorf("machoexport: LC_DYLD_EXPORTS_TRIE command %d too small (%d)", i, len(lc))
			}
			layout.exportOff = binary.LittleEndian.Uint32(lc[8:12])
			layout.exportSize = binary.LittleEndian.Uint32(lc[12:16])
			hasExportsTrie = true
		case lcDyldInfo, lcDyldInfoOnly:
			if len(lc) < dyldInfoCommandSize {
				return macho64ExportLayout{}, fmt.Errorf("machoexport: LC_DYLD_INFO command %d too small (%d)", i, len(lc))
			}
			dyldInfoOff = binary.LittleEndian.Uint32(lc[40:44])
			dyldInfoSize = binary.LittleEndian.Uint32(lc[44:48])
			hasDyldInfo = true
		}
	}

	if !hasText {
		return macho64ExportLayout{}, errors.New("machoexport: missing __TEXT segment")
	}
	if !hasLinkedit {
		return macho64ExportLayout{}, errors.New("machoexport: missing __LINKEDIT segment")
	}
	if hasExportsTrie {
		layout.hasExportInfo = true
	} else if hasDyldInfo {
		layout.exportOff = dyldInfoOff
		layout.exportSize = dyldInfoSize
		layout.hasExportInfo = true
	}
	return layout, nil
}

func (l macho64ExportLayout) trieAddress(header uintptr, slide int64) (uintptr, int, error) {
	if !l.hasExportInfo || l.exportSize == 0 {
		return 0, 0, nil
	}
	computedSlide := uint64(header) - l.textVMAddr
	if computedSlide != uint64(slide) {
		return 0, 0, fmt.Errorf("machoexport: image slide mismatch: header-__TEXT=%#x, dyld slide=%#x", computedSlide, uint64(slide))
	}
	dataOff := uint64(l.exportOff)
	dataSize := uint64(l.exportSize)
	if dataSize > maxExportTrieSize {
		return 0, 0, fmt.Errorf("machoexport: export trie size %d exceeds limit %d", dataSize, maxExportTrieSize)
	}
	if dataOff < l.linkeditFileOff {
		return 0, 0, fmt.Errorf("machoexport: export trie offset %#x precedes __LINKEDIT fileoff %#x", dataOff, l.linkeditFileOff)
	}
	relOff := dataOff - l.linkeditFileOff
	if relOff > l.linkeditVMSize || dataSize > l.linkeditVMSize-relOff {
		return 0, 0, fmt.Errorf("machoexport: export trie [%#x,+%#x) exceeds __LINKEDIT vmsize %#x", relOff, dataSize, l.linkeditVMSize)
	}
	if l.linkeditFileSize > 0 && (relOff > l.linkeditFileSize || dataSize > l.linkeditFileSize-relOff) {
		return 0, 0, fmt.Errorf("machoexport: export trie [%#x,+%#x) exceeds __LINKEDIT filesize %#x", relOff, dataSize, l.linkeditFileSize)
	}
	linkeditBase := computedSlide + l.linkeditVMAddr - l.linkeditFileOff
	trieAddr := uintptr(linkeditBase + dataOff)
	return trieAddr, int(dataSize), nil
}

func cStringBytes(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

const section64Size = 80
const lcReexportDylib = 0x8000001f

func parseMachO64Reexports(cmds []byte, ncmds uint32) ([]string, error) {
	var out []string
	var off uint64
	for i := range ncmds {
		if off+8 > uint64(len(cmds)) {
			return nil, fmt.Errorf("machoexport: load command %d truncated", i)
		}
		cmd := binary.LittleEndian.Uint32(cmds[off : off+4])
		cmdsize := binary.LittleEndian.Uint32(cmds[off+4 : off+8])
		if cmdsize < 8 || off+uint64(cmdsize) > uint64(len(cmds)) {
			return nil, fmt.Errorf("machoexport: load command %d invalid size %d", i, cmdsize)
		}
		lc := cmds[off : off+uint64(cmdsize)]
		off += uint64(cmdsize)

		if cmd != lcReexportDylib {
			continue
		}
		if len(lc) < 24 {
			return nil, fmt.Errorf("machoexport: LC_REEXPORT_DYLIB command %d too small (%d)", i, len(lc))
		}
		nameOff := uint64(binary.LittleEndian.Uint32(lc[8:12]))
		if nameOff >= uint64(len(lc)) {
			return nil, fmt.Errorf("machoexport: LC_REEXPORT_DYLIB command %d name offset %d out of range", i, nameOff)
		}
		if p := cStringBytes(lc[nameOff:]); p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

func parseMachO64Section(cmds []byte, ncmds uint32, wantSeg, wantSect string) (vmaddr, size uint64, ok bool, err error) {
	var off uint64
	for i := range ncmds {
		if off+8 > uint64(len(cmds)) {
			return 0, 0, false, fmt.Errorf("machoexport: load command %d truncated", i)
		}
		cmd := binary.LittleEndian.Uint32(cmds[off : off+4])
		cmdsize := binary.LittleEndian.Uint32(cmds[off+4 : off+8])
		if cmdsize < 8 || off+uint64(cmdsize) > uint64(len(cmds)) {
			return 0, 0, false, fmt.Errorf("machoexport: load command %d invalid size %d", i, cmdsize)
		}
		lc := cmds[off : off+uint64(cmdsize)]
		off += uint64(cmdsize)

		if cmd != lcSegment64 {
			continue
		}
		if len(lc) < segmentCommand64Size {
			return 0, 0, false, fmt.Errorf("machoexport: LC_SEGMENT_64 command %d too small (%d)", i, len(lc))
		}
		if cStringBytes(lc[8:24]) != wantSeg {
			continue
		}
		nsects := binary.LittleEndian.Uint32(lc[64:68])
		sectOff := uint64(segmentCommand64Size)
		for j := range nsects {
			if sectOff+section64Size > uint64(len(lc)) {
				return 0, 0, false, fmt.Errorf("machoexport: segment %s section %d truncated", wantSeg, j)
			}
			sect := lc[sectOff : sectOff+section64Size]
			sectOff += section64Size
			if cStringBytes(sect[0:16]) == wantSect {
				return binary.LittleEndian.Uint64(sect[32:40]), binary.LittleEndian.Uint64(sect[40:48]), true, nil
			}
		}
	}
	return 0, 0, false, nil
}
