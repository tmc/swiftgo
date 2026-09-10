//go:build darwin && arm64 && servicegenerated

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/tmc/swiftgo/example/localtextservice/generated"
	"github.com/tmc/swiftgo/swiftruntime"
)

const library = "example/localtextservice/.build/liblocaltextservice.dylib"

type receipt struct {
	ConfiguredAfterError bool     `json:"configured_after_error"`
	ErrorReleased        bool     `json:"error_released"`
	PendingCompleted     bool     `json:"pending_completed"`
	Progress             []string `json:"progress"`
	CallbackDestroyed    bool     `json:"callback_destroyed"`
	ReceiverReleased     bool     `json:"receiver_released"`
	Result               int      `json:"result"`
}

func main() {
	r, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "localtextservice:", err)
		os.Exit(1)
	}
	b, err := json.Marshal(r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "localtextservice:", err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}

func run() (receipt, error) {
	lib, err := localtextservice.Open(library)
	if err != nil {
		return receipt{}, err
	}
	defer lib.Close()

	beforeFailure, err := lib.ServiceFailureDeinitCount()
	if err != nil {
		return receipt{}, err
	}
	beforeService, err := lib.LocalTextServiceDeinitCount()
	if err != nil {
		return receipt{}, err
	}
	service, err := lib.NewLocalTextService()
	if err != nil {
		return receipt{}, err
	}
	closedService := false
	defer func() {
		if !closedService {
			_ = service.Close()
		}
	}()

	if _, err := service.Configure(0); err == nil {
		return receipt{}, errors.New("invalid configuration did not throw")
	} else {
		var thrown *swiftruntime.SwiftError
		if !errors.As(err, &thrown) || thrown.Ptr == 0 {
			return receipt{}, fmt.Errorf("invalid configuration error = %v", err)
		}
	}
	afterFailure, err := lib.ServiceFailureDeinitCount()
	if err != nil {
		return receipt{}, err
	}
	if afterFailure != beforeFailure+1 {
		return receipt{}, fmt.Errorf("failure deinits = %d, want %d", afterFailure, beforeFailure+1)
	}
	configured, err := service.Configure(1)
	if err != nil {
		return receipt{}, fmt.Errorf("configure after error: %w", err)
	}
	if configured != 3 {
		return receipt{}, fmt.Errorf("configure after error = %d, want 3", configured)
	}

	var progress struct {
		sync.Mutex
		values []string
	}
	callback, err := lib.NewCallbackStringVoid(func(message string) {
		progress.Lock()
		progress.values = append(progress.values, message)
		progress.Unlock()
	})
	if err != nil {
		return receipt{}, err
	}
	defer callback.Close()
	if got, err := service.InstallProgress(callback); err != nil || got != 1 {
		return receipt{}, fmt.Errorf("install progress = %d, %v", got, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resultc := make(chan struct {
		value int
		err   error
	}, 1)
	go func() {
		value, err := lib.ServiceBegin(ctx, 5)
		resultc <- struct {
			value int
			err   error
		}{value, err}
	}()
	for {
		ready, err := lib.ServiceReady(ctx)
		if err != nil {
			return receipt{}, err
		}
		if ready == 1 {
			break
		}
		select {
		case <-ctx.Done():
			return receipt{}, ctx.Err()
		case <-time.After(time.Millisecond):
		}
	}
	if got, err := lib.ServiceResume(ctx); err != nil || got != 1 {
		return receipt{}, fmt.Errorf("resume = %d, %v", got, err)
	}
	completed := <-resultc
	if completed.err != nil {
		return receipt{}, fmt.Errorf("transform: %w", completed.err)
	}
	if completed.value != 1508 {
		return receipt{}, fmt.Errorf("transform = %d, want 1508", completed.value)
	}

	if err := callback.Close(); err != nil {
		return receipt{}, err
	}
	if callback.Destroyed() {
		return receipt{}, errors.New("callback was destroyed while Swift still held it")
	}
	if got, err := service.ClearProgress(); err != nil || got != 1 {
		return receipt{}, fmt.Errorf("clear progress = %d, %v", got, err)
	}
	if !callback.Destroyed() {
		return receipt{}, errors.New("callback was not destroyed after Swift released it")
	}
	if err := callback.Err(); err != nil {
		return receipt{}, err
	}
	if err := service.Close(); err != nil {
		return receipt{}, err
	}
	closedService = true
	afterService, err := lib.LocalTextServiceDeinitCount()
	if err != nil {
		return receipt{}, err
	}
	if afterService != beforeService+1 {
		return receipt{}, fmt.Errorf("service deinits = %d, want %d", afterService, beforeService+1)
	}
	progress.Lock()
	messages := append([]string(nil), progress.values...)
	progress.Unlock()
	if len(messages) != 2 || messages[0] != "load:SWIFTGO LOCAL SERVICE" || messages[1] != "transform:1508" {
		return receipt{}, fmt.Errorf("progress = %q", messages)
	}
	return receipt{
		ConfiguredAfterError: true,
		ErrorReleased:        true,
		PendingCompleted:     true,
		Progress:             messages,
		CallbackDestroyed:    true,
		ReceiverReleased:     true,
		Result:               completed.value,
	}, nil
}
