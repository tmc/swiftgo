package swiftasync

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

func sliceByteStream(data []byte, onClose func() error) *Stream[byte] {
	idx := 0
	return NewStream(
		func(ctx context.Context) (byte, bool, error) {
			if err := ctx.Err(); err != nil {
				return 0, false, err
			}
			if idx >= len(data) {
				return 0, false, nil
			}
			b := data[idx]
			idx++
			return b, true, nil
		},
		onClose,
		nil,
	)
}

func sliceChunkStream(chunks [][]byte, onClose func() error) *Stream[[]byte] {
	idx := 0
	return NewStream(
		func(ctx context.Context) ([]byte, bool, error) {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			if idx >= len(chunks) {
				return nil, false, nil
			}
			c := chunks[idx]
			idx++
			return c, true, nil
		},
		onClose,
		nil,
	)
}

func TestByteReaderStdlibAndShortReads(t *testing.T) {
	want := []byte("hello, swiftasync byte reader!")

	t.Run("ReadAll", func(t *testing.T) {
		var closed atomic.Int32
		r := NewByteReader(context.Background(), sliceByteStream(want, func() error {
			closed.Add(1)
			return nil
		}))
		got, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("io.ReadAll: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("ReadAll = %q, want %q", got, want)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		if closed.Load() != 1 {
			t.Fatalf("close count = %d, want 1", closed.Load())
		}
	})

	t.Run("Copy", func(t *testing.T) {
		r := NewByteReader(context.Background(), sliceByteStream(want, nil))
		defer r.Close()
		var dst bytes.Buffer
		n, err := io.Copy(&dst, r)
		if err != nil {
			t.Fatalf("io.Copy: %v", err)
		}
		if n != int64(len(want)) || !bytes.Equal(dst.Bytes(), want) {
			t.Fatalf("Copy = (%d, %q), want (%d, %q)", n, dst.Bytes(), len(want), want)
		}
	})

	t.Run("ShortBufferReads", func(t *testing.T) {
		r := NewByteReader(context.Background(), sliceByteStream(want, nil))
		defer r.Close()

		buf := make([]byte, 3)
		var got []byte
		for {
			n, err := r.Read(buf)
			got = append(got, buf[:n]...)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("Read(3): %v", err)
			}
			if n == 0 {
				t.Fatal("Read(3) returned (0, nil)")
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("short reads = %q, want %q", got, want)
		}
		// Post-EOF reads return (0, io.EOF).
		if n, err := r.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
			t.Fatalf("post-EOF Read = (%d, %v), want (0, io.EOF)", n, err)
		}
	})

	t.Run("ReadByte", func(t *testing.T) {
		r := NewByteReader(context.Background(), sliceByteStream(want, nil))
		defer r.Close()

		var got []byte
		for {
			b, err := r.ReadByte()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("ReadByte: %v", err)
			}
			got = append(got, b)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("ReadByte loop = %q, want %q", got, want)
		}
		if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
			t.Fatalf("post-EOF ReadByte error = %v, want io.EOF", err)
		}
	})

	t.Run("TestReader", func(t *testing.T) {
		r := NewByteReader(context.Background(), sliceByteStream(want, nil))
		defer r.Close()
		if err := iotest.TestReader(r, want); err != nil {
			t.Fatalf("iotest.TestReader: %v", err)
		}
	})

	t.Run("EmptyStream", func(t *testing.T) {
		r := NewByteReader(context.Background(), sliceByteStream(nil, nil))
		defer r.Close()
		got, err := io.ReadAll(r)
		if err != nil || len(got) != 0 {
			t.Fatalf("empty ReadAll = (%q, %v), want (\"\", nil)", got, err)
		}
		if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
			t.Fatalf("empty ReadByte = %v, want io.EOF", err)
		}
	})
}

