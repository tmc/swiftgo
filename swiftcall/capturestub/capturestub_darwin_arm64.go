//go:build darwin && arm64

// See doc.go: this is a test instrument, not consumer assembly.
package capturestub

import "fmt"

const (
	nWords = 36

	wSP    = 11
	wVec   = 12
	wStack = 28
)

// capbuf is written by captureStub while the goroutine is off the Go stack.
// It is pointer-free, so it lives in noptrbss and needs no pinning.
var capbuf [nWords]uint64

// resbuf is read by resultStub: x0..x3, x21, then v0..v3 as 128-bit pairs.
var resbuf [4 + 1 + 8]uint64

var captureStubAddr uintptr
var resultStubAddr uintptr

func captureStub()
func resultStub()

// CaptureAddr is the address to hand Plan.Execute in place of a Swift symbol.
func CaptureAddr() uintptr { return captureStubAddr }

// ResultAddr is the address of the stub that writes result sentinels.
func ResultAddr() uintptr { return resultStubAddr }

// Image is one observed call-in register image.
type Image struct {
	X     [8]uint64 // x0..x7
	X8    uint64    // indirect result address
	X20   uint64    // self
	X21   uint64    // error register as the callee saw it
	SP    uint64    // stack pointer at entry
	V     [8][2]uint64
	Stack [8]uint64 // the first 64 bytes of the stack argument area
}

// Reset clears the buffer so a stale image cannot be mistaken for a fresh one.
func Reset() {
	for i := range capbuf {
		capbuf[i] = 0
	}
}

// Read snapshots the buffer captureStub last wrote.
func Read() Image {
	var im Image
	copy(im.X[:], capbuf[0:8])
	im.X8, im.X20, im.X21, im.SP = capbuf[8], capbuf[9], capbuf[10], capbuf[wSP]
	for i := 0; i < 8; i++ {
		im.V[i][0] = capbuf[wVec+2*i]
		im.V[i][1] = capbuf[wVec+2*i+1]
	}
	copy(im.Stack[:], capbuf[wStack:wStack+8])
	return im
}

// SetResult installs the sentinels resultStub writes.
func SetResult(x [4]uint64, err uint64, v [4][2]uint64) {
	copy(resbuf[0:4], x[:])
	resbuf[4] = err
	for i := 0; i < 4; i++ {
		resbuf[5+2*i] = v[i][0]
		resbuf[5+2*i+1] = v[i][1]
	}
}

func (im Image) String() string {
	s := ""
	for i, v := range im.X {
		s += fmt.Sprintf("x%d  = %#016x\n", i, v)
	}
	s += fmt.Sprintf("x8  = %#016x\nx20 = %#016x\nx21 = %#016x\nsp  = %#016x\n", im.X8, im.X20, im.X21, im.SP)
	for i, v := range im.V {
		s += fmt.Sprintf("v%d  = %#016x:%#016x\n", i, v[1], v[0])
	}
	for i, v := range im.Stack {
		s += fmt.Sprintf("st%d = %#016x\n", i, v)
	}
	return s
}
