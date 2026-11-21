package swiftasync

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func wantPlanValid(p Plan) bool {
	if p.Self && p.ValueSelf {
		return false
	}
	if p.Throws && p.TypedError != TypedErrorNone {
		return false
	}
	if p.Args < 0 || p.Args > MaxArgs {
		return false
	}
	if p.FloatArgs < 0 || p.FloatArgs > MaxFloatArgs {
		return false
	}
	intRegs := p.Args
	switch p.Result {
	case ResultVoid, ResultWord, ResultString:
		if p.ResultWords != 0 || p.ResultFloats != 0 {
			return false
		}
	case ResultIndirect:
		if p.ResultWords != 0 || p.ResultFloats != 0 {
			return false
		}
		intRegs++
	case ResultDirect:
		if p.ResultWords < 0 || p.ResultWords > MaxResultWords {
			return false
		}
		if p.ResultFloats < 0 || p.ResultFloats > MaxResultFloats {
			return false
		}
		if p.ResultWords == 0 && p.ResultFloats == 0 {
			return false
		}
	default:
		return false
	}
	switch p.TypedError {
	case TypedErrorNone:
	case TypedErrorDirect:
		if p.Result == ResultIndirect {
			return false
		}
	case TypedErrorIndirect:
		intRegs++
	default:
		return false
	}
	return intRegs <= MaxArgs
}

func FuzzPlanValidate(f *testing.F) {
	// Valid boundary shapes.
	f.Add("void0", 0, 0, uint8(ResultVoid), 0, 0, false, uint8(TypedErrorNone), false, false)
	f.Add("word8", MaxArgs, MaxFloatArgs, uint8(ResultWord), 0, 0, true, uint8(TypedErrorNone), true, false)
	f.Add("string8", MaxArgs, 0, uint8(ResultString), 0, 0, false, uint8(TypedErrorDirect), false, true)
	f.Add("indirect7", MaxArgs-1, 0, uint8(ResultIndirect), 0, 0, true, uint8(TypedErrorNone), false, false)
	f.Add("indirect6_typed", MaxArgs-2, 2, uint8(ResultIndirect), 0, 0, false, uint8(TypedErrorIndirect), true, false)
	f.Add("direct_max", MaxArgs-1, MaxFloatArgs, uint8(ResultDirect), MaxResultWords, MaxResultFloats, false, uint8(TypedErrorIndirect), false, true)
	// Invalid / conflicting / overflowing shapes.
	f.Add("", -1, 0, uint8(ResultWord), 0, 0, false, uint8(TypedErrorNone), false, false)
	f.Add("overflow%s%d\x00", math.MaxInt, math.MinInt, uint8(ResultDirect), math.MaxInt, math.MinInt, true, uint8(TypedErrorIndirect), true, true)
	f.Add("indirect8", MaxArgs, 0, uint8(ResultIndirect), 0, 0, false, uint8(TypedErrorNone), false, false)
	f.Add("indirect7_typed", MaxArgs-1, 0, uint8(ResultIndirect), 0, 0, false, uint8(TypedErrorIndirect), false, false)
	f.Add("indirect_direct_err", 0, 0, uint8(ResultIndirect), 0, 0, false, uint8(TypedErrorDirect), false, false)
	f.Add("direct_zero", 0, 0, uint8(ResultDirect), 0, 0, false, uint8(TypedErrorNone), false, false)
	f.Add("bad_kinds", 0, 0, uint8(255), 0, 0, false, uint8(255), false, false)

	f.Fuzz(func(t *testing.T, symbol string, args, floatArgs int, resultKind uint8, resultWords, resultFloats int, throws bool, typedErr uint8, self, valueSelf bool) {
		p := Plan{
			Symbol:       symbol,
			Args:         args,
			FloatArgs:    floatArgs,
			Result:       ResultKind(resultKind),
			ResultWords:  resultWords,
			ResultFloats: resultFloats,
			Throws:       throws,
			TypedError:   TypedErrorKind(typedErr),
			Self:         self,
			ValueSelf:    valueSelf,
		}

		// Formatting helpers must never panic on arbitrary enum/symbol values.
		_ = p.Result.String()
		_ = p.TypedError.String()
		_ = (&Error{Symbol: symbol, Ptr: 0x10}).Error()
		_ = (&TypedError{Symbol: symbol, Indirect: self}).Error()

		err1 := p.Validate()
		err2 := p.Validate()
		if (err1 == nil) != (err2 == nil) || (err1 != nil && err1.Error() != err2.Error()) {
			t.Fatalf("Plan.Validate not deterministic for %+v: err1=%v err2=%v", p, err1, err2)
		}

		wantOK := wantPlanValid(p)
		if gotOK := err1 == nil; gotOK != wantOK {
			t.Fatalf("Plan(%+v).Validate() valid=%v (err=%v), want %v", p, gotOK, err1, wantOK)
		}
	})
}

