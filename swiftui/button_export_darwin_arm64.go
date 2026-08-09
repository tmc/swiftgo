//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>
*/
import "C"

//export goSwiftUIButtonAction
func goSwiftUIButtonAction(context C.uintptr_t) {
	if runningApp == nil {
		return
	}
	if action := runningApp.actions[uintptr(context)]; action != nil {
		action()
	}
}

//export goSwiftUIButtonRelease
func goSwiftUIButtonRelease(context C.uintptr_t) {
	if runningApp != nil {
		delete(runningApp.actions, uintptr(context))
		delete(runningApp.actionContexts, uintptr(context))
	}
}
