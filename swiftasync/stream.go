package swiftasync

import (
	"context"
	"iter"
	"sync"
)

// Stream iterates asynchronously over elements produced by a Swift AsyncSequence,
// AsyncStream, or custom async iterator.
//
// [Stream.Next] pulls one element at a time and serializes access to the
// underlying mutating iterator. [Stream.All] exposes a zero-goroutine-leak
// [iter.Seq2] range adapter over Next. [Stream.Chan] bridges Next onto a
// read-only channel for callers that need select, cancelling in-flight pulls on
// ctx.Done() and destroying any undelivered owned element on abort.
//
// Call [Stream.Close] when finished (even after early break or cancellation) to
// release the underlying Swift iterator value. Close cancels any in-flight Next
// call and waits for it to finish before running the close hook.
//
// A zero-value Stream is safe to call: Next returns [ErrStreamClosed] and Close
// returns nil. All methods on Stream are safe for concurrent use.
type Stream[T any] struct {
	next        func(context.Context) (T, bool, error)
	closeFn     func() error
	destroyElem func(T)

	closeCtx    context.Context
	closeCancel context.CancelFunc

	opMu   sync.Mutex
	closed bool
	done   bool
}

// NewStream wraps a pull function next, an optional close hook closeFn, and an
// optional per-element cleanup destroyElem (called only for elements produced
// by next that cannot be delivered because of cancellation or stream abort).
func NewStream[T any](next func(context.Context) (T, bool, error), closeFn func() error, destroyElem func(T)) *Stream[T] {
	cctx, ccancel := context.WithCancel(context.Background())
	return &Stream[T]{
		next:        next,
		closeFn:     closeFn,
		destroyElem: destroyElem,
		closeCtx:    cctx,
		closeCancel: ccancel,
	}
}

func (s *Stream[T]) destroyElement(v T) {
	if s != nil && s.destroyElem != nil {
		s.destroyElem(v)
	}
}

// Next pulls the next element from the stream.
//
// It returns (val, true, nil) for an element, (zero, false, nil) when the
// stream ends cleanly, or (zero, false, err) on error (including [ErrNilContext]
// and [ErrStreamClosed]). Calling Next after clean exhaustion returns
// (zero, false, nil) without invoking Swift again.
func (s *Stream[T]) Next(ctx context.Context) (T, bool, error) {
	var zero T
	if ctx == nil {
		return zero, false, ErrNilContext
	}
	if s == nil || s.next == nil {
		return zero, false, ErrStreamClosed
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.closed || (s.closeCtx != nil && s.closeCtx.Err() != nil) {
		return zero, false, ErrStreamClosed
	}
	if s.done {
		return zero, false, nil
	}

	callCtx := ctx
	if ctx.Err() == nil && s.closeCtx != nil {
		var cancelCall context.CancelFunc
		callCtx, cancelCall = context.WithCancel(ctx)
		defer cancelCall()
		stopClose := context.AfterFunc(s.closeCtx, cancelCall)
		defer stopClose()
	}
	v, ok, err := s.next(callCtx)
	if s.closeCtx != nil && s.closeCtx.Err() != nil {
		if err == nil && ok {
			s.destroyElement(v)
		}
		if ctx.Err() == nil {
			return zero, false, ErrStreamClosed
		}
		if err != nil {
			return zero, false, err
		}
		return zero, false, ctx.Err()
	}
	if err != nil {
		if ctx.Err() == nil {
			s.done = true
		}
		return zero, false, err
	}
	if !ok {
		s.done = true
		return zero, false, nil
	}
	return v, true, nil
}

// All returns an [iter.Seq2] sequence yielding elements from s until exhaustion,
// error, or early break from the loop body.
//
// All spawns no background goroutine: breaking out of the range loop stops
// pulling immediately without stranding any unyielded owned element.
func (s *Stream[T]) All(ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		for {
			v, ok, err := s.Next(ctx)
			if err != nil {
				yield(zero, err)
				return
			}
			if !ok {
				return
			}
			if !yield(v, nil) {
				return
			}
		}
	}
}

// Chan starts a single goroutine that pulls elements from s and delivers them
// on the returned unbuffered channel until the stream finishes, errors, or ctx
// is cancelled.
//
// The returned error channel (buffered size 1) receives the terminal error (if
// any, including ctx.Err() on cancellation) and is closed after the element
// channel closes and the pull goroutine has exited. Any element pulled from
// Swift that cannot be delivered because ctx was cancelled is destroyed via the
// stream's cleanup hook before the goroutine exits.
func (s *Stream[T]) Chan(ctx context.Context) (<-chan T, <-chan error) {
	ch := make(chan T)
	errCh := make(chan error, 1)
	if ctx == nil {
		errCh <- ErrNilContext
		close(ch)
		close(errCh)
		return ch, errCh
	}
	go func() {
		defer close(errCh)
		defer close(ch)
		var closeDone <-chan struct{}
		if s != nil && s.closeCtx != nil {
			closeDone = s.closeCtx.Done()
		}
		for {
			if err := ctx.Err(); err != nil {
				errCh <- err
				return
			}
			v, ok, err := s.Next(ctx)
			if err != nil {
				errCh <- err
				return
			}
			if !ok {
				if err := ctx.Err(); err != nil {
					errCh <- err
				}
				return
			}
			if err := ctx.Err(); err != nil {
				s.destroyElement(v)
				errCh <- err
				return
			}
			if s.closeCtx != nil && s.closeCtx.Err() != nil {
				s.destroyElement(v)
				errCh <- ErrStreamClosed
				return
			}
			select {
			case ch <- v:
			case <-ctx.Done():
				s.destroyElement(v)
				errCh <- ctx.Err()
				return
			case <-closeDone:
				s.destroyElement(v)
				errCh <- ErrStreamClosed
				return
			}
		}
	}()
	return ch, errCh
}

// Close cancels any in-flight Next call, waits for it to return, and runs the
// stream's close hook once to release the underlying Swift iterator. It is safe
// to call multiple times.
func (s *Stream[T]) Close() error {
	if s == nil {
		return nil
	}
	if s.closeCancel != nil {
		s.closeCancel()
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.closeFn != nil {
		return s.closeFn()
	}
	return nil
}

// Map transforms each element pulled from s with fn, immediately releasing
// each source element via s's cleanup hook after fn returns. Closing the
// returned stream closes s.
//
// Use [MapStream] when mapped elements U also require a per-element cleanup
// hook on cancellation.
func (s *Stream[T]) Map[U any](fn func(T) (U, error)) *Stream[U] {
	return MapStream(s, fn, nil)
}

// MapStream transforms each element pulled from src with fn, immediately
// releasing the source element via src's cleanup hook after fn returns. Closing
// the returned stream closes src.
func MapStream[A, B any](src *Stream[A], fn func(A) (B, error), destroyB func(B)) *Stream[B] {
	return NewStream(
		func(ctx context.Context) (B, bool, error) {
			var zero B
			if src == nil || fn == nil {
				return zero, false, ErrStreamClosed
			}
			a, ok, err := src.Next(ctx)
			if err != nil || !ok {
				return zero, false, err
			}
			defer src.destroyElement(a)
			b, mapErr := fn(a)
			if mapErr != nil {
				return zero, false, mapErr
			}
			return b, true, nil
		},
		func() error {
			if src == nil {
				return nil
			}
			return src.Close()
		},
		destroyB,
	)
}
