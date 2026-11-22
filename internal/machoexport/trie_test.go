package machoexport

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

// trieNode is a small test helper for encoding valid Mach-O export tries.
type trieNode struct {
	terminal []byte // raw terminal payload (excluding terminalSize prefix)
	edges    []trieEdge
}

type trieEdge struct {
	label string
	child *trieNode
}

func appendULEB128(dst []byte, v uint64) []byte {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		dst = append(dst, b)
		if v == 0 {
			return dst
		}
	}
}

func regularTerminal(flags, offset uint64) []byte {
	var b []byte
	b = appendULEB128(b, flags)
	b = appendULEB128(b, offset)
	return b
}

func reexportTerminal(flags, ordinal uint64, importName string) []byte {
	var b []byte
	b = appendULEB128(b, flags|exportFlagReexport)
	b = appendULEB128(b, ordinal)
	b = append(b, importName...)
	b = append(b, 0)
	return b
}

func stubResolverTerminal(flags, stubOff, resolverOff uint64) []byte {
	var b []byte
	b = appendULEB128(b, flags|exportFlagStubAndResolver)
	b = appendULEB128(b, stubOff)
	b = appendULEB128(b, resolverOff)
	return b
}

// encodeTrie serializes root into Mach-O export trie bytes using fixed-point
// offset relaxation (matching ld64's layout loop).
func encodeTrie(root *trieNode) []byte {
	var nodes []*trieNode
	var collect func(*trieNode)
	collect = func(n *trieNode) {
		nodes = append(nodes, n)
		for _, e := range n.edges {
			collect(e.child)
		}
	}
	collect(root)

	offsets := make(map[*trieNode]uint64, len(nodes))
	for range 16 {
		var cur uint64
		changed := false
		for _, n := range nodes {
			if offsets[n] != cur {
				offsets[n] = cur
				changed = true
			}
			cur += uint64(len(encodeNode(n, offsets)))
		}
		if !changed {
			break
		}
	}

	var out []byte
	for _, n := range nodes {
		out = append(out, encodeNode(n, offsets)...)
	}
	return out
}

func encodeNode(n *trieNode, offsets map[*trieNode]uint64) []byte {
	var b []byte
	b = appendULEB128(b, uint64(len(n.terminal)))
	b = append(b, n.terminal...)
	b = append(b, byte(len(n.edges)))
	for _, e := range n.edges {
		b = append(b, e.label...)
		b = append(b, 0)
		b = appendULEB128(b, offsets[e.child])
	}
	return b
}

func TestParseTrieEmpty(t *testing.T) {
	got, err := ParseTrie(nil, "")
	if err != nil {
		t.Fatalf("ParseTrie(nil): unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ParseTrie(nil) = %v, want empty", got)
	}

	got, err = ParseTrie([]byte{}, "_$s")
	if err != nil {
		t.Fatalf("ParseTrie(empty): unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ParseTrie(empty) = %v, want empty", got)
	}
}

