//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

var dwm = syscall.NewLazyDLL("dwmapi.dll")
var adv = syscall.NewLazyDLL("advapi32.dll")
var ntd = syscall.NewLazyDLL("ntdll.dll")
var controls = map[int]uintptr{}
var fonts [4]uintptr
var brushes [2]uintptr
var dpi = 96
var scrollY, viewportHeight int
var uiReady bool
var skin palette
var slots []placement
var panels []bounds

type rect struct{ L, T, R, B int32 }
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Rect               rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type drawItem struct {
	Kind, ID, Item, Action, State uint32
	HWND, DC                      uintptr
	Rect                          rect
	Data                          uintptr
}
type scrollInfo struct {
	Size, Mask uint32
	Min, Max   int32
	Page       uint32
	Pos, Track int32
}
type highContrast struct {
	Size, Flags uint32
	Scheme      uintptr
}
type minMax struct{ Reserved, MaxSize, MaxPos, MinTrack, MaxTrack [2]int32 }
type palette struct {
	bg, card, fg, muted, border, button, pressed, disabled, accent, accentText, ok uint32
	dark, high                                                                     bool
}

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }
func sysColor(i int) uint32     { return uint32(api(u32, "GetSysColor", i)) }
func darkMode() bool {
	var value, size uint32
	size = 4
	r := api(adv, "RegGetValueW", uintptr(0xffffffff80000001), "Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize", "AppsUseLightTheme", 0x10, 0, unsafe.Pointer(&value), unsafe.Pointer(&size))
	return r == 0 && value == 0
}
func getPalette() palette {
	hc := highContrast{Size: uint32(unsafe.Sizeof(highContrast{}))}
	high := api(u32, "SystemParametersInfoW", 0x42, hc.Size, unsafe.Pointer(&hc), 0) != 0 && hc.Flags&1 != 0
	if high {
		return palette{bg: sysColor(5), card: sysColor(5), fg: sysColor(8), muted: sysColor(8), border: sysColor(8), button: sysColor(5), pressed: sysColor(5), disabled: sysColor(17), accent: sysColor(13), accentText: sysColor(14), ok: sysColor(8), high: true}
	}
	if darkMode() {
		return palette{bg: rgb(32, 32, 32), card: rgb(43, 43, 43), fg: rgb(250, 250, 250), muted: rgb(195, 195, 195), border: rgb(85, 85, 85), button: rgb(55, 55, 55), pressed: rgb(74, 74, 74), disabled: rgb(145, 145, 145), accent: rgb(96, 205, 255), accentText: rgb(0, 0, 0), ok: rgb(108, 203, 135), dark: true}
	}
	return palette{bg: rgb(243, 243, 243), card: rgb(255, 255, 255), fg: rgb(26, 26, 26), muted: rgb(80, 80, 80), border: rgb(219, 219, 219), button: rgb(251, 251, 251), pressed: rgb(229, 229, 229), disabled: rgb(115, 115, 115), accent: rgb(0, 95, 184), accentText: rgb(255, 255, 255), ok: rgb(15, 110, 57)}
}
func setDwm(attr int, v uint32) {
	api(dwm, "DwmSetWindowAttribute", window, attr, unsafe.Pointer(&v), 4)
}
func updateTheme() {
	skin = getPalette()
	dark := uint32(0)
	if skin.dark {
		dark = 1
	}
	setDwm(20, dark)
	corner := uint32(2)
	if skin.high {
		corner = 0
	}
	setDwm(33, corner)
	for i, c := range []uint32{skin.bg, skin.card} {
		if brushes[i] != 0 {
			api(gdi, "DeleteObject", brushes[i])
		}
		brushes[i] = api(gdi, "CreateSolidBrush", c)
	}
	redraw()
}
func remakeFonts() {
	old := fonts
	for i, size := range []int{14, 32, 20, 12} {
		weight := 400
		face := "Segoe UI Variable Text"
		if i == 1 {
			face = "Segoe UI Variable Display"
			weight = 600
		}
		if i == 2 {
			weight = 600
		}
		fonts[i] = api(gdi, "CreateFontW", -scaled(size, dpi), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, face)
		if fonts[i] == 0 {
			fonts[i] = api(gdi, "GetStockObject", 17)
		}
	}
	for _, p := range slots {
		api(u32, "SendMessageW", controls[p.id], 0x30, fonts[p.font], 1)
	}
	for _, f := range old {
		if f != 0 && f != api(gdi, "GetStockObject", 17) {
			api(gdi, "DeleteObject", f)
		}
	}
}
func releaseUI() {
	uiReady = false
	for _, f := range fonts {
		if f != 0 && f != api(gdi, "GetStockObject", 17) {
			api(gdi, "DeleteObject", f)
		}
	}
	for _, b := range brushes {
		if b != 0 {
			api(gdi, "DeleteObject", b)
		}
	}
}
func initUI() bool {
	d := api(u32, "GetDpiForWindow", window)
	if d != 0 {
		dpi = int(d)
	}
	// Native BUTTON and read-only EDIT preserve MSAA roles, focus and keyboard input.
	labels := map[int]string{idTitle: "Gemini MCP Manager", idSubtitle: "本地 Agent 接入中心", idService: "服务与 Google 账号", idStatus: "正在启动内置服务…", idDetail: "首次运行需要 Google 授权。", idConnect: "连接其他 Agent", idHint: "复制完整配置（包含地址和认证密钥）。", idAddress: origin + "/mcp", idMore: "其他接入方式", idFeedback: "登录后将自动检测并启用复制按钮。", idFooter: "仅限本机使用 · 最小化继续运行；关闭窗口将停止服务。"}
	actions := map[int]string{101: "Google 登录 / 账号管理", 103: "检测连接", 108: "启动/重启", 109: "停止服务", 104: "复制完整 MCP 配置", 105: "复制地址", 106: "复制密钥", 107: "复制 stdio 配置", 111: "复制 Codex TOML", 110: "复制 OpenAI API 配置"}
	actions[idMore] = "选择 Agent / 一键接入 ↓"
	labels[idAgents] = "Agent 接入管理"
	labels[idAgentHint] = "复制专用配置，或关闭目标客户端后安全写入。恢复不覆盖后来改动。"
	for i, a := range agentProfiles {
		labels[agentID(i, 0)] = a.name + "  ·  " + a.transport
		labels[agentID(i, 1)] = "尚未检查"
		actions[agentID(i, 2)] = "复制配置"
		actions[agentID(i, 3)] = "一键接入"
		actions[agentID(i, 4)] = "恢复"
		if a.format == "dsh" {
			actions[agentID(i, 3)] = "接入说明"
		}
	}
	slots, panels = layout(760)
	for _, p := range slots {
		class := "STATIC"
		s := labels[p.id]
		style := uintptr(0)
		ex := uintptr(0)
		if v, ok := actions[p.id]; ok {
			class = "BUTTON"
			s = v
			style = 0x10000 | 0x0B
		} else if p.id == idAddress {
			class = "EDIT"
			style = 0x10000 | 0x800 | 0x80
			ex = 0x200
		}
		h := api(u32, "CreateWindowExW", ex, class, s, 0x50000000|style, 0, 0, 0, 0, window, p.id, 0, 0)
		if h == 0 {
			return false
		}
		controls[p.id] = h
		if class == "BUTTON" {
			buttons[p.id] = h
		}
	}
	statusLabel = controls[idStatus]
	detailLabel = controls[idDetail]
	feedback = controls[idFeedback]
	loginBtn = buttons[101]
	uiReady = true
	updateTheme()
	remakeFonts()
	relayout()
	return true
}
func redraw() {
	if uiReady {
		api(u32, "RedrawWindow", window, 0, 0, 0x0001|0x0080)
	}
}
func clientSize() (int, int) {
	var r rect
	api(u32, "GetClientRect", window, unsafe.Pointer(&r))
	return int(r.R) * 96 / dpi, int(r.B) * 96 / dpi
}
func relayout() {
	if !uiReady {
		return
	}
	w, h := clientSize()
	if h <= 0 {
		return
	}
	viewportHeight = h
	scrollY = clampScroll(scrollY, h)
	slots, panels = layout(w)
	si := scrollInfo{Size: uint32(unsafe.Sizeof(scrollInfo{})), Mask: 0x17, Max: fullHeight - 1, Page: uint32(h), Pos: int32(scrollY)}
	api(u32, "SetScrollInfo", window, 1, unsafe.Pointer(&si), 1)
	// Showing/hiding the scrollbar can change the client width.
	w, _ = clientSize()
	slots, panels = layout(w)
	for _, p := range slots {
		r := p.rect
		api(u32, "MoveWindow", controls[p.id], scaled(r.x, dpi), scaled(r.y-scrollY, dpi), scaled(r.w, dpi), scaled(r.h, dpi), 1)
	}
	redraw()
}
func scrollTo(y int) {
	v := clampScroll(y, viewportHeight)
	if v != scrollY {
		scrollY = v
		relayout()
	}
}
func ensureVisible(h uintptr) {
	for _, p := range slots {
		if controls[p.id] == h {
			r := p.rect
			if r.y < scrollY {
				scrollTo(r.y - 8)
			} else if r.y+r.h > scrollY+viewportHeight {
				scrollTo(r.y + r.h - viewportHeight + 8)
			}
			return
		}
	}
}
func keyboard(m msg) bool {
	if m.Message != 0x100 {
		return false
	}
	focus := api(u32, "GetFocus")
	if focus == 0 {
		return false
	}
	if m.Wparam == 9 {
		prev := api(u32, "GetKeyState", 16)&0x8000 != 0
		var b uintptr
		if prev {
			b = 1
		}
		if focus == window {
			focus = 0
		}
		next := api(u32, "GetNextDlgTabItem", window, focus, b)
		if next != 0 {
			api(u32, "SetFocus", next)
			ensureVisible(next)
		}
		return true
	}
	if m.Wparam == 13 {
		for _, h := range buttons {
			if h == focus && api(u32, "IsWindowEnabled", h) != 0 {
				api(u32, "SendMessageW", h, 0xF5, 0, 0)
				return true
			}
		}
	}
	return false
}
func round(dc uintptr, r rect, fill, border uint32, radius int) {
	b := api(gdi, "CreateSolidBrush", fill)
	p := api(gdi, "CreatePen", 0, 1, border)
	ob := api(gdi, "SelectObject", dc, b)
	op := api(gdi, "SelectObject", dc, p)
	if radius == 0 {
		api(gdi, "Rectangle", dc, int(r.L), int(r.T), int(r.R), int(r.B))
	} else {
		api(gdi, "RoundRect", dc, int(r.L), int(r.T), int(r.R), int(r.B), radius, radius)
	}
	api(gdi, "SelectObject", dc, ob)
	api(gdi, "SelectObject", dc, op)
	api(gdi, "DeleteObject", b)
	api(gdi, "DeleteObject", p)
}
func paintBackground(h uintptr) {
	var ps paintStruct
	dc := api(u32, "BeginPaint", h, unsafe.Pointer(&ps))
	if dc == 0 {
		return
	}
	defer api(u32, "EndPaint", h, unsafe.Pointer(&ps))
	var r rect
	api(u32, "GetClientRect", h, unsafe.Pointer(&r))
	api(u32, "FillRect", dc, unsafe.Pointer(&r), brushes[0])
	for _, p := range panels {
		r = rect{int32(scaled(p.x, dpi)), int32(scaled(p.y-scrollY, dpi)), int32(scaled(p.x+p.w, dpi)), int32(scaled(p.y+p.h-scrollY, dpi))}
		radius := scaled(8, dpi)
		if skin.high {
			radius = 0
		}
		round(dc, r, skin.card, skin.border, radius)
	}
}
func drawButton(l uintptr) {
	var d drawItem
	api(ntd, "RtlMoveMemory", unsafe.Pointer(&d), l, unsafe.Sizeof(d))
	if d.Kind != 4 {
		return
	}
	r := d.Rect
	api(u32, "FillRect", d.DC, unsafe.Pointer(&r), brushes[1])
	bg, fg, edge := skin.button, skin.fg, skin.border
	disabled := d.State&4 != 0
	selected := d.State&1 != 0
	primary := d.ID == 104 || (d.ID == 101 && current.online && current.key == "")
	if primary && !disabled {
		bg, fg, edge = skin.accent, skin.accentText, skin.accent
	}
	if disabled {
		bg, fg = skin.card, skin.disabled
	} else if selected {
		if !primary {
			bg = skin.pressed
		} else {
			edge = fg
		}
	}
	radius := scaled(6, dpi)
	if skin.high {
		radius = 0
	}
	round(d.DC, r, bg, edge, radius)
	var buf [256]uint16
	n := api(u32, "GetWindowTextW", d.HWND, unsafe.Pointer(&buf[0]), len(buf))
	api(gdi, "SetBkMode", d.DC, 1)
	api(gdi, "SetTextColor", d.DC, fg)
	old := api(gdi, "SelectObject", d.DC, fonts[0])
	api(u32, "DrawTextW", d.DC, unsafe.Pointer(&buf[0]), n, unsafe.Pointer(&r), 0x01|0x04|0x20|0x800|0x8000)
	api(gdi, "SelectObject", d.DC, old)
	if d.State&0x10 != 0 {
		f := r
		pad := int32(scaled(4, dpi))
		f.L += pad
		f.R -= pad
		f.T += pad
		f.B -= pad
		api(u32, "DrawFocusRect", d.DC, unsafe.Pointer(&f))
	}
	runtime.KeepAlive(buf)
}
func uiMessage(h uintptr, m uint32, w, l uintptr) (uintptr, bool) {
	if !uiReady {
		return 0, false
	}
	switch m {
	case 0x000F:
		paintBackground(h)
		return 0, true
	case 0x0014:
		return 1, true
	case 0x0005:
		relayout()
		return 0, true
	case 0x0024:
		var mm minMax
		api(ntd, "RtlMoveMemory", unsafe.Pointer(&mm), l, unsafe.Sizeof(mm))
		mm.MinTrack = [2]int32{int32(scaled(minWidth+48, dpi)), int32(scaled(340, dpi))}
		api(ntd, "RtlMoveMemory", l, unsafe.Pointer(&mm), unsafe.Sizeof(mm))
		return 0, true
	case 0x02E0:
		dpi = int(w & 0xffff)
		if dpi == 0 {
			dpi = 96
		}
		var r rect
		api(ntd, "RtlMoveMemory", unsafe.Pointer(&r), l, unsafe.Sizeof(r))
		remakeFonts()
		api(u32, "SetWindowPos", h, 0, int(r.L), int(r.T), int(r.R-r.L), int(r.B-r.T), 0x14)
		relayout()
		return 0, true
	case 0x001A, 0x031A, 0x0015:
		updateTheme()
		return 0, false
	case 0x002B:
		drawButton(l)
		return 1, true
	case 0x0138, 0x0133:
		dc := w
		idx := 0
		fg := skin.fg
		for _, p := range slots {
			if controls[p.id] == l {
				if p.card {
					idx = 1
				}
				if p.font == 3 {
					fg = skin.muted
				}
				if p.id == idStatus && current.key != "" && !busy {
					fg = skin.ok
				}
				break
			}
		}
		api(gdi, "SetTextColor", dc, fg)
		bg := skin.bg
		if idx == 1 {
			bg = skin.card
		}
		api(gdi, "SetBkColor", dc, bg)
		return brushes[idx], true
	case 0x0115:
		switch w & 0xffff {
		case 0:
			scrollTo(scrollY - 32)
		case 1:
			scrollTo(scrollY + 32)
		case 2:
			scrollTo(scrollY - viewportHeight)
		case 3:
			scrollTo(scrollY + viewportHeight)
		case 4, 5:
			si := scrollInfo{Size: uint32(unsafe.Sizeof(scrollInfo{})), Mask: 0x10}
			api(u32, "GetScrollInfo", h, 1, unsafe.Pointer(&si))
			scrollTo(int(si.Track))
		case 6:
			scrollTo(0)
		case 7:
			scrollTo(fullHeight)
		}
		return 0, true
	case 0x020A:
		scrollTo(scrollY - int(int16(w>>16))*48/120)
		return 0, true
	}
	return 0, false
}
