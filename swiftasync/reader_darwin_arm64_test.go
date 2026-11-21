//go:build darwin && arm64

package swiftasync_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftasync"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	symReadReaderErrorDeinits = "$s16swiftasyncreader22readReaderErrorDeinitsSiyF"
	symMakeByteAsyncStream    = "$s16swiftasyncreader19makeByteAsyncStreamyScSys5UInt8VGSiF"
	symMakeChunkAsyncStream   = "$s16swiftasyncreader20makeChunkAsyncStreamyScSySays5UInt8VGGSi_SitF"
	symThrowingByteSeqMeta    = "$s16swiftasyncreader15ThrowingByteSeqVMa"
	symMakeThrowingByteSeq    = "$s16swiftasyncreader19makeThrowingByteSeqyAA0cdE0VSi_SitF"
)

var (
	readerFixtureOnce sync.Once
	readerFixtureLib  string
	readerFixtureErr  error
)

func buildReaderFixture(t *testing.T) string {
	t.Helper()
	readerFixtureOnce.Do(func() {
		src := filepath.Join("testdata", "readerfixture.swift")
		dir, err := fixture.BuildAs("swiftasyncreader", src)
		if err != nil {
			readerFixtureErr = err
			return
		}
		readerFixtureLib = filepath.Join(dir, "libswiftasyncreader.dylib")
	})
	if readerFixtureErr != nil {
		t.Fatalf("build readerfixture: %v", readerFixtureErr)
	}
	return readerFixtureLib
}

func openReaderTestRuntime(t *testing.T) (*swiftasync.Runtime, *swiftruntime.Runtime, string) {
	t.Helper()
	lib := buildReaderFixture(t)
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatalf("swiftruntime.Open: %v", err)
	}
	if err := rt.Load(lib); err != nil {
		rt.Close()
		t.Fatalf("rt.Load(%s): %v", lib, err)
	}
	conc, err := swiftruntime.OpenConcurrency()
	if err != nil {
		rt.Close()
		t.Fatalf("swiftruntime.OpenConcurrency: %v", err)
	}
	art, err := swiftasync.New(rt, conc)
	if err != nil {
		rt.Close()
		t.Fatalf("swiftasync.New: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := art.Shutdown(ctx); err != nil {
			t.Errorf("swiftasync.Shutdown: %v", err)
		}
		rt.Close()
	})
	return art, rt, lib
}

func readUInt8FromMV(mv *swiftruntime.ManagedValue) (byte, error) {
	b := *(*byte)(mv.Pointer())
	runtime.KeepAlive(mv)
	return b, nil
}

func readByteArrayFromMV(mv *swiftruntime.ManagedValue) ([]byte, error) {
	bufPtr := *(*unsafe.Pointer)(mv.Pointer())
	hdr, err := swiftarray.ReadHeader(bufPtr)
	if err != nil {
		runtime.KeepAlive(mv)
		return nil, err
	}
	if hdr.Count == 0 {
		runtime.KeepAlive(mv)
		return nil, nil
	}
	elems := unsafe.Add(bufPtr, unsafe.Sizeof(swiftarray.Header{}))
	out := make([]byte, hdr.Count)
	copy(out, unsafe.Slice((*byte)(elems), hdr.Count))
	runtime.KeepAlive(mv)
	return out, nil
}

func wantBytePayload(count int) []byte {
	out := make([]byte, count)
	for i := range count {
		out[i] = byte((i*31 + 7) & 0xff)
	}
	return out
}

func wantChunkPayload(chunks, chunkLen int) []byte {
	out := make([]byte, chunks*chunkLen)
	for c := range chunks {
		for j := range chunkLen {
			idx := c*chunkLen + j
			out[idx] = byte((idx*17 + 3) & 0xff)
		}
	}
	return out
}