func FuzzStreamOperations(f *testing.F) {
	f.Add([]byte("abcdef"), int8(-1), int8(-1), int8(-1), int8(-1), uint8(0))
	f.Add([]byte("0123456789"), int8(4), int8(-1), int8(-1), int8(-1), uint8(1))
	f.Add([]byte("hello world"), int8(-1), int8(3), int8(-1), int8(-1), uint8(2))
	f.Add([]byte("xyz"), int8(-1), int8(-1), int8(1), int8(-1), uint8(3))
	f.Add([]byte("close-while-blocked"), int8(-1), int8(-1), int8(-1), int8(2), uint8(4))
	f.Add([]byte{}, int8(-1), int8(-1), int8(-1), int8(-1), uint8(5))
	f.Add([]byte("map-err-test"), int8(2), int8(-1), int8(-1), int8(-1), uint8(6))

	f.Fuzz(func(t *testing.T, data []byte, failAt, breakAt, cancelAt, closeAt int8, mode uint8) {
		if len(data) > 512 {
			data = data[:512]
		}
		sentinel := errors.New("fuzz stream error")
		mapBoom := errors.New("fuzz map error")

		var (
			pulled    atomic.Int64
			destroyed atomic.Int64
			closed    atomic.Int64
			idx       int
		)

		failIdx := int(failAt)
		if failIdx < 0 {
			failIdx = -1
		}

		// Use heap-allocated element tokens so exact delivery vs cleanup
		// accounting is checked on every element pulled from the source.
		type elem struct {
			b byte
		}
		src := NewStream(
			func(ctx context.Context) (*elem, bool, error) {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				if failIdx >= 0 && idx == failIdx {
					return nil, false, sentinel
				}
				if idx >= len(data) {
					return nil, false, nil
				}
				b := data[idx]
				idx++
				pulled.Add(1)
				return &elem{b: b}, true, nil
			},
			func() error {
				closed.Add(1)
				return nil
			},
			func(e *elem) {
				if e != nil {
					destroyed.Add(1)
				}
			},
		)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		switch mode % 5 {
		case 0: // All with optional early break and close.
			var got []byte
			var gotErr error
			stopAt := int(breakAt)
			for e, err := range src.All(ctx) {
				if err != nil {
					gotErr = err
					break
				}
				got = append(got, e.b)
				destroyed.Add(1)
				if stopAt >= 0 && len(got) >= stopAt {
					break
				}
			}
			if err := src.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if err := src.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if !bytes.HasPrefix(data, got) {
				t.Fatalf("All got=%x is not prefix of %x", got, data)
			}
			if failIdx >= 0 && failIdx <= len(data) && (stopAt < 0 || failIdx < stopAt) {
				if !errors.Is(gotErr, sentinel) {
					t.Fatalf("All err=%v, want %v (failIdx=%d len=%d stopAt=%d)", gotErr, sentinel, failIdx, len(data), stopAt)
				}
				if len(got) != failIdx {
					t.Fatalf("All len=%d before fail, want %d", len(got), failIdx)
				}
			} else if stopAt < 0 {
				if gotErr != nil || !bytes.Equal(got, data) {
					t.Fatalf("All = (%x, %v), want (%x, nil)", got, gotErr, data)
				}
			}

		case 1: // Chan with fuzzed cancelAt (and clean goroutine exit).
			ch, errCh := src.Chan(ctx)
			var got []byte
			cAt := int(cancelAt)
			if cAt == 0 {
				cancel()
			}
			for e := range ch {
				got = append(got, e.b)
				destroyed.Add(1)
				if cAt > 0 && len(got) >= cAt {
					cancel()
					break
				}
			}
			// Drain any remaining item already in flight before close(ch),
			// or wait for errCh to prove the Chan goroutine exited cleanly.
			var drainErr error
			done := make(chan struct{})
			go func() {
				defer close(done)
				for e := range ch {
					got = append(got, e.b)
					destroyed.Add(1)
				}
				drainErr = <-errCh
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("Stream.Chan goroutine leaked / deadlocked after cancel")
			}
			_ = src.Close()
			if !bytes.HasPrefix(data, got) {
				t.Fatalf("Chan got=%x is not prefix of %x", got, data)
			}
			if cAt < 0 && (failIdx < 0 || failIdx > len(data)) {
				if drainErr != nil || !bytes.Equal(got, data) {
					t.Fatalf("Chan = (%x, %v), want (%x, nil)", got, drainErr, data)
				}
			}

		case 2: // Chan closed via src.Close() WITHOUT cancelling ctx (must not leak goroutine!).
			ch, errCh := src.Chan(ctx)
			var got []byte
			clAt := int(closeAt)
			if clAt < 0 {
				clAt = 0
			}
			if clAt == 0 {
				_ = src.Close()
			} else {
				for len(got) < clAt {
					e, ok := <-ch
					if !ok {
						break
					}
					got = append(got, e.b)
					destroyed.Add(1)
				}
				_ = src.Close()
			}
			done := make(chan error, 1)
			go func() {
				for e := range ch {
					got = append(got, e.b)
					destroyed.Add(1)
				}
				done <- <-errCh
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("Stream.Chan goroutine deadlocked after Stream.Close without ctx cancel")
			}
			if !bytes.HasPrefix(data, got) {
				t.Fatalf("Chan(Close) got=%x is not prefix of %x", got, data)
			}

		case 3: // Chained Map[U] + MapStream with cleanup hook and optional map error.
			var mappedPulled, mappedDestroyed atomic.Int64
			mapFailAt := int(breakAt)
			var step int
			m1 := MapStream(src, func(e *elem) (byte, error) {
				step++
				if mapFailAt >= 0 && step-1 == mapFailAt {
					return 0, mapBoom
				}
				mappedPulled.Add(1)
				return e.b ^ 0x5a, nil
			}, func(byte) {
				mappedDestroyed.Add(1)
			})
			m2 := m1.Map(func(b byte) (byte, error) {
				return b ^ 0x5a, nil
			})
			var got []byte
			var gotErr error
			for v, err := range m2.All(ctx) {
				if err != nil {
					gotErr = err
					break
				}
				got = append(got, v)
			}
			if err := m2.Close(); err != nil {
				t.Fatalf("m2.Close: %v", err)
			}
			if !bytes.HasPrefix(data, got) {
				t.Fatalf("Map got=%x not prefix of %x", got, data)
			}
			if (failIdx < 0 || failIdx > len(data)) && (mapFailAt < 0 || mapFailAt >= len(data)) {
				if gotErr != nil || !bytes.Equal(got, data) {
					t.Fatalf("Map = (%x, %v), want (%x, nil)", got, gotErr, data)
				}
			}
			if mappedDestroyed.Load() != mappedPulled.Load() {
				t.Fatalf("mapped destroyed=%d != pulled=%d", mappedDestroyed.Load(), mappedPulled.Load())
			}

		case 4: // Concurrent Next + Close / Cancel under -race.
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				if closeAt%2 == 0 {
					runtime.Gosched()
				}
				_ = src.Close()
			}()
			go func() {
				defer wg.Done()
				if cancelAt%2 == 0 {
					runtime.Gosched()
				}
				cancel()
			}()
			var got []byte
			for {
				e, ok, err := src.Next(ctx)
				if err != nil || !ok {
					break
				}
				got = append(got, e.b)
				destroyed.Add(1)
			}
			wg.Wait()
			_ = src.Close()
			if !bytes.HasPrefix(data, got) {
				t.Fatalf("concurrent Next got=%x not prefix of %x", got, data)
			}
		}

		// Every pulled source element must have been accounted for (delivered or destroyed),
		// and closeFn must have run exactly once.
		if destroyed.Load() != pulled.Load() {
			t.Fatalf("mode %d: destroyed=%d != pulled=%d", mode%5, destroyed.Load(), pulled.Load())
		}
		if closed.Load() != 1 {
			t.Fatalf("mode %d: closed=%d, want 1", mode%5, closed.Load())
		}
	})
}