func TestParseTrieNormalAndSpecialKinds(t *testing.T) {
	root := &trieNode{
		edges: []trieEdge{
			{
				label: "_",
				child: &trieNode{
					edges: []trieEdge{
						{
							label: "$s8MyModule",
							child: &trieNode{
								edges: []trieEdge{
									{
										label: "3addyS2i_SitF",
										child: &trieNode{terminal: regularTerminal(exportFlagKindRegular, 0x1234)},
									},
									{
										label: "3mulyS2i_SitF",
										child: &trieNode{terminal: regularTerminal(exportFlagKindRegular|exportFlagWeakDefinition, 0x20000)},
									},
									{
										label: "5reexpV",
										child: &trieNode{terminal: reexportTerminal(0, 2, "_$sOther")},
									},
									{
										label: "6sameV",
										child: &trieNode{terminal: reexportTerminal(0, 1, "")},
									},
									{
										label: "7stubV",
										child: &trieNode{terminal: stubResolverTerminal(0, 0x400, 0x800)},
									},
								},
							},
						},
						{
							label: "_double_under",
							child: &trieNode{terminal: regularTerminal(exportFlagKindAbsolute, 0xdeadbeef)},
						},
						{
							label: "tls_var",
							child: &trieNode{terminal: regularTerminal(exportFlagKindThreadLocal, 0x90)},
						},
					},
				},
			},
			{
				label: "no_underscore",
				child: &trieNode{terminal: regularTerminal(exportFlagKindRegular, 0x55)},
			},
		},
	}

	data := encodeTrie(root)

	got, err := ParseTrie(data, "")
	if err != nil {
		t.Fatalf("ParseTrie all: %v", err)
	}
	want := []Export{
		{
			Name:    "$s8MyModule3addyS2i_SitF",
			RawName: "_$s8MyModule3addyS2i_SitF",
			Flags:   exportFlagKindRegular,
			Offset:  0x1234,
		},
		{
			Name:    "$s8MyModule3mulyS2i_SitF",
			RawName: "_$s8MyModule3mulyS2i_SitF",
			Flags:   exportFlagKindRegular | exportFlagWeakDefinition,
			Offset:  0x20000,
		},
		{
			Name:     "$s8MyModule5reexpV",
			RawName:  "_$s8MyModule5reexpV",
			Flags:    exportFlagReexport,
			Reexport: true,
		},
		{
			Name:     "$s8MyModule6sameV",
			RawName:  "_$s8MyModule6sameV",
			Flags:    exportFlagReexport,
			Reexport: true,
		},
		{
			Name:            "$s8MyModule7stubV",
			RawName:         "_$s8MyModule7stubV",
			Flags:           exportFlagStubAndResolver,
			Offset:          0x400,
			StubAndResolver: true,
		},
		{
			Name:    "_double_under",
			RawName: "__double_under",
			Flags:   exportFlagKindAbsolute,
			Offset:  0xdeadbeef,
		},
		{
			Name:    "no_underscore",
			RawName: "no_underscore",
			Flags:   exportFlagKindRegular,
			Offset:  0x55,
		},
		{
			Name:    "tls_var",
			RawName: "_tls_var",
			Flags:   exportFlagKindThreadLocal,
			Offset:  0x90,
		},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseTrie all:\ngot:  %#v\nwant: %#v", got, want)
	}

	// Prefix query "_$s" returns only Swift exports.
	swiftGot, err := ParseTrie(data, "_$s")
	if err != nil {
		t.Fatalf("ParseTrie _$s: %v", err)
	}
	if !slices.Equal(swiftGot, want[:5]) {
		t.Fatalf("ParseTrie _$s:\ngot:  %#v\nwant: %#v", swiftGot, want[:5])
	}

	// Non-matching prefix returns empty without error.
	none, err := ParseTrie(data, "_$sNoSuchModule")
	if err != nil {
		t.Fatalf("ParseTrie non-matching prefix: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("ParseTrie non-matching prefix = %v, want empty", none)
	}
}

func TestParseTriePrefixPruningSkipsUnrelatedSubtrees(t *testing.T) {
	// Construct a trie whose root has two edges:
	//   - "_OBJC_CLASS_$_Foo" pointing to a corrupt/self-looping node
	//   - "_$sGood" pointing to a valid terminal node
	// Querying prefix "_$s" must prune "_OBJC_..." at the root and never visit
	// the corrupt subtree.
	var buf []byte
	// Reserve root: terminalSize=0, childCount=2
	// Edge 1: "_OBJC_CLASS_$_Foo\0" -> offset 0 (cycle if ever visited!)
	// Edge 2: "_$sGood\0" -> offset of valid leaf
	edge1 := append([]byte("_OBJC_CLASS_$_Foo\x00"), 0x00)
	// Calculate leaf offset: 2 (root header) + len(edge1) + len("_$sGood\x00") + 1 (1-byte offset)
	leafOff := uint64(2 + len(edge1) + len("_$sGood\x00") + 1)
	buf = append(buf, 0x00, 0x02) // root: termSize=0, childCount=2
	buf = append(buf, edge1...)
	buf = append(buf, "_$sGood\x00"...)
	buf = appendULEB128(buf, leafOff)
	if uint64(len(buf)) != leafOff {
		t.Fatalf("internal test offset mismatch: %d != %d", len(buf), leafOff)
	}
	// Leaf node: termSize=2, flags=0, offset=0x42, childCount=0
	buf = append(buf, 0x02, 0x00, 0x42, 0x00)

	// Querying "_$s" must succeed and return only $sGood.
	got, err := ParseTrie(buf, "_$s")
	if err != nil {
		t.Fatalf("ParseTrie pruned: unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Name != "$sGood" || got[0].Offset != 0x42 {
		t.Fatalf("ParseTrie pruned = %#v, want single $sGood@0x42", got)
	}

	// Querying "" must visit "_OBJC_..." and detect the cycle at offset 0.
	if _, err := ParseTrie(buf, ""); err == nil {
		t.Fatal("ParseTrie unpruned: expected cycle error, got nil")
	}
}

func TestParseTriePrefixBoundaryCases(t *testing.T) {
	// Node at exact prefix "_$s" is itself terminal AND has a child "_$sMore".
	root := &trieNode{
		terminal: regularTerminal(0, 0x10), // "" (shorter than prefix)
		edges: []trieEdge{
			{
				label: "_",
				child: &trieNode{
					terminal: regularTerminal(0, 0x20), // "_" (shorter than prefix)
					edges: []trieEdge{
						{
							label: "$s",
							child: &trieNode{
								terminal: regularTerminal(0, 0x30), // "_$s" (exact prefix length)
								edges: []trieEdge{
									{
										label: "More",
										child: &trieNode{terminal: regularTerminal(0, 0x40)},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	data := encodeTrie(root)
	got, err := ParseTrie(data, "_$s")
	if err != nil {
		t.Fatalf("ParseTrie: %v", err)
	}
	want := []Export{
		{Name: "$s", RawName: "_$s", Offset: 0x30},
		{Name: "$sMore", RawName: "_$sMore", Offset: 0x40},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestParseTrieMalformed(t *testing.T) {
	// Build a small DAG bomb (10 levels, each branching twice to next level ->
	// 1024 paths in ~100 bytes; visited-offset check must reject immediately).
	var dag []byte
	const levels = 10
	// Node i sits at offset i*8: termSize=0, childCount=2, "a\0" -> (i+1)*8, "b\0" -> (i+1)*8 (8 bytes each).
	for i := range levels {
		next := uint64((i + 1) * 8)
		dag = append(dag, 0x00, 0x02, 'a', 0x00)
		dag = appendULEB128(dag, next)
		dag = append(dag, 'b', 0x00)
		dag = appendULEB128(dag, next)
	}
	dag = append(dag, 0x02, 0x00, 0x01, 0x00) // terminal leaf

	// Build a chain exceeding maxTrieDepth (maxTrieDepth+2 nodes, 5 bytes each).
	var deep []byte
	const deepNodes = maxTrieDepth + 2
	// Compute offsets via two passes since offsets exceed 127.
	deepOffs := make([]uint64, deepNodes+1)
	for range 8 {
		var cur uint64
		for i := range deepNodes {
			deepOffs[i] = cur
			cur += 4 + uint64(len(appendULEB128(nil, deepOffs[i+1])))
		}
		deepOffs[deepNodes] = cur
	}
	for i := range deepNodes {
		deep = append(deep, 0x00, 0x01, 'a', 0x00)
		deep = appendULEB128(deep, deepOffs[i+1])
	}
	deep = append(deep, 0x00, 0x00)

	cases := []struct {
		name string
		data []byte
	}{
		{
			name: "truncated_terminal_size_uleb",
			data: []byte{0x80},
		},
		{
			name: "terminal_size_exceeds_data",
			data: []byte{0x10, 0x00, 0x00},
		},
		{
			name: "missing_child_count",
			data: []byte{0x00},
		},
		{
			name: "truncated_regular_terminal",
			data: []byte{0x01, 0x00, 0x00}, // flags=0, missing offset
		},
		{
			name: "truncated_reexport_no_nul",
			data: []byte{0x03, byte(exportFlagReexport), 0x01, 'x', 0x00},
		},
		{
			name: "truncated_stub_resolver",
			data: []byte{0x02, byte(exportFlagStubAndResolver), 0x10, 0x00},
		},
		{
			name: "unterminated_edge_label",
			data: []byte{0x00, 0x01, 'a', 'b'},
		},
		{
			name: "truncated_child_offset",
			data: []byte{0x00, 0x01, 'a', 0x00, 0x80},
		},
		{
			name: "child_offset_out_of_bounds",
			data: []byte{0x00, 0x01, 'a', 0x00, 0x7f},
		},
		{
			name: "uleb128_overflow_terminal_size",
			data: []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02, 0x00},
		},
		{
			name: "uleb128_overflow_flags",
			data: []byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02, 0x00},
		},
		{
			name: "self_loop_root",
			data: []byte{0x00, 0x01, 'a', 0x00, 0x00},
		},
		{
			name: "two_node_cycle",
			data: []byte{
				0x00, 0x01, 'a', 0x00, 0x05, // offset 0 -> 5
				0x00, 0x01, 'b', 0x00, 0x00, // offset 5 -> 0
			},
		},
		{
			name: "dag_shared_node",
			data: dag,
		},
		{
			name: "excessive_depth",
			data: deep,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseTrie(tc.data, ""); err == nil {
				t.Fatalf("ParseTrie(%s): expected error, got nil", tc.name)
			}
		})
	}
}

func TestParseMachO64LoadCommands(t *testing.T) {
	makeSeg := func(name string, vmaddr, vmsize, fileoff, filesize uint64) []byte {
		b := make([]byte, segmentCommand64Size)
		binary.LittleEndian.PutUint32(b[0:4], lcSegment64)
		binary.LittleEndian.PutUint32(b[4:8], segmentCommand64Size)
		copy(b[8:24], name)
		binary.LittleEndian.PutUint64(b[24:32], vmaddr)
		binary.LittleEndian.PutUint64(b[32:40], vmsize)
		binary.LittleEndian.PutUint64(b[40:48], fileoff)
		binary.LittleEndian.PutUint64(b[48:56], filesize)
		return b
	}
	makeExportsTrie := func(off, size uint32) []byte {
		b := make([]byte, linkeditDataCommandSize)
		binary.LittleEndian.PutUint32(b[0:4], lcDyldExportsTrie)
		binary.LittleEndian.PutUint32(b[4:8], linkeditDataCommandSize)
		binary.LittleEndian.PutUint32(b[8:12], off)
		binary.LittleEndian.PutUint32(b[12:16], size)
		return b
	}
	makeDyldInfo := func(cmd, off, size uint32) []byte {
		b := make([]byte, dyldInfoCommandSize)
		binary.LittleEndian.PutUint32(b[0:4], cmd)
		binary.LittleEndian.PutUint32(b[4:8], dyldInfoCommandSize)
		binary.LittleEndian.PutUint32(b[40:44], off)
		binary.LittleEndian.PutUint32(b[44:48], size)
		return b
	}

	// Case 1: LC_DYLD_EXPORTS_TRIE takes precedence over LC_DYLD_INFO_ONLY.
	var cmds []byte
	cmds = append(cmds, makeSeg("__TEXT", 0x100000, 0x4000, 0, 0x4000)...)
	cmds = append(cmds, makeSeg("__LINKEDIT", 0x108000, 0x4000, 0x8000, 0x4000)...)
	cmds = append(cmds, makeDyldInfo(lcDyldInfoOnly, 0x8100, 0x20)...)
	cmds = append(cmds, makeExportsTrie(0x8200, 0x50)...)

	layout, err := parseMachO64LoadCommands(cmds, 4)
	if err != nil {
		t.Fatalf("parseMachO64LoadCommands: %v", err)
	}
	if !layout.hasExportInfo || layout.exportOff != 0x8200 || layout.exportSize != 0x50 {
		t.Fatalf("got layout %+v, want exportOff=0x8200 exportSize=0x50", layout)
	}
	// Verify trieAddress with slide = 0x50000 (header = 0x150000).
	addr, size, err := layout.trieAddress(0x150000, 0x50000)
	if err != nil {
		t.Fatalf("trieAddress: %v", err)
	}
	// linkeditBase = 0x50000 + 0x108000 - 0x8000 = 0x150000; trieAddr = 0x150000 + 0x8200 = 0x158200.
	if addr != 0x158200 || size != 0x50 {
		t.Fatalf("trieAddress = (%#x, %#x), want (0x158200, 0x50)", addr, size)
	}

	// Slide mismatch must fail closed.
	if _, _, err := layout.trieAddress(0x150000, 0x60000); err == nil {
		t.Fatal("trieAddress with mismatched slide: expected error, got nil")
	}

	// Case 2: Fallback to LC_DYLD_INFO when LC_DYLD_EXPORTS_TRIE is absent.
	var fallbackCmds []byte
	fallbackCmds = append(fallbackCmds, makeSeg("__TEXT", 0, 0x4000, 0, 0x4000)...)
	fallbackCmds = append(fallbackCmds, makeSeg("__LINKEDIT", 0x4000, 0x2000, 0x4000, 0x2000)...)
	fallbackCmds = append(fallbackCmds, makeDyldInfo(lcDyldInfo, 0x4100, 0x80)...)
	layout2, err := parseMachO64LoadCommands(fallbackCmds, 3)
	if err != nil {
		t.Fatalf("parseMachO64LoadCommands fallback: %v", err)
	}
	if !layout2.hasExportInfo || layout2.exportOff != 0x4100 || layout2.exportSize != 0x80 {
		t.Fatalf("fallback layout = %+v, want exportOff=0x4100 exportSize=0x80", layout2)
	}

	// Case 3: Bad magic rejected.
	badHdr := make([]byte, machHeader64Size)
	binary.LittleEndian.PutUint32(badHdr[0:4], 0xfeedface) // 32-bit magic
	if _, _, err := parseMachO64Header(badHdr); err == nil {
		t.Fatal("parseMachO64Header(32-bit): expected error, got nil")
	}
}

func FuzzExportTrie(f *testing.F) {
	// Seed with valid tries and tricky edge cases.
	f.Add([]byte{}, "")
	f.Add([]byte{0x00, 0x00}, "")
	f.Add([]byte{0x00, 0x01, 'a', 0x00, 0x00}, "")
	f.Add(encodeTrie(&trieNode{
		edges: []trieEdge{
			{
				label: "_$s",
				child: &trieNode{
					edges: []trieEdge{
						{label: "Foo", child: &trieNode{terminal: regularTerminal(0, 0x100)}},
						{label: "Bar", child: &trieNode{terminal: reexportTerminal(0, 1, "_$sBaz")}},
						{label: "Stub", child: &trieNode{terminal: stubResolverTerminal(0, 0x200, 0x300)}},
					},
				},
			},
			{
				label: "_c_sym",
				child: &trieNode{terminal: regularTerminal(exportFlagWeakDefinition, 0x400)},
			},
		},
	}), "_$s")

	f.Fuzz(func(t *testing.T, data []byte, prefix string) {
		for _, p := range []string{"", "_$s", prefix} {
			exports, err := ParseTrie(data, p)
			if err != nil {
				continue
			}
			for i, e := range exports {
				if !strings.HasPrefix(e.RawName, p) {
					t.Fatalf("export %q does not match prefix %q", e.RawName, p)
				}
				if want := strings.TrimPrefix(e.RawName, "_"); e.Name != want {
					t.Fatalf("export Name = %q, want %q (RawName=%q)", e.Name, want, e.RawName)
				}
				if e.Address != 0 {
					t.Fatalf("ParseTrie export %q has non-zero Address %#x", e.Name, e.Address)
				}
				if i > 0 && exports[i-1].Name > e.Name {
					t.Fatalf("exports not sorted: %q > %q", exports[i-1].Name, e.Name)
				}
			}
		}
	})
}
