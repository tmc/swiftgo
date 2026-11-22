package swiftasync

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStreamCloseRacesNextDestroysAndReturnsErrStreamClosed(t *testing.T) {
	t.Run("racing-element-destroyed-on-close", func(t *testing.T) {
		entered := make(chan struct{})
		releaseNext := make(chan struct{})
		var destroyed atomic.Int32

		s := NewStream(
			func(ctx context.Context) (int, bool, error) {
				close(entered)
				<-releaseNext
				return 42, true, nil
			},
			nil,
			func(v int) {
				if v == 42 {
					destroyed.Add(1)
				}
			},
		)

		type res struct {
			v   int
			ok  bool
			err error
		}
		nextCh := make(chan res, 1)
		go func() {
			v, ok, err := s.Next(context.Background())
			nextCh <- res{v, ok, err}
		}()

		<-entered
		closeDone := make(chan error, 1)
		go func() {
			closeDone <- s.Close()
		}()

		// Wait until Close has cancelled closeCtx before letting next return.
		deadline := time.Now().Add(2 * time.Second)
		for s.closeCtx.Err() == nil && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if s.closeCtx.Err() == nil {
			t.Fatal("Close did not cancel closeCtx")
		}
		close(releaseNext)

		got := <-nextCh
		if err := <-closeDone; err != nil {
			t.Fatalf("Close: %v", err)
		}
		if got.ok || got.v != 0 || !errors.Is(got.err, ErrStreamClosed) {
			t.Fatalf("Next = (%d, %v, %v), want (0, false, ErrStreamClosed)", got.v, got.ok, got.err)
		}
		if got := destroyed.Load(); got != 1 {
			t.Fatalf("destroyElem calls = %d, want 1", got)
		}
	})

	t.Run("racing-cancel-maps-to-ErrStreamClosed", func(t *testing.T) {
		entered := make(chan struct{})
		s := NewStream(
			func(ctx context.Context) (int, bool, error) {
				close(entered)
				<-ctx.Done()
				return 0, false, ctx.Err()
			},
			nil,
			nil,
		)

		errCh := make(chan error, 1)
		go func() {
			_, _, err := s.Next(context.Background())
			errCh <- err
		}()

		<-entered
		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if err := <-errCh; !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("in-flight Next after Close returned %v, want ErrStreamClosed", err)
		}
	})

	t.Run("closeCtx-cancelled-before-next-skips-pull", func(t *testing.T) {
		var calls atomic.Int32
		s := NewStream(
			func(ctx context.Context) (int, bool, error) {
				calls.Add(1)
				return 1, true, nil
			},
			nil,
			nil,
		)
		// Simulate the window where Close cancelled closeCtx before acquiring opMu.
		s.closeCancel()
		_, ok, err := s.Next(context.Background())
		if ok || !errors.Is(err, ErrStreamClosed) {
			t.Fatalf("Next = (_, %v, %v), want (false, ErrStreamClosed)", ok, err)
		}
		if calls.Load() != 0 {
			t.Fatalf("s.next called %d times after closeCtx cancelled, want 0", calls.Load())
		}
	})
}

func TestStreamTerminalErrorMarksDone(t *testing.T) {
	boom := errors.New("terminal producer error")
	var calls atomic.Int32
	s := NewStream(
		func(ctx context.Context) (int, bool, error) {
			if err := ctx.Err(); err != nil {
				return 0, false, err
			}
			n := calls.Add(1)
			if n == 1 {
				return 10, true, nil
			}
			return 0, false, boom
		},
		nil,
		nil,
	)
	defer s.Close()

	// Context cancellation must not mark the stream done.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.Next(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("Next(canceled) err = %v, want context.Canceled", err)
	}

	v, ok, err := s.Next(context.Background())
	if err != nil || !ok || v != 10 {
		t.Fatalf("first live Next = (%d, %v, %v), want (10, true, nil)", v, ok, err)
	}
	if _, ok, err := s.Next(context.Background()); ok || !errors.Is(err, boom) {
		t.Fatalf("error Next = (_, %v, %v), want (false, %v)", ok, err, boom)
	}
	// Subsequent Next must return (0, false, nil) without re-entering s.next.
	callsBefore := calls.Load()
	v, ok, err = s.Next(context.Background())
	if err != nil || ok || v != 0 {
		t.Fatalf("post-error Next = (%d, %v, %v), want (0, false, nil)", v, ok, err)
	}
	if calls.Load() != callsBefore {
		t.Fatalf("s.next re-entered after terminal error: calls %d -> %d", callsBefore, calls.Load())
	}
}

func TestStreamNextPanicCleansUpCallContext(t *testing.T) {
	var callCtx context.Context
	s := NewStream(
		func(ctx context.Context) (int, bool, error) {
			callCtx = ctx
			panic("boom in next")
		},
		nil,
		nil,
	)
	defer s.Close()

	func() {
		defer func() { _ = recover() }()
		_, _, _ = s.Next(context.Background())
	}()

	if callCtx == nil {
		t.Fatal("callCtx was not captured")
	}
	if callCtx.Err() == nil {
		t.Fatal("callCtx remained active after s.next panicked; cancelCall/stopClose were not deferred")
	}
}

func TestMapStreamDestroysElementOnPanic(t *testing.T) {
	var destroyed atomic.Int32
	idx := 0
	src := NewStream(
		func(ctx context.Context) (int, bool, error) {
			idx++
			return idx, true, nil
		},
		nil,
		func(int) { destroyed.Add(1) },
	)
	mapped := MapStream(src, func(int) (int, error) {
		panic("boom in map fn")
	}, nil)
	defer mapped.Close()

	func() {
		defer func() { _ = recover() }()
		_, _, _ = mapped.Next(context.Background())
	}()

	if got := destroyed.Load(); got != 1 {
		t.Fatalf("source destroyElem calls = %d, want 1", got)
	}
}

func TestChunkReaderReadRefusesBufferedBytesOnceCloseBegins(t *testing.T) {
	closeEntered := make(chan struct{})
	allowCloseFinish := make(chan struct{})

	idx := 0
	s := NewStream(
		func(ctx context.Context) ([]byte, bool, error) {
			if idx == 0 {
				idx++
				return []byte("abcdefgh"), true, nil
			}
			return nil, false, nil
		},
		func() error {
			close(closeEntered)
			<-allowCloseFinish
			return nil
		},
		nil,
	)
	r := NewChunkReader(context.Background(), s)

	buf := make([]byte, 2)
	n, err := r.Read(buf)
	if err != nil || string(buf[:n]) != "ab" {
		t.Fatalf("first Read = (%q, %v), want (\"ab\", nil)", buf[:n], err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = r.Close()
	}()

	<-closeEntered
	n2, err2 := r.Read(buf)
	close(allowCloseFinish)
	wg.Wait()

	if n2 != 0 || !errors.Is(err2, ErrStreamClosed) {
		t.Fatalf("Read during Close = (%d, %v), want (0, ErrStreamClosed)", n2, err2)
	}
}