func FuzzByteReader(f *testing.F) {
	f.Add([]byte("hello swiftasync byte reader!"), []byte{0, 1, 2, 3, 7, 16}, int16(-1), int16(-1), int16(-1), uint8(0))
	f.Add([]byte{}, []byte{1, 4}, int16(-1), int16(-1), int16(-1), uint8(0))
	f.Add([]byte("a"), []byte{0, 1, 1}, int16(-1), int16(-1), int16(-1), uint8(1))
	f.Add([]byte("0123456789abcdef"), []byte{3, 1, 5, 2}, int16(7), int16(-1), int16(-1), uint8(0))
	f.Add([]byte("cancel-mid-stream-bytes"), []byte{2, 4, 3}, int16(-1), int16(5), int16(-1), uint8(2))
	f.Add([]byte("close-mid-stream-bytes"), []byte{3, 3, 3}, int16(-1), int16(-1), int16(4), uint8(4))
	f.Add([]byte("concurrent-cancel-and-close"), []byte{1, 2, 3, 4}, int16(-1), int16(2), int16(3), uint8(6))

	f.Fuzz(func(t *testing.T, payload, ops []byte, failAt, cancelAt, closeAt int16, flags uint8) {
		if len(payload) > 4096 {
			payload = payload[:4096]
		}
		if len(ops) == 0 {
			ops = []byte{3}
		}
		if len(ops) > 64 {
			ops = ops[:64]
		}

		failIdx := int(failAt)
		if failIdx < 0 {
			failIdx = -1
		}
		cancelIdx := int(cancelAt)
		if cancelIdx < 0 {
			cancelIdx = -1
		}
		closeIdx := int(closeAt)
		if closeIdx < 0 {
			closeIdx = -1
		}
		concurrentCancel := flags&2 != 0
		concurrentClose := flags&4 != 0
		useReadByteBit := flags&1 != 0

		boom := errors.New("fuzz byte stream boom")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		var (
			idx          int
			closed       atomic.Int32
			cancelFired  atomic.Bool
			closeFired   atomic.Bool
			asyncWg      sync.WaitGroup
			readerHolder atomic.Pointer[ByteReader]
		)

		s := NewStream(
			func(callCtx context.Context) (byte, bool, error) {
				if err := callCtx.Err(); err != nil {
					return 0, false, err
				}
				if cancelIdx >= 0 && idx == cancelIdx && cancelFired.CompareAndSwap(false, true) {
					if concurrentCancel {
						asyncWg.Add(1)
						go func() {
							defer asyncWg.Done()
							cancel()
						}()
						<-callCtx.Done()
						return 0, false, callCtx.Err()
					}
					cancel()
					return 0, false, callCtx.Err()
				}
				if closeIdx >= 0 && idx == closeIdx && closeFired.CompareAndSwap(false, true) {
					if r := readerHolder.Load(); r != nil {
						asyncWg.Add(1)
						go func() {
							defer asyncWg.Done()
							_ = r.Close()
						}()
						if concurrentClose {
							<-callCtx.Done()
							return 0, false, callCtx.Err()
						}
					}
				}
				if failIdx >= 0 && idx == failIdx {
					return 0, false, boom
				}
				if idx >= len(payload) {
					return 0, false, nil
				}
				b := payload[idx]
				idx++
				return b, true, nil
			},
			func() error {
				closed.Add(1)
				return nil
			},
			nil,
		)

		r := NewByteReader(ctx, s)
		readerHolder.Store(r)

		var got []byte
		var termErr error
		opIdx := 0
		lastZero := false
		maxSteps := len(payload)*3 + len(ops) + 32
		for step := 0; step < maxSteps; step++ {
			op := ops[opIdx%len(ops)]
			opIdx++

			// Interleave ReadByte and Read with fuzzed buffer sizes (including 0, 1, odd, large).
			if (useReadByteBit && op&1 == 1) || op == 0xff {
				lastZero = false
				b, err := r.ReadByte()
				if err != nil {
					termErr = err
					break
				}
				got = append(got, b)
				continue
			}

			var sz int
			switch op % 7 {
			case 0:
				if lastZero {
					sz = 1
				} else {
					sz = 0
				}
			case 1:
				sz = 1
			case 2:
				sz = 2
			case 3:
				sz = 3
			case 4:
				sz = int(op%17) + 1
			case 5:
				sz = int(op) + 1
			default:
				sz = len(payload) + 7
			}
			lastZero = sz == 0
			buf := make([]byte, sz)
			n, err := r.Read(buf)
			if n < 0 || n > sz {
				t.Fatalf("Read(%d) returned invalid n=%d", sz, n)
			}
			if sz > 0 && n == 0 && err == nil {
				t.Fatalf("Read(%d) returned (0, nil)", sz)
			}
			got = append(got, buf[:n]...)
			if err != nil {
				termErr = err
				break
			}
		}

		asyncWg.Wait()

		if termErr == nil {
			t.Fatalf("ByteReader loop did not terminate within %d steps (got=%d len=%d)", maxSteps, len(got), len(payload))
		}
		if !bytes.HasPrefix(payload, got) {
			t.Fatalf("ByteReader got=%x is not prefix of payload=%x", got, payload)
		}

		// Verify sticky terminal status before Close.
		if !closeFired.Load() {
			if errors.Is(termErr, io.EOF) {
				if n, err := r.Read(make([]byte, 4)); n != 0 || !errors.Is(err, io.EOF) {
					t.Fatalf("post-EOF Read = (%d, %v), want (0, io.EOF)", n, err)
				}
				if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
					t.Fatalf("post-EOF ReadByte = %v, want io.EOF", err)
				}
			} else {
				if n, err := r.Read(make([]byte, 4)); n != 0 || !errors.Is(err, termErr) {
					t.Fatalf("post-error Read = (%d, %v), want (0, %v)", n, err, termErr)
				}
				if _, err := r.ReadByte(); !errors.Is(err, termErr) {
					t.Fatalf("post-error ReadByte = %v, want %v", err, termErr)
				}
			}
		}

		// Clean run (no error, cancel, or early close within payload) must deliver exact bytes and io.EOF.
		cleanEnd := (failIdx < 0 || failIdx > len(payload)) &&
			(cancelIdx < 0 || cancelIdx > len(payload)) &&
			(closeIdx < 0 || closeIdx > len(payload))
		if cleanEnd {
			if !errors.Is(termErr, io.EOF) || !bytes.Equal(got, payload) {
				t.Fatalf("clean ByteReader = (len=%d, err=%v), want (len=%d, io.EOF)", len(got), termErr, len(payload))
			}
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
		if _, err := r.Read(make([]byte, 4)); !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("post-Close Read = %v, want ErrStreamClosed", err)
		}
		if _, err := r.ReadByte(); !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("post-Close ReadByte = %v, want ErrStreamClosed", err)
		}
	})
}

