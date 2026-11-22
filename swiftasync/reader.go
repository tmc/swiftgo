package swiftasync

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
)

var (
	_ io.ReadCloser = (*ByteReader)(nil)
	_ io.ByteReader = (*ByteReader)(nil)
	_ io.ReadCloser = (*ChunkReader)(nil)
)

// ByteReader adapts a [*Stream] of bytes to [io.ReadCloser] and [io.ByteReader].
//
// [ByteReader.Read] pulls bytes from the underlying stream via [Stream.Next]
// until p is full, the stream ends, or an error occurs. [ByteReader.ReadByte]
// pulls a single byte. [ByteReader.Close] cancels any in-flight read and closes
// the underlying stream; it is safe to call multiple times.
//
// A zero-value ByteReader is safe to call: Read and ReadByte return
// [ErrStreamClosed], and Close returns nil.
type ByteReader struct {
	stream *Stream[byte]
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	closed bool
	eof    bool
	err    error
}

// NewByteReader returns a [ByteReader] that reads bytes from s using ctx.
//
// Closing the returned reader cancels its derived context and closes s.
func NewByteReader(ctx context.Context, s *Stream[byte]) *ByteReader {
	r := &ByteReader{stream: s}
	if ctx != nil {
		r.ctx, r.cancel = context.WithCancel(ctx)
	}
	return r
}

// Read pulls up to len(p) bytes from the underlying stream into p.
// It returns [io.EOF] when the stream completes, or any stream or context
// error encountered while pulling.
func (r *ByteReader) Read(p []byte) (int, error) {
	if r == nil || r.stream == nil {
		return 0, ErrStreamClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return 0, ErrStreamClosed
	}
	if r.ctx == nil {
		return 0, ErrNilContext
	}
	if len(p) == 0 {
		return 0, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	if r.eof {
		return 0, io.EOF
	}

	var n int
	for n < len(p) {
		b, ok, err := r.stream.Next(r.ctx)
		if err != nil {
			r.err = err
			r.cancel()
			return n, err
		}
		if !ok {
			r.eof = true
			r.cancel()
			if n > 0 {
				return n, nil
			}
			return 0, io.EOF
		}
		p[n] = b
		n++
	}
	return n, nil
}

// ReadByte pulls and returns a single byte from the underlying stream.
// It returns [io.EOF] when the stream completes, or any stream or context
// error encountered while pulling.
func (r *ByteReader) ReadByte() (byte, error) {
	if r == nil || r.stream == nil {
		return 0, ErrStreamClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return 0, ErrStreamClosed
	}
	if r.ctx == nil {
		return 0, ErrNilContext
	}
	if r.err != nil {
		return 0, r.err
	}
	if r.eof {
		return 0, io.EOF
	}

	b, ok, err := r.stream.Next(r.ctx)
	if err != nil {
		r.err = err
		r.cancel()
		return 0, err
	}
	if !ok {
		r.eof = true
		r.cancel()
		return 0, io.EOF
	}
	return b, nil
}

// Close cancels any in-flight read and closes the underlying stream.
// It is safe to call multiple times.
func (r *ByteReader) Close() error {
	if r == nil {
		return nil
	}
	if r.cancel != nil {
		r.cancel()
	}
	var closeErr error
	if r.stream != nil {
		closeErr = r.stream.Close()
	}
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	return closeErr
}

// ChunkReader adapts a [*Stream] of byte slices to [io.ReadCloser].
//
// Leftover bytes from chunks larger than p are buffered across subsequent
// [ChunkReader.Read] calls, and empty chunks yielded by the stream are skipped
// so Read never returns (0, nil) for a non-empty buffer. [ChunkReader.Close]
// cancels any in-flight read, discards buffered bytes, and closes the
// underlying stream; it is safe to call multiple times.
//
// A zero-value ChunkReader is safe to call: Read returns [ErrStreamClosed],
// and Close returns nil.
type ChunkReader struct {
	stream *Stream[[]byte]
	ctx    context.Context
	cancel context.CancelFunc
	closed atomic.Bool

	mu  sync.Mutex
	buf []byte
	eof bool
	err error
}

// NewChunkReader returns a [ChunkReader] that reads chunked bytes from s using ctx.
//
// Closing the returned reader cancels its derived context and closes s.
func NewChunkReader(ctx context.Context, s *Stream[[]byte]) *ChunkReader {
	r := &ChunkReader{stream: s}
	if ctx != nil {
		r.ctx, r.cancel = context.WithCancel(ctx)
	}
	return r
}

// Read copies bytes from buffered chunk leftovers or the next non-empty chunk
// pulled from the underlying stream into p. It returns [io.EOF] when the stream
// completes, or any stream or context error encountered while pulling.
func (r *ChunkReader) Read(p []byte) (int, error) {
	if r == nil || r.stream == nil || r.closed.Load() {
		return 0, ErrStreamClosed
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed.Load() {
		r.buf = nil
		return 0, ErrStreamClosed
	}
	if r.ctx == nil {
		return 0, ErrNilContext
	}
	if len(p) == 0 {
		return 0, nil
	}
	if len(r.buf) > 0 {
		n := copy(p, r.buf)
		r.buf = r.buf[n:]
		if len(r.buf) == 0 {
			r.buf = nil
		}
		return n, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	if r.eof {
		return 0, io.EOF
	}

	for {
		chunk, ok, err := r.stream.Next(r.ctx)
		if err != nil {
			r.err = err
			r.cancel()
			return 0, err
		}
		if r.closed.Load() {
			return 0, ErrStreamClosed
		}
		if !ok {
			r.eof = true
			r.cancel()
			return 0, io.EOF
		}
		if len(chunk) == 0 {
			continue
		}
		n := copy(p, chunk)
		if n < len(chunk) {
			r.buf = chunk[n:]
		}
		return n, nil
	}
}

// Close cancels any in-flight read, discards any buffered bytes, and closes the
// underlying stream. It is safe to call multiple times.
func (r *ChunkReader) Close() error {
	if r == nil {
		return nil
	}
	r.closed.Store(true)
	if r.cancel != nil {
		r.cancel()
	}
	var closeErr error
	if r.stream != nil {
		closeErr = r.stream.Close()
	}
	r.mu.Lock()
	r.buf = nil
	r.mu.Unlock()
	return closeErr
}
