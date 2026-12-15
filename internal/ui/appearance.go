package ui

import "github.com/dyike/keel/ui/window"

func systemDark() bool { return window.SystemAppearance() == window.AppearanceDark }