func TestChunkReaderStdlibAndBuffering(t *testing.T) {
	chunks := [][]byte{
		{},
		[]byte("line-one\nline-"),
		nil,
		[]byte("two\n"),
		[]byte("line-three-0123456789\n"),
		{},
	}
	want := []byte("line-one\nline-two\nline-three-0123456789\n")

	t.Run("ReadAll", func(t *testing.T) {
		var closed atomic.Int32
		r := NewChunkReader(context.Background(), sliceChunkStream(chunks, func() error {
			closed.Add(1)
			return nil
		}))
		got, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("io.ReadAll: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("ReadAll = %q, want %q", got, want)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		if closed.Load() != 1 {
			t.Fatalf("close count = %d, want 1", closed.Load())
		}
	})

	t.Run("Copy", func(t *testing.T) {
		r := NewChunkReader(context.Background(), sliceChunkStream(chunks, nil))
		defer r.Close()
		var dst bytes.Buffer
		n, err := io.Copy(&dst, r)
		if err != nil {
			t.Fatalf("io.Copy: %v", err)
		}
		if n != int64(len(want)) || !bytes.Equal(dst.Bytes(), want) {
			t.Fatalf("Copy = (%d, %q), want (%d, %q)", n, dst.Bytes(), len(want), want)
		}
	})

	t.Run("ShortBufferReads", func(t *testing.T) {
		r := NewChunkReader(context.Background(), sliceChunkStream(chunks, nil))
		defer r.Close()

		buf := make([]byte, 3)
		var got []byte
		for {
			n, err := r.Read(buf)
			got = append(got, buf[:n]...)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("Read(3): %v", err)
			}
			if n == 0 {
				t.Fatal("Read(3) returned (0, nil)")
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("short reads = %q, want %q", got, want)
		}
	})

	t.Run("BufioScanner", func(t *testing.T) {
		r := NewChunkReader(context.Background(), sliceChunkStream(chunks, nil))
		defer r.Close()

		sc := bufio.NewScanner(r)
		var lines []string
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
		if err := sc.Err(); err != nil {
			t.Fatalf("Scanner.Err: %v", err)
		}
		wantLines := []string{"line-one", "line-two", "line-three-0123456789"}
		if len(lines) != len(wantLines) {
			t.Fatalf("lines = %q, want %q", lines, wantLines)
		}
		for i := range wantLines {
			if lines[i] != wantLines[i] {
				t.Fatalf("lines[%d] = %q, want %q", i, lines[i], wantLines[i])
			}
		}
	})

	t.Run("TestReader", func(t *testing.T) {
		r := NewChunkReader(context.Background(), sliceChunkStream(chunks, nil))
		defer r.Close()
		if err := iotest.TestReader(r, want); err != nil {
			t.Fatalf("iotest.TestReader: %v", err)
		}
	})

	t.Run("EmptyStream", func(t *testing.T) {
		r := NewChunkReader(context.Background(), sliceChunkStream([][]byte{{}, nil}, nil))
		defer r.Close()
		got, err := io.ReadAll(r)
		if err != nil || len(got) != 0 {
			t.Fatalf("empty ReadAll = (%q, %v), want (\"\", nil)", got, err)
		}
	})
}

