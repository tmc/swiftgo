//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// The keyed-ids differential: ForEachIDs([7,3]) with id-derived labels must
// render identically to the bridge VStack of the same labels. The wrong arm
// derives labels from the loop INDEX instead of the supplied ID, which is
// exactly the failure this unit guards — caller ids reaching Swift as
// something other than the caller's keys.
func TestForEachKeyedIDs(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_FOREACH_IDS_CHILD") != "1" {
		t.Skip("run by TestForEachKeyedIDsOracle and TestForEachKeyedIDsMutation")
	}
	wrong := os.Getenv("SWIFTUI_V2_FOREACH_IDS_WRONG") == "1"
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			ids := []int64{7, 3}
			index := 0
			forEach, err := a.ForEachIDs(ids, func(id int64) *View {
				label := fmt.Sprintf("K%02d", id)
				if wrong {
					label = fmt.Sprintf("I%02d", index)
				}
				index++
				v, vErr := a.Text(label)
				if vErr != nil {
					return nil
				}
				return v
			})
			if err != nil {
				return err
			}
			direct, err := a.VStack(forEach)
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)

			// The bridge always renders what the caller's IDs imply, never
			// whatever the direct side actually drew.
			bridgeChildren := make([]uintptr, len(ids))
			for i, id := range ids {
				label := fmt.Sprintf("K%02d", id)
				input := append([]byte(label), 0)
				var p runtime.Pinner
				p.Pin(unsafe.SliceData(input))
				bridgeChildren[i] = o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
				p.Unpin()
				runtime.KeepAlive(input)
				defer o.releaseView(t, bridgeChildren[i])
			}
			var p runtime.Pinner
			p.Pin(&bridgeChildren[0])
			bridge := o.call(t, o.vstack, uintptr(unsafe.Pointer(&bridgeChildren[0])), uintptr(len(ids)))
			p.Unpin()
			defer o.releaseView(t, bridge)
			single := bridgeChildren[:1]
			p.Pin(&single[0])
			previous := o.call(t, o.vstack, uintptr(unsafe.Pointer(&single[0])), 1)
			p.Unpin()
			defer o.releaseView(t, previous)

			bridgePNG := o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 256)
			if bytes.Equal(bridgePNG, o.pngSize(t, previous, filepath.Join(dir, "previous.png"), 256)) {
				return errors.New("bridge cannot distinguish two and one keyed-ids children")
			}
			directPNG := o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 256)
			if !bytes.Equal(directPNG, bridgePNG) {
				return errors.New("direct and bridge ForEachIDs differ")
			}
			return nil
		})
		marker := "swiftgo v2 ForEachIDs oracle active"
		if wrong {
			marker = "swiftgo v2 ForEachIDs wrong mutation active"
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", marker, err)
			t.Fatalf("%s: %v", marker, err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

func forEachIDsChild(t *testing.T, wrong bool, wantMarker string) {
	oracleBridge(t)
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestForEachKeyedIDs$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_FOREACH_IDS_CHILD=1")
	if wrong {
		cmd.Env = append(cmd.Env, "SWIFTUI_V2_FOREACH_IDS_WRONG=1")
	}
	out, err := cmd.CombinedOutput()
	if (wrong && (err == nil || !bytes.Contains(out, []byte("direct and bridge ForEachIDs differ")))) ||
		(!wrong && err != nil) || !bytes.Contains(out, []byte(wantMarker)) || ctx.Err() != nil {
		t.Fatalf("ForEachIDs child (wrong=%v): %v: %s", wrong, err, out)
	}
}

func TestForEachKeyedIDsOracle(t *testing.T) {
	forEachIDsChild(t, false, "swiftgo v2 ForEachIDs oracle active")
}

func TestForEachKeyedIDsMutation(t *testing.T) {
	forEachIDsChild(t, true, "swiftgo v2 ForEachIDs wrong mutation active")
}