func FuzzChunkReader(f *testing.F) {
	f.Add([]byte("line1\nline2\nline3\n"), []byte{0, 1, 0, 5, 0, 2}, []byte{0, 1, 3, 7}, int16(-1), int16(-1), int16(-1), uint8(0))
	f.Add([]byte{}, []byte{0, 0, 0}, []byte{1, 4}, int16(-1), int16(-1), int16(-1), uint8(0))
	f.Add([]byte("huge-chunk-trigger"), []byte{255}, []byte{1, 2, 3, 5, 13, 64}, int16(-1), int16(-1), int16(-1), uint8(1))
	f.Add([]byte("0123456789abcdefghijklmnopqrstuvwxyz"), []byte{1, 0, 1, 0, 4, 9}, []byte{3, 2, 1}, int16(3), int16(-1), int16(-1), uint8(0))
	f.Add([]byte("cancel-on-chunk"), []byte{4, 0, 5, 6}, []byte{2, 2, 2}, int16(-1), int16(2), int16(-1), uint8(2))
	f.Add([]byte("close-on-chunk-with-leftover"), []byte{10, 10, 8}, []byte{3, 3, 3}, int16(-1), int16(-1), int16(1), uint8(4))
	f.Add([]byte("race-close-and-cancel"), []byte{1, 1, 1, 1, 1, 1, 1}, []byte{1, 2, 3}, int16(-1), int16(2), int16(3), uint8(6))

	f.Fuzz(func(t *testing.T, payload, splits, readSizes []byte, failAt, cancelAt, closeAt int16, flags uint8) {
		if len(payload) > 4096 {
			payload = payload[:4096]
		}
		// Optionally expand a large chunk (16 KiB) to test large chunk buffering.
		if flags&1 != 0 && len(payload) > 0 && len(payload) < 64 {
			payload = bytes.Repeat(payload, 16384/len(payload)+1)
		}
		if len(readSizes) == 0 {
			readSizes = []byte{3}
		}
		if len(readSizes) > 64 {
			readSizes = readSizes[:64]
		}

		// Partition payload into chunks, interleaving empty []byte{} and nil chunks.
		var chunks [][]byte
		pos := 0
		for i, sb := range splits {
			if len(chunks) >= 256 {
				break
			}
			switch {
			case sb == 0:
				if i%2 == 0 {
					chunks = append(chunks, nil)
				} else {
					chunks = append(chunks, []byte{})
				}
			case pos < len(payload):
				n := int(sb)
				if pos+n > len(payload) {
					n = len(payload) - pos
				}
				chunks = append(chunks, payload[pos:pos+n])
				pos += n
			}
		}
		if pos < len(payload) {
			chunks = append(chunks, payload[pos:])
		}
		// Add a trailing empty chunk sometimes.
		if flags&8 != 0 {
			chunks = append(chunks, []byte{})
		}

		failIdx := int(failAt)
		if failIdx < 0 {
			failIdx = -1
		}
		cancelIdx := int(cancelAt)
		if cancelIdx < 0 {
			cancelIdx = -1
		}
		closeIdx := int(closeAt)
		if closeIdx < 0 {
			closeIdx = -1
		}
		concurrentCancel := flags&2 != 0
		concurrentClose := flags&4 != 0

		boom := errors.New("fuzz chunk stream boom")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		var (
			idx          int
			closed       atomic.Int32
			cancelFired  atomic.Bool
			closeFired   atomic.Bool
			asyncWg      sync.WaitGroup
			readerHolder atomic.Pointer[ChunkReader]
		)

		s := NewStream(
			func(callCtx context.Context) ([]byte, bool, error) {
				if err := callCtx.Err(); err != nil {
					return nil, false, err
				}
				if cancelIdx >= 0 && idx == cancelIdx && cancelFired.CompareAndSwap(false, true) {
					if concurrentCancel {
						asyncWg.Add(1)
						go func() {
							defer asyncWg.Done()
							cancel()
						}()
						<-callCtx.Done()
						return nil, false, callCtx.Err()
					}
					cancel()
					return nil, false, callCtx.Err()
				}
				if closeIdx >= 0 && idx == closeIdx && closeFired.CompareAndSwap(false, true) {
					if r := readerHolder.Load(); r != nil {
						asyncWg.Add(1)
						go func() {
							defer asyncWg.Done()
							_ = r.Close()
						}()
						if concurrentClose {
							<-callCtx.Done()
							return nil, false, callCtx.Err()
						}
					}
				}
				if failIdx >= 0 && idx == failIdx {
					return nil, false, boom
				}
				if idx >= len(chunks) {
					return nil, false, nil
				}
				c := chunks[idx]
				idx++
				return c, true, nil
			},
			func() error {
				closed.Add(1)
				return nil
			},
			nil,
		)

		r := NewChunkReader(ctx, s)
		readerHolder.Store(r)

		var got []byte
		var termErr error
		opIdx := 0
		lastZero := false
		maxSteps := len(payload)*3 + len(chunks)*2 + len(readSizes) + 64
		for step := 0; step < maxSteps; step++ {
			rb := readSizes[opIdx%len(readSizes)]
			opIdx++

			var sz int
			switch rb % 8 {
			case 0:
				if lastZero {
					sz = 1
				} else {
					sz = 0
				}
			case 1:
				sz = 1
			case 2:
				sz = 2
			case 3:
				sz = 3
			case 4:
				sz = 7
			case 5:
				sz = int(rb%31) + 1
			case 6:
				sz = int(rb)*4 + 1
			default:
				sz = len(payload) + 13
			}
			lastZero = sz == 0

			buf := make([]byte, sz)
			n, err := r.Read(buf)
			if n < 0 || n > sz {
				t.Fatalf("ChunkReader.Read(%d) returned invalid n=%d", sz, n)
			}
			if sz > 0 && n == 0 && err == nil {
				t.Fatalf("ChunkReader.Read(%d) returned (0, nil)", sz)
			}
			got = append(got, buf[:n]...)
			if err != nil {
				termErr = err
				break
			}
		}

		asyncWg.Wait()

		if termErr == nil {
			t.Fatalf("ChunkReader loop did not terminate within %d steps (got=%d len=%d)", maxSteps, len(got), len(payload))
		}
		if !bytes.HasPrefix(payload, got) {
			t.Fatalf("ChunkReader got len=%d is not prefix of payload len=%d", len(got), len(payload))
		}

		if !closeFired.Load() {
			if errors.Is(termErr, io.EOF) {
				if n, err := r.Read(make([]byte, 4)); n != 0 || !errors.Is(err, io.EOF) {
					t.Fatalf("post-EOF Read = (%d, %v), want (0, io.EOF)", n, err)
				}
			} else {
				if n, err := r.Read(make([]byte, 4)); n != 0 || !errors.Is(err, termErr) {
					t.Fatalf("post-error Read = (%d, %v), want (0, %v)", n, err, termErr)
				}
			}
		}

		cleanEnd := (failIdx < 0 || failIdx > len(chunks)) &&
			(cancelIdx < 0 || cancelIdx > len(chunks)) &&
			(closeIdx < 0 || closeIdx > len(chunks))
		if cleanEnd {
			if !errors.Is(termErr, io.EOF) || !bytes.Equal(got, payload) {
				t.Fatalf("clean ChunkReader = (len=%d, err=%v), want (len=%d, io.EOF)", len(got), termErr, len(payload))
			}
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
		if _, err := r.Read(make([]byte, 4)); !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("post-Close Read = %v, want ErrStreamClosed", err)
		}
	})
}