func TestReaderErrorsAndCancellation(t *testing.T) {
	boom := errors.New("stream boom")

	t.Run("ByteReaderErrorMidStream", func(t *testing.T) {
		step := 0
		s := NewStream(
			func(ctx context.Context) (byte, bool, error) {
				step++
				if step <= 4 {
					return byte('a' + step - 1), true, nil
				}
				return 0, false, boom
			},
			nil,
			nil,
		)
		r := NewByteReader(context.Background(), s)
		defer r.Close()

		got, err := io.ReadAll(r)
		if !errors.Is(err, boom) {
			t.Fatalf("ReadAll err = %v, want %v", err, boom)
		}
		if string(got) != "abcd" {
			t.Fatalf("partial bytes = %q, want %q", got, "abcd")
		}
		// Sticky error on subsequent calls.
		if _, err := r.Read(make([]byte, 4)); !errors.Is(err, boom) {
			t.Fatalf("post-error Read = %v, want %v", err, boom)
		}
		if _, err := r.ReadByte(); !errors.Is(err, boom) {
			t.Fatalf("post-error ReadByte = %v, want %v", err, boom)
		}
	})

	t.Run("ChunkReaderErrorMidStream", func(t *testing.T) {
		step := 0
		s := NewStream(
			func(ctx context.Context) ([]byte, bool, error) {
				step++
				if step == 1 {
					return []byte("hello"), true, nil
				}
				return nil, false, boom
			},
			nil,
			nil,
		)
		r := NewChunkReader(context.Background(), s)
		defer r.Close()

		got, err := io.ReadAll(r)
		if !errors.Is(err, boom) {
			t.Fatalf("ReadAll err = %v, want %v", err, boom)
		}
		if string(got) != "hello" {
			t.Fatalf("partial bytes = %q, want %q", got, "hello")
		}
		if _, err := r.Read(make([]byte, 4)); !errors.Is(err, boom) {
			t.Fatalf("post-error Read = %v, want %v", err, boom)
		}
	})

	t.Run("ByteReaderCancelMidStream", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		step := 0
		enteredBlock := make(chan struct{})
		s := NewStream(
			func(ctx context.Context) (byte, bool, error) {
				step++
				if step <= 2 {
					return byte('x' + step - 1), true, nil
				}
				close(enteredBlock)
				<-ctx.Done()
				return 0, false, ctx.Err()
			},
			nil,
			nil,
		)
		r := NewByteReader(ctx, s)
		defer r.Close()

		go func() {
			<-enteredBlock
			cancel()
		}()

		buf := make([]byte, 8)
		n, err := r.Read(buf)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Read cancel err = %v, want context.Canceled", err)
		}
		if string(buf[:n]) != "xy" {
			t.Fatalf("partial before cancel = %q, want %q", buf[:n], "xy")
		}
	})

	t.Run("ChunkReaderCancelMidStream", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		step := 0
		enteredBlock := make(chan struct{})
		s := NewStream(
			func(ctx context.Context) ([]byte, bool, error) {
				step++
				if step == 1 {
					return []byte("ok"), true, nil
				}
				close(enteredBlock)
				<-ctx.Done()
				return nil, false, ctx.Err()
			},
			nil,
			nil,
		)
		r := NewChunkReader(ctx, s)
		defer r.Close()

		buf := make([]byte, 8)
		n, err := r.Read(buf)
		if err != nil || string(buf[:n]) != "ok" {
			t.Fatalf("first Read = (%q, %v), want (\"ok\", nil)", buf[:n], err)
		}

		go func() {
			<-enteredBlock
			cancel()
		}()
		n, err = r.Read(buf)
		if n != 0 || !errors.Is(err, context.Canceled) {
			t.Fatalf("second Read cancel = (%d, %v), want (0, context.Canceled)", n, err)
		}
	})

	t.Run("CloseCancelsInFlightRead", func(t *testing.T) {
		entered := make(chan struct{})
		var closed atomic.Int32
		s := NewStream(
			func(ctx context.Context) ([]byte, bool, error) {
				close(entered)
				<-ctx.Done()
				return nil, false, ctx.Err()
			},
			func() error {
				closed.Add(1)
				return nil
			},
			nil,
		)
		r := NewChunkReader(context.Background(), s)

		readErr := make(chan error, 1)
		go func() {
			_, err := r.Read(make([]byte, 4))
			readErr <- err
		}()

		<-entered
		if err := r.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		select {
		case err := <-readErr:
			if err == nil {
				t.Fatal("in-flight Read returned nil error after Close")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("in-flight Read did not wake on Close")
		}
		if closed.Load() != 1 {
			t.Fatalf("close count = %d, want 1", closed.Load())
		}
		if _, err := r.Read(make([]byte, 4)); !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("post-Close Read = %v, want ErrStreamClosed", err)
		}
	})

	t.Run("CloseClearsBufferedLeftoversAndIsIdempotent", func(t *testing.T) {
		closeBoom := errors.New("close hook failure")
		var closes atomic.Int32
		r := NewChunkReader(context.Background(), sliceChunkStream([][]byte{[]byte("abcdef")}, func() error {
			closes.Add(1)
			return closeBoom
		}))
		buf := make([]byte, 2)
		n, err := r.Read(buf)
		if err != nil || string(buf[:n]) != "ab" {
			t.Fatalf("Read = (%q, %v), want (\"ab\", nil)", buf[:n], err)
		}
		if err := r.Close(); !errors.Is(err, closeBoom) {
			t.Fatalf("first Close = %v, want %v", err, closeBoom)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("second Close = %v, want nil", err)
		}
		if closes.Load() != 1 {
			t.Fatalf("closes = %d, want 1", closes.Load())
		}
		if _, err := r.Read(buf); !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("post-Close Read with leftover buffer = %v, want ErrStreamClosed", err)
		}
	})
}

