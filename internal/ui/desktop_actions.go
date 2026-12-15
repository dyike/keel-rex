package ui

import (
	uv "github.com/charmbracelet/ultraviolet"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

func (a *app) tabMenu(t *workspace) {
	if a.window == nil || os.Getenv("KEEL_HEADLESS") == "1" || !nativeMenu([]string{"Rename tab", "Move tab left", "Move tab right", "Move to new window", "Close tab"}, func(n int) {
		i := slices.Index(a.tabs, t)
		if a.closed || i < 0 {
			return
		}
		switch n {
		case 0:
			a.activate(i)
			a.startRename()
		case 1:
			a.moveTab(t, i-1)
		case 2:
			a.moveTab(t, i+1)
		case 3:
			a.detachTab(t)
		case 4:
			a.closeSpecificTab(t)
		}
	}) {
		a.menuTab = t
	}
}
func (a *app) paneMenu(p *pane) {
	if a.window == nil || os.Getenv("KEEL_HEADLESS") == "1" || !nativeMenu([]string{"Split right", "Split down", "Zoom / restore", "Close pane"}, func(n int) {
		if a.closed {
			return
		}
		if containsPane(a.tabs[a.active].root, p) {
			a.focusPane(p)
			a.runCommand([]string{"split-right", "split-down", "zoom", "close-pane"}[n])
		}
	}) {
		a.contextPane = p
	}
}

func quotePaths(paths []string) string {
	var out []string
	for _, s := range paths {
		if strings.ContainsAny(s, "\r\n\x00") {
			continue
		}
		out = append(out, "'"+strings.ReplaceAll(s, "'", "'\\''")+"'")
	}
	return strings.Join(out, " ")
}

func linkAt(cells []uv.Cell, cols, i int) string {
	if cols <= 0 || i < 0 || i >= len(cells) {
		return ""
	}
	raw := cells[i].Link.URL
	if raw == "" {
		start, end := i, i
		for start%cols > 0 && strings.TrimSpace(cells[start-1].Content) != "" {
			start--
		}
		for end < len(cells) && end < (i/cols+1)*cols && strings.TrimSpace(cells[end].Content) != "" {
			end++
		}
		var b strings.Builder
		for _, c := range cells[start:end] {
			b.WriteString(c.Content)
		}
		raw = strings.Trim(b.String(), "<>[]()\"'.,;")
	}
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return ""
	}
	return u.String()
}
func openLink(link string) {
	tool := "xdg-open"
	args := []string{link}
	switch runtime.GOOS {
	case "darwin":
		tool = "open"
	case "windows":
		tool = "rundll32"
		args = append([]string{"url.dll,FileProtocolHandler"}, args...)
	}
	go exec.Command(tool, args...).Run()
}
