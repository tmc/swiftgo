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
	"testing"
	"time"
)

func TestHStack(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_HSTACK_CHILD") != "1" {
		t.Skip("run by TestHStackOracle and TestHStackMutation")
	}
	axisWrong := os.Getenv("SWIFTUI_V2_HSTACK_AXIS_WRONG") == "1"
	errAxis := errors.New("HStack and VStack of the same children render identically")
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			labels := []string{"H00", "H01", "H00", "H00", "H01"}
			texts := make([]*View, len(labels))
			for i, label := range labels {
				v, err := a.Text(label)
				if err != nil {
					return err
				}
				texts[i] = v
			}
			pair := a.HStack
			if axisWrong {
				pair = a.VStack
			}
			two, err := pair(texts[0], texts[1])
			if err != nil {
				return err
			}
			one, err := a.HStack(texts[2])
			if err != nil {
				return err
			}
			vertical, err := a.VStack(texts[3], texts[4])
			if err != nil {
				return err
			}
			twoBox := o.call(t, o.box, uintptr(two.pointer()))
			defer o.releaseView(t, twoBox)
			oneBox := o.call(t, o.box, uintptr(one.pointer()))
			defer o.releaseView(t, oneBox)
			verticalBox := o.call(t, o.box, uintptr(vertical.pointer()))
			defer o.releaseView(t, verticalBox)
			pngTwo := o.pngSize(t, twoBox, filepath.Join(dir, "two.png"), 256)
			if bytes.Equal(pngTwo, o.pngSize(t, oneBox, filepath.Join(dir, "one.png"), 256)) {
				return errors.New("HStack cannot distinguish 2 and 1 children")
			}
			if bytes.Equal(pngTwo, o.pngSize(t, verticalBox, filepath.Join(dir, "vertical.png"), 256)) {
				return errAxis
			}
			return nil
		})
		if err != nil {
			if axisWrong && errors.Is(err, errAxis) {
				fmt.Fprintln(os.Stderr, "swiftgo v2 HStack axis mutation active")
				os.Exit(1)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 HStack oracle active")
		os.Exit(0)
	})
}

func TestHStackOracle(t *testing.T) { hstackChild(t, nil, "swiftgo v2 HStack oracle active") }
func TestHStackMutation(t *testing.T) {
	hstackChild(t, []string{"SWIFTUI_V2_HSTACK_AXIS_WRONG=1"}, "swiftgo v2 HStack axis mutation active")
}
func hstackChild(t *testing.T, extra []string, marker string) {
	oracleBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHStack$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_HSTACK_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (len(extra) == 0 && err != nil) || (len(extra) > 0 && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("HStack child: %v: %s", err, out)
	}
}

func TestSpacer(t *testing.T) {
	if os.Getenv("SWIFTUI_V2_SPACER_CHILD") != "1" {
		t.Skip("run by TestSpacerOracle and TestSpacerMutation")
	}
	drop := os.Getenv("SWIFTUI_V2_SPACER_DROP") == "1"
	errSpacer := errors.New("Spacer changed nothing between its siblings")
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			texts := make([]*View, 5)
			for i := range texts {
				v, err := a.Text(fmt.Sprintf("S%02d", i%2))
				if err != nil {
					return err
				}
				texts[i] = v
			}
			single, err := a.HStack(texts[4])
			if err != nil {
				return err
			}
			plain, err := a.HStack(texts[2], texts[3])
			if err != nil {
				return err
			}
			spaced := texts[:2]
			if !drop {
				spacer, err := a.Spacer()
				if err != nil {
					return err
				}
				spaced = []*View{texts[0], spacer, texts[1]}
			}
			with, err := a.HStack(spaced...)
			if err != nil {
				return err
			}
			singleBox := o.call(t, o.box, uintptr(single.pointer()))
			defer o.releaseView(t, singleBox)
			plainBox := o.call(t, o.box, uintptr(plain.pointer()))
			defer o.releaseView(t, plainBox)
			withBox := o.call(t, o.box, uintptr(with.pointer()))
			defer o.releaseView(t, withBox)
			pngPlain := o.pngSize(t, plainBox, filepath.Join(dir, "plain.png"), 256)
			if bytes.Equal(pngPlain, o.pngSize(t, singleBox, filepath.Join(dir, "single.png"), 256)) {
				return errors.New("HStack cannot distinguish 2 and 1 children")
			}
			if bytes.Equal(pngPlain, o.pngSize(t, withBox, filepath.Join(dir, "with.png"), 256)) {
				return errSpacer
			}
			return nil
		})
		if err != nil {
			if drop && errors.Is(err, errSpacer) {
				fmt.Fprintln(os.Stderr, "swiftgo v2 Spacer drop mutation active")
				os.Exit(1)
			}
			t.Fatal(err)
		}
		fmt.Fprintln(os.Stderr, "swiftgo v2 Spacer oracle active")
		os.Exit(0)
	})
}

func TestSpacerOracle(t *testing.T) { spacerChild(t, nil, "swiftgo v2 Spacer oracle active") }
func TestSpacerMutation(t *testing.T) {
	spacerChild(t, []string{"SWIFTUI_V2_SPACER_DROP=1"}, "swiftgo v2 Spacer drop mutation active")
}
func spacerChild(t *testing.T, extra []string, marker string) {
	oracleBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSpacer$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_V2_SPACER_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (len(extra) == 0 && err != nil) || (len(extra) > 0 && err == nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("Spacer child: %v: %s", err, out)
	}
}