func TestReaderZeroValueAndNilSafety(t *testing.T) {
	buf := make([]byte, 4)

	var zeroByte ByteReader
	if _, err := zeroByte.Read(buf); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("zero ByteReader.Read = %v, want ErrStreamClosed", err)
	}
	if _, err := zeroByte.ReadByte(); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("zero ByteReader.ReadByte = %v, want ErrStreamClosed", err)
	}
	if err := zeroByte.Close(); err != nil {
		t.Fatalf("zero ByteReader.Close = %v, want nil", err)
	}

	var nilByte *ByteReader
	if _, err := nilByte.Read(buf); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("nil ByteReader.Read = %v, want ErrStreamClosed", err)
	}
	if _, err := nilByte.ReadByte(); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("nil ByteReader.ReadByte = %v, want ErrStreamClosed", err)
	}
	if err := nilByte.Close(); err != nil {
		t.Fatalf("nil ByteReader.Close = %v, want nil", err)
	}

	var zeroChunk ChunkReader
	if _, err := zeroChunk.Read(buf); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("zero ChunkReader.Read = %v, want ErrStreamClosed", err)
	}
	if err := zeroChunk.Close(); err != nil {
		t.Fatalf("zero ChunkReader.Close = %v, want nil", err)
	}

	var nilChunk *ChunkReader
	if _, err := nilChunk.Read(buf); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("nil ChunkReader.Read = %v, want ErrStreamClosed", err)
	}
	if err := nilChunk.Close(); err != nil {
		t.Fatalf("nil ChunkReader.Close = %v, want nil", err)
	}

	// Nil context yields ErrNilContext cleanly without panicking.
	brNilCtx := NewByteReader(nil, sliceByteStream([]byte("abc"), nil))
	if _, err := brNilCtx.Read(buf); !errors.Is(err, ErrNilContext) {
		t.Fatalf("ByteReader(nil ctx).Read = %v, want ErrNilContext", err)
	}
	if _, err := brNilCtx.ReadByte(); !errors.Is(err, ErrNilContext) {
		t.Fatalf("ByteReader(nil ctx).ReadByte = %v, want ErrNilContext", err)
	}
	if err := brNilCtx.Close(); err != nil {
		t.Fatalf("ByteReader(nil ctx).Close = %v, want nil", err)
	}

	crNilCtx := NewChunkReader(nil, sliceChunkStream([][]byte{[]byte("abc")}, nil))
	if _, err := crNilCtx.Read(buf); !errors.Is(err, ErrNilContext) {
		t.Fatalf("ChunkReader(nil ctx).Read = %v, want ErrNilContext", err)
	}
	if err := crNilCtx.Close(); err != nil {
		t.Fatalf("ChunkReader(nil ctx).Close = %v, want nil", err)
	}

	// Nil stream yields ErrStreamClosed cleanly.
	brNilStream := NewByteReader(context.Background(), nil)
	if _, err := brNilStream.Read(buf); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("ByteReader(nil stream).Read = %v, want ErrStreamClosed", err)
	}
	if err := brNilStream.Close(); err != nil {
		t.Fatalf("ByteReader(nil stream).Close = %v, want nil", err)
	}

	crNilStream := NewChunkReader(context.Background(), nil)
	if _, err := crNilStream.Read(buf); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("ChunkReader(nil stream).Read = %v, want ErrStreamClosed", err)
	}
	if err := crNilStream.Close(); err != nil {
		t.Fatalf("ChunkReader(nil stream).Close = %v, want nil", err)
	}
}