func TestAsyncStreamByteReaderAndBalance(t *testing.T) {
	art, rt, lib := openReaderTestRuntime(t)
	ctx := context.Background()

	uint8Type, err := rt.TypeByMangledName("s5UInt8V")
	if err != nil {
		t.Fatalf("UInt8 type: %v", err)
	}
	byteStreamType := streamTypeFromAccessor(t, rt, concSym(t, "$sScSMa"), uint8Type.Pointer())
	makeByteStreamFn := streamSym(t, lib, symMakeByteAsyncStream)

	openBytes := func(count int) *swiftasync.ByteReader {
		seqMV := callSret(t, makeByteStreamFn, 0, byteStreamType, swiftcall.Int(uintptr(count)))
		raw, elemType, err := art.OpenAsyncSequence(seqMV)
		if err != nil {
			seqMV.Destroy()
			t.Fatalf("OpenAsyncSequence(AsyncStream<UInt8>): %v", err)
		}
		if err := seqMV.Destroy(); err != nil {
			raw.Close()
			t.Fatalf("seqMV.Destroy: %v", err)
		}
		if elemType.Pointer() != uint8Type.Pointer() {
			raw.Close()
			t.Fatalf("elemType = %s, want UInt8", elemType.Name())
		}
		mapped := swiftasync.MapStream(raw, readUInt8FromMV, nil)
		return swiftasync.NewByteReader(ctx, mapped)
	}

	// 1. io.ReadAll against real Swift AsyncStream<UInt8>.
	want := wantBytePayload(37)
	r := openBytes(len(want))
	got, err := io.ReadAll(r)
	if err != nil {
		r.Close()
		t.Fatalf("io.ReadAll(ByteReader): %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("ByteReader.Close: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("second ByteReader.Close: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ByteReader ReadAll = %x, want %x", got, want)
	}

	// 2. Short 3-byte Read + ReadByte interleaving.
	r2 := openBytes(len(want))
	var shortGot []byte
	b0, err := r2.ReadByte()
	if err != nil {
		r2.Close()
		t.Fatalf("ReadByte: %v", err)
	}
	shortGot = append(shortGot, b0)
	buf := make([]byte, 3)
	for {
		n, err := r2.Read(buf)
		shortGot = append(shortGot, buf[:n]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			r2.Close()
			t.Fatalf("Read(3): %v", err)
		}
	}
	if err := r2.Close(); err != nil {
		t.Fatalf("r2.Close: %v", err)
	}
	if !bytes.Equal(shortGot, want) {
		t.Fatalf("ByteReader short reads = %x, want %x", shortGot, want)
	}

	// 3. Ownership balance on real Swift AsyncStream<UInt8> + ByteReader.
	assertAsyncBalance(t, 240,
		func(n int) {
			for range n {
				br := openBytes(8)
				if _, err := io.ReadAll(br); err != nil {
					br.Close()
					t.Fatalf("balanced io.ReadAll: %v", err)
				}
				if err := br.Close(); err != nil {
					t.Fatalf("balanced Close: %v", err)
				}
			}
		},
		func(n int) {
			for range n {
				// Deliberately skip destroying the AsyncStream<UInt8> storage to leak heap blocks.
				seqMV := callSret(t, makeByteStreamFn, 0, byteStreamType, swiftcall.Int(8))
				seqMV.Discard()
			}
		},
	)
}

func TestAsyncStreamChunkReaderAndBalance(t *testing.T) {
	art, rt, lib := openReaderTestRuntime(t)
	ctx := context.Background()

	byteArrayType, err := rt.TypeByMangledName("Says5UInt8VG")
	if err != nil {
		t.Fatalf("Array<UInt8> type: %v", err)
	}
	chunkStreamType := streamTypeFromAccessor(t, rt, concSym(t, "$sScSMa"), byteArrayType.Pointer())
	makeChunkStreamFn := streamSym(t, lib, symMakeChunkAsyncStream)

	openChunks := func(chunks, chunkLen int) *swiftasync.ChunkReader {
		seqMV := callSret(t, makeChunkStreamFn, 0, chunkStreamType, swiftcall.Int(uintptr(chunks)), swiftcall.Int(uintptr(chunkLen)))
		raw, elemType, err := art.OpenAsyncSequence(seqMV)
		if err != nil {
			seqMV.Destroy()
			t.Fatalf("OpenAsyncSequence(AsyncStream<[UInt8]>): %v", err)
		}
		if err := seqMV.Destroy(); err != nil {
			raw.Close()
			t.Fatalf("seqMV.Destroy: %v", err)
		}
		if elemType.Pointer() != byteArrayType.Pointer() {
			raw.Close()
			t.Fatalf("elemType = %s, want Array<UInt8>", elemType.Name())
		}
		mapped := swiftasync.MapStream(raw, readByteArrayFromMV, nil)
		return swiftasync.NewChunkReader(ctx, mapped)
	}

	// 1. io.ReadAll against real Swift AsyncStream<[UInt8]> (with embedded empty chunk).
	want := wantChunkPayload(4, 19)
	r := openChunks(4, 19)
	got, err := io.ReadAll(r)
	if err != nil {
		r.Close()
		t.Fatalf("io.ReadAll(ChunkReader): %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("ChunkReader.Close: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ChunkReader ReadAll len=%d, want len=%d", len(got), len(want))
	}

	// 2. Short 3-byte Read across 19-byte Swift [UInt8] chunks.
	r2 := openChunks(4, 19)
	buf := make([]byte, 3)
	var shortGot []byte
	for {
		n, err := r2.Read(buf)
		shortGot = append(shortGot, buf[:n]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			r2.Close()
			t.Fatalf("ChunkReader Read(3): %v", err)
		}
	}
	if err := r2.Close(); err != nil {
		t.Fatalf("r2.Close: %v", err)
	}
	if !bytes.Equal(shortGot, want) {
		t.Fatalf("ChunkReader short reads mismatch: got %d bytes, want %d", len(shortGot), len(want))
	}

	// 3. Ownership balance on heap-allocated Swift [UInt8] chunks via ChunkReader.
	assertAsyncBalance(t, 240,
		func(n int) {
			for range n {
				cr := openChunks(2, 64)
				if _, err := io.ReadAll(cr); err != nil {
					cr.Close()
					t.Fatalf("balanced ChunkReader ReadAll: %v", err)
				}
				if err := cr.Close(); err != nil {
					t.Fatalf("balanced ChunkReader Close: %v", err)
				}
			}
		},
		func(n int) {
			for range n {
				seqMV := callSret(t, makeChunkStreamFn, 0, chunkStreamType, swiftcall.Int(2), swiftcall.Int(64))
				raw, _, err := art.OpenAsyncSequence(seqMV)
				if err != nil {
					seqMV.Destroy()
					t.Fatalf("OpenAsyncSequence: %v", err)
				}
				_ = seqMV.Destroy()
				for mv, err := range raw.All(ctx) {
					if err != nil {
						raw.Close()
						t.Fatalf("All: %v", err)
					}
					// Deliberately Discard instead of Destroy to leak Swift [UInt8] heap buffers.
					mv.Discard()
				}
				_ = raw.Close()
			}
		},
	)
}

func TestAsyncByteReaderSwiftErrorUnwrap(t *testing.T) {
	art, rt, lib := openReaderTestRuntime(t)
	ctx := context.Background()

	seqType := streamTypeFromAccessor(t, rt, streamSym(t, lib, symThrowingByteSeqMeta))
	beforeErrs := streamCallInt(t, lib, symReadReaderErrorDeinits)

	seqMV := callSret(t, streamSym(t, lib, symMakeThrowingByteSeq), 0, seqType, swiftcall.Int(10), swiftcall.Int(5))
	raw, _, err := art.OpenAsyncSequence(seqMV)
	if err != nil {
		seqMV.Destroy()
		t.Fatalf("OpenAsyncSequence(ThrowingByteSeq): %v", err)
	}
	if err := seqMV.Destroy(); err != nil {
		raw.Close()
		t.Fatalf("seqMV.Destroy: %v", err)
	}
	r := swiftasync.NewByteReader(ctx, swiftasync.MapStream(raw, readUInt8FromMV, nil))
	got, err := io.ReadAll(r)
	if closeErr := r.Close(); closeErr != nil {
		t.Fatalf("ByteReader.Close: %v", closeErr)
	}

	wantPartial := wantBytePayload(5)
	if !bytes.Equal(got, wantPartial) {
		t.Fatalf("partial bytes = %x, want %x", got, wantPartial)
	}
	if err == nil {
		t.Fatal("ThrowingByteSeq ReadAll succeeded, want Swift error")
	}

	var asyncErr *swiftasync.Error
	if !errors.As(err, &asyncErr) {
		t.Fatalf("errors.As(*swiftasync.Error) failed for %T (%v)", err, err)
	}
	if asyncErr.TypeName != "swiftasyncreader.ReaderFailure" || asyncErr.Description != "reader failed at byte 5" {
		t.Fatalf("asyncErr = %+v, want ReaderFailure at byte 5", asyncErr)
	}

	var swiftErr *swiftruntime.SwiftError
	if !errors.As(err, &swiftErr) || swiftErr.Ptr == 0 || swiftErr.Ptr != asyncErr.Ptr {
		t.Fatalf("errors.As(*swiftruntime.SwiftError) = %+v, want Ptr=%#x", swiftErr, asyncErr.Ptr)
	}

	if delta := streamCallInt(t, lib, symReadReaderErrorDeinits) - beforeErrs; delta != 1 {
		t.Fatalf("ReaderFailure deinit delta = %d, want 1", delta)
	}
}
