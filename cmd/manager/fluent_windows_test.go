//go:build windows

package main

import (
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
	if err := createMainWindow(); err != nil {
		t.Fatal(err)
	}
	defer func() { api(u32, "DestroyWindow", window); releaseUI() }()
	if len(buttons) != 11+3*len(agentProfiles) || len(controls) != 23+5*len(agentProfiles) {
		t.Fatalf("controls %d, buttons %d", len(controls), len(buttons))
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
	paint(view{status: "等待 Google 账号就绪", online: true})
	if api(u32, "IsWindowEnabled", buttons[104]) != 0 || api(u32, "IsWindowEnabled", loginBtn) == 0 {
		t.Fatal("pre-login button state")
	}
	paint(view{status: "MCP 已就绪", online: true, key: "mock-only"})
	for i, a := range agentProfiles {
		if api(u32, "IsWindowEnabled", buttons[agentID(i, 2)]) == 0 {
			t.Fatal("agent copy disabled", a.name)
		}
		if a.format == "dsh" && api(u32, "IsWindowEnabled", buttons[agentID(i, 4)]) != 0 {
			t.Fatal("DSH restore must stay disabled")
		}
	}
	if api(u32, "IsWindowEnabled", buttons[104]) == 0 {
		t.Fatal("copy button disabled after readiness")
	}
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
	updateTheme()
	paint(view{})
	if api(u32, "IsWindowEnabled", buttons[104]) != 0 {
		t.Fatal("offline copy enabled")
	}
	for i := range agentProfiles {
		if api(u32, "IsWindowEnabled", buttons[agentID(i, 2)]) != 0 {
			t.Fatal("offline agent copy enabled")
		}
	}
}
