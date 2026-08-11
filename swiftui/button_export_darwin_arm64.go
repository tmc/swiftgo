//go:build darwin && arm64

package swiftui

import "github.com/ebitengine/purego"

var (
	buttonActionCallback  uintptr
	buttonReleaseCallback uintptr
)

func init() {
	buttonActionCallback = purego.NewCallback(func(context uintptr) {
		if runningApp == nil {
			return
		}
		if action := runningApp.actions[context]; action != nil {
			action()
		}
	})
	buttonReleaseCallback = purego.NewCallback(func(context uintptr) {
		if runningApp != nil {
			delete(runningApp.actions, context)
			delete(runningApp.actionContexts, context)
		}
	})
}