// TestStreamChanCloseWithoutContextCancel verifies that closing a Stream unblocks
// a Stream.Chan goroutine parked on an unbuffered send even when ctx is never
// cancelled, destroys the undelivered element, and leaks zero goroutines.
func TestStreamChanCloseWithoutContextCancel(t *testing.T) {
	pulled := make(chan struct{})
	var destroyed, closed atomic.Int32
	s := NewStream(
		func(ctx context.Context) (int, bool, error) {
			select {
			case <-pulled:
				return 0, false, nil
			default:
				close(pulled)
				return 99, true, nil
			}
		},
		func() error {
			closed.Add(1)
			return nil
		},
		func(v int) {
			if v == 99 {
				destroyed.Add(1)
			}
		},
	)

	ch, errCh := s.Chan(context.Background())
	<-pulled
	// Close without cancelling context.Background() and without reading ch.
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case err := <-errCh:
		if !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("errCh = %v, want ErrStreamClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Stream.Chan goroutine hung after Stream.Close without ctx cancel")
	}
	if _, ok := <-ch; ok {
		t.Fatal("ch still open after Close")
	}
	if destroyed.Load() != 1 {
		t.Fatalf("destroyed = %d, want 1", destroyed.Load())
	}
	if closed.Load() != 1 {
		t.Fatalf("closed = %d, want 1", closed.Load())
	}

	// Nil receiver guards on Error and TypedError.
	var nilErr *Error
	if nilErr.Error() != "<nil>" || nilErr.Unwrap() != nil {
		t.Fatalf("nil *Error methods unexpected: %q / %v", nilErr.Error(), nilErr.Unwrap())
	}
	var nilTyped *TypedError
	if nilTyped.Error() != "<nil>" || nilTyped.Destroy() != nil {
		t.Fatalf("nil *TypedError methods unexpected: %q / %v", nilTyped.Error(), nilTyped.Destroy())
	}
}
