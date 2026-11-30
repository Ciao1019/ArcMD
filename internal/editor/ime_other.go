//go:build !darwin || ios

package editor

// DismissNativeIME is a no-op outside macOS desktop.
func DismissNativeIME() {}
