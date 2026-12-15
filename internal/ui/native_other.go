//go:build !darwin || !cgo

package ui

import "github.com/dyike/keel/ui/window"

func nativeAppearance(value string) { _ = window.SetNativeAppearance(window.Appearance(value)) }

const nativeAvailable = false

func installNative(*app)                  {}
func setHotkey(bool)                      {}
func nativeMenu([]string, func(int)) bool { return false }
func toggleQuick(string) bool             { return false }

func fixSettingsSize(int, int) {}
func agentBadge(n int)         {}
func agentChime()              {}
