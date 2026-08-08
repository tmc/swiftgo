//go:build darwin && arm64 && cgo

package swiftui

/*
#include <pthread.h>
static int swiftgo_swiftui_main_thread(void) { return pthread_main_np(); }
*/
import "C"

func mainThread() bool { return C.swiftgo_swiftui_main_thread() != 0 }
