//go:build windows

package main

import (
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

// Runs natively on GitHub Windows runner. No Google account, browser, gateway,
// network, or clipboard access; actual controls, resizing and scroll geometry.
func TestNativeFluentWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	api(u32, "SetProcessDpiAwarenessContext", ^uintptr(3))
	root = t.TempDir()
	data = filepath.Join(t.TempDir(), "state")
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	if err := createMainWindow(); err != nil {
		t.Fatal(err)
	}
	defer func() { api(u32, "DestroyWindow", window); releaseUI() }()
	if len(controls) != len(slots) || len(controls) > 46 {
		t.Fatalf("compact controls %d", len(controls))
	}
	for _, f := range fonts {
		if f == 0 {
			t.Fatal("font creation failed")
		}
	}
	for _, b := range brushes {
		if b == 0 {
			t.Fatal("brush creation failed")
		}
	}
	busy = false
	closing = false
	// Native theme switching preserves geometry and respects accessibility mode.
	for _, mode := range themeModes {
		if err := setAppearance(appearanceSettings{mode}); err != nil {
			t.Fatal(err)
		}
		if !skin.high && skin.dark != appearance.dark(darkMode()) {
			t.Fatal("wrong theme", mode)
		}
		if scrollY != 0 || renderedText[buttons[idTheme]] != themeButtonText() {
			t.Fatal("theme changed geometry or label")
		}
	}
	if err := setAppearance(defaultAppearance()); err != nil {
		t.Fatal(err)
	}
	networkDraft = defaultNetwork()
	updateNetworkPanel()
	if api(u32, "IsWindowEnabled", controls[idNetworkAddress]) != 0 {
		t.Fatal("direct mode enabled proxy field")
	}
	networkDraft.Mode = "manual"
	updateNetworkPanel()
	if api(u32, "IsWindowEnabled", controls[idNetworkAddress]) == 0 {
		t.Fatal("manual mode disabled proxy field")
	}
	networkDraft = defaultNetwork()
	updateNetworkPanel()
	paint(view{status: "等待 Google 账号就绪", online: true})
	if api(u32, "IsWindowEnabled", buttons[104]) != 0 || api(u32, "IsWindowEnabled", loginBtn) == 0 {
		t.Fatal("pre-login button state")
	}
	paint(view{status: "MCP 已就绪", online: true, mcp: true, key: "mock-only", models: "gemini-auto\ngemini-helium\ngemini-neon"})
	for i, a := range agentProfiles {
		selectAgent(i)
		if api(u32, "IsWindowEnabled", buttons[idAgentCopy]) == 0 {
			t.Fatal("agent copy disabled", a.name)
		}
		if a.format == "dsh" && api(u32, "IsWindowEnabled", buttons[idAgentRestore]) != 0 {
			t.Fatal("DSH restore must stay disabled")
		}
	}
	if api(u32, "IsWindowEnabled", buttons[104]) == 0 {
		t.Fatal("copy button disabled after readiness")
	}
	selectAgent(0)
	if selectedModel != "gemini-helium" || api(u32, "IsWindowEnabled", buttons[idTestModel]) == 0 {
		t.Fatal("API model readiness")
	}
	// API continues independently of MCP.
	apiOnly := current
	apiOnly.mcp = false
	paint(apiOnly)
	if api(u32, "IsWindowEnabled", buttons[104]) != 0 || api(u32, "IsWindowEnabled", buttons[idTestModel]) == 0 {
		t.Fatal("API incorrectly depends on MCP")
	}
	apiOnly.mcp = true
	paint(apiOnly)
	// A periodic check must not disable controls or change text/scroll position.
	ready := current
	oldScroll := scrollY
	poll = refreshState{ticks: pollIntervalTicks - 1}
	// Clear any pending paint from the readiness transition.
	api(u32, "ValidateRect", window, 0)
	for _, h := range controls {
		api(u32, "ValidateRect", h, 0)
	}
	timerTick(window)
	if !poll.inFlight || busy || current != ready || scrollY != oldScroll || api(u32, "IsWindowEnabled", buttons[104]) == 0 {
		t.Fatal("background poll altered ready view")
	}
	select {
	case got := <-tasks:
		if got != refresh {
			t.Fatal("unexpected background task", got)
		}
	default:
		t.Fatal("missing refresh task")
	}
	// Unchanged result is a no-op, including control text/state and update region.
	results <- ready
	timerTick(window)
	if busy || poll.inFlight || current != ready || scrollY != oldScroll {
		t.Fatal("unchanged result altered ready view")
	}
	if text(statusLabel, ready.status) || enable(buttons[104], true) {
		t.Fatal("unchanged control updated")
	}
	if api(u32, "GetUpdateRect", window, 0, 0) != 0 {
		t.Fatal("unchanged poll invalidated parent")
	}
	for id, h := range controls {
		if api(u32, "GetUpdateRect", h, 0, 0) != 0 {
			t.Fatalf("unchanged poll invalidated control %d", id)
		}
	}
	// A user action queued behind the poll wins over the stale poll result.
	poll.ticks = pollIntervalTicks - 1
	timerTick(window)
	select {
	case got := <-tasks:
		if got != refresh {
			t.Fatal("unexpected second task", got)
		}
	default:
		t.Fatal("missing second poll")
	}
	dispatch(stop)
	select {
	case got := <-tasks:
		if got != stop || !busy {
			t.Fatal("manual stop was not queued")
		}
	default:
		t.Fatal("missing manual stop")
	}
	results <- ready
	timerTick(window)
	if !busy || current.key != "" || api(u32, "IsWindowEnabled", buttons[104]) != 0 {
		t.Fatal("stale poll re-enabled copy")
	}
	results <- view{status: "服务已停止"}
	timerTick(window)
	if busy || current.online {
		t.Fatal("manual stop result ignored")
	}
	paint(ready)
	api(u32, "SetWindowPos", window, 0, 0, 0, scaled(760, dpi), scaled(480, dpi), 0x16)
	relayout()
	scrollTo(fullHeight)
	if scrollY != maxScroll(viewportHeight) || scrollY == 0 {
		t.Fatalf("scroll %d, viewport %d", scrollY, viewportHeight)
	}
	ensureVisible(loginBtn)
	for _, p := range slots {
		if controls[p.id] == loginBtn && (p.rect.y < scrollY || p.rect.y+p.rect.h > scrollY+viewportHeight) {
			t.Fatal("focus scroll failed")
		}
	}
	for _, p := range slots {
		var r rect
		h := controls[p.id]
		if api(u32, "GetWindowRect", h, unsafe.Pointer(&r)) == 0 {
			t.Fatalf("invalid control %d", p.id)
		}
		api(u32, "MapWindowPoints", 0, window, unsafe.Pointer(&r), 2)
		want := p.rect
		if int(r.L) != scaled(want.x, dpi) || int(r.T) != scaled(want.y-scrollY, dpi) || int(r.R-r.L) != scaled(want.w, dpi) || int(r.B-r.T) != scaled(want.h, dpi) {
			t.Fatalf("control %d rectangle %+v, want %+v", p.id, r, want)
		}
	}
	api(u32, "ValidateRect", window, 0)
	for _, h := range controls {
		api(u32, "ValidateRect", h, 0)
	}
	relayout()
	if api(u32, "GetUpdateRect", window, 0, 0) != 0 {
		t.Fatal("same layout invalidated parent")
	}
	for id, h := range controls {
		if api(u32, "GetUpdateRect", h, 0, 0) != 0 {
			t.Fatalf("same layout invalidated control %d", id)
		}
	}
	updateTheme()
	paint(view{})
	if api(u32, "IsWindowEnabled", buttons[104]) != 0 {
		t.Fatal("offline copy enabled")
	}
	for i := range agentProfiles {
		selectAgent(i)
		if api(u32, "IsWindowEnabled", buttons[idAgentCopy]) != 0 {
			t.Fatal("offline agent copy enabled")
		}
	}
}
