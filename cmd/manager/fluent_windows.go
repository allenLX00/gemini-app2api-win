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
var appliedTheme string
var slots []placement
var panels []bounds
var layoutActive, layoutValid bool
var lastLayout struct{ w, h, scroll, dpi int }
var placed = map[int]bounds{}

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
	if appearance.dark(darkMode()) {
		return palette{bg: rgb(32, 32, 32), card: rgb(43, 43, 43), fg: rgb(250, 250, 250), muted: rgb(195, 195, 195), border: rgb(85, 85, 85), button: rgb(55, 55, 55), pressed: rgb(74, 74, 74), disabled: rgb(145, 145, 145), accent: rgb(96, 205, 255), accentText: rgb(0, 0, 0), ok: rgb(108, 203, 135), dark: true}
	}
	return palette{bg: rgb(243, 243, 243), card: rgb(255, 255, 255), fg: rgb(26, 26, 26), muted: rgb(80, 80, 80), border: rgb(219, 219, 219), button: rgb(251, 251, 251), pressed: rgb(229, 229, 229), disabled: rgb(115, 115, 115), accent: rgb(0, 95, 184), accentText: rgb(255, 255, 255), ok: rgb(15, 110, 57)}
}
func setDwm(attr int, v uint32) {
	api(dwm, "DwmSetWindowAttribute", window, attr, unsafe.Pointer(&v), 4)
}
func updateTheme() {
	next := getPalette()
	if next == skin && appliedTheme == appearance.Theme && brushes[0] != 0 && brushes[1] != 0 {
		return
	}
	skin = next
	appliedTheme = appearance.Theme
	dark := uint32(0)
	if skin.dark {
		dark = 1
	}
	setDwm(20, dark)
	// Explicit caption colors make manual overrides independent of system mode.
	caption, captionText := uint32(0xffffffff), uint32(0xffffffff)
	if !skin.high && appearance.Theme != "system" {
		caption, captionText = skin.bg, skin.fg
	}
	setDwm(35, caption)
	setDwm(36, captionText)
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
		api(u32, "SendMessageW", controls[p.id], 0x30, fonts[p.font], 0)
	}
	for _, f := range old {
		if f != 0 && f != api(gdi, "GetStockObject", 17) {
			api(gdi, "DeleteObject", f)
		}
	}
}
func releaseUI() {
	uiReady = false
	layoutValid = false
	clear(placed)
	clear(renderedText)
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
	labels := map[int]string{idTitle: "Gemini MCP Manager", idSubtitle: "本地 Agent 接入中心", idService: "服务与 Google 账号", idStatus: "正在启动内置服务…", idDetail: "首次运行需要 Google 授权。", idConnect: "连接其他 Agent", idHint: "已有主模型的 Agent 可通过 MCP 调用 Gemini。", idAddress: origin + "/mcp", idMore: "其他接入方式", idFeedback: "登录后将自动检测并启用复制按钮。", idFooter: "仅限本机使用 · 最小化继续运行；关闭窗口将停止服务。"}
	actions := map[int]string{101: "Google 登录 / 账号管理 ▾", 103: "检测连接", 108: "启动/重启", 109: "停止服务", 104: "复制完整 MCP 配置", 105: "复制地址", 106: "复制密钥", 107: "复制 stdio 配置", 111: "复制 Codex TOML", 110: "复制主模型 API 配置"}
	labels[idConnect] = "MCP 工具接入"
	labels[idAPI] = "主模型 API 接入"
	labels[idAPIAddress] = origin + "/v1"
	labels[idModelResult] = "尚未测试真实模型（手动测试会消耗额度）。"
	actions[idModelSelect] = "选择模型 ▾"
	actions[idTestModel] = "测试模型"
	actions[idOpenCodeAPI] = "OpenCode API"
	labels[idAgents] = "Agent 接入管理"
	labels[idAgentHint] = "选择客户端，仅显示当前客户端的操作。"
	labels[idAgentState] = "尚未检查"
	actions[idAgentSelect] = agentProfiles[0].name + "  ▾"
	actions[idAgentCopy] = "复制配置"
	actions[idAgentInstall] = "一键接入"
	actions[idAgentRestore] = "恢复"
	labels[idNetworkTitle] = "网络与代理设置"
	labels[idNetworkAddress] = networkDraft.Address
	if labels[idNetworkAddress] == "" {
		labels[idNetworkAddress] = "http://127.0.0.1:7890"
	}
	labels[idNetworkNotice] = networkNotice
	actions[idNetworkMode] = "直接连接 ▾"
	actions[idNetworkProbe] = "网络诊断"
	actions[idOAuthLog] = "OAuth 记录"
	actions[idNetworkApply] = "保存并应用"
	actions[idTheme] = themeButtonText()
	actions[idAddon] = "Antigravity 主模型扩展 ▾"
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
		} else if p.id == idNetworkAddress {
			class = "EDIT"
			style = 0x10000 | 0x80
			ex = 0x200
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
		renderedText[h] = s
		if p.id == idNetworkAddress {
			api(u32, "SendMessageW", h, 0xC5, 512, 0)
		}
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

// Layout/theme changes invalidate once, without synchronous drawing. The
// parent and owner-drawn buttons paint their complete surface in memory.
// Native STATIC/EDIT need background erasure after a no-redraw move.
func redraw() {
	if !uiReady {
		return
	}
	api(u32, "RedrawWindow", window, 0, 0, 0x0001|0x0040|0x0020) // INVALIDATE | NOCHILDREN | NOERASE
	for id, h := range controls {
		erase := 1
		if buttons[id] != 0 {
			erase = 0
		}
		api(u32, "InvalidateRect", h, 0, erase)
	}
}
func invalidate(h uintptr) {
	if h != 0 {
		api(u32, "InvalidateRect", h, 0, 0)
	}
}
func clientSize() (int, int) {
	var r rect
	api(u32, "GetClientRect", window, unsafe.Pointer(&r))
	return int(r.R) * 96 / dpi, int(r.B) * 96 / dpi
}
func relayout() {
	if !uiReady || layoutActive {
		return
	}
	w, h := clientSize()
	if h <= 0 || w <= 0 {
		return
	}
	// SetScrollInfo may synchronously generate WM_SIZE. Guard reentry.
	layoutActive = true
	defer func() { layoutActive = false }()
	scrollY = clampScroll(scrollY, h)
	if layoutValid && lastLayout.w == w && lastLayout.h == h && lastLayout.scroll == scrollY && lastLayout.dpi == dpi {
		return
	}
	si := scrollInfo{Size: uint32(unsafe.Sizeof(scrollInfo{})), Mask: 0x17, Max: fullHeight - 1, Page: uint32(h), Pos: int32(scrollY)}
	api(u32, "SetScrollInfo", window, 1, unsafe.Pointer(&si), 1)
	// Scrollbar visibility can change the client width.
	w, h = clientSize()
	if w <= 0 || h <= 0 {
		return
	}
	viewportHeight = h
	scrollY = clampScroll(scrollY, h)
	slots, panels = layout(w)
	type move struct {
		id int
		r  bounds
	}
	var moves []move
	for _, p := range slots {
		r := p.rect
		r = bounds{scaled(r.x, dpi), scaled(r.y-scrollY, dpi), scaled(r.w, dpi), scaled(r.h, dpi)}
		if prev, ok := placed[p.id]; !ok || prev != r {
			moves = append(moves, move{p.id, r})
		}
	}
	if len(moves) != 0 {
		// Apply changed geometry as one batch, preserving z-order and focus.
		// SWP_NOREDRAW is paired with redraw() below even on fallback.
		hdwp := api(u32, "BeginDeferWindowPos", len(moves))
		for _, m := range moves {
			if hdwp == 0 {
				break
			}
			r := m.r
			hdwp = api(u32, "DeferWindowPos", hdwp, controls[m.id], 0, r.x, r.y, r.w, r.h, 0x0004|0x0010|0x0008)
		}
		ok := hdwp != 0 && api(u32, "EndDeferWindowPos", hdwp) != 0
		for _, m := range moves {
			r := m.r
			if ok || api(u32, "MoveWindow", controls[m.id], r.x, r.y, r.w, r.h, 0) != 0 {
				placed[m.id] = r
			} else {
				delete(placed, m.id)
			}
		}
	}
	lastLayout.w, lastLayout.h, lastLayout.scroll, lastLayout.dpi = w, h, scrollY, dpi
	layoutValid = len(placed) == len(slots)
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

// Draw in memory and present once. If GDI allocation fails, fall back to
// direct drawing rather than leaving an empty surface. No DC or bitmap leaks.
func buffered(dc uintptr, r rect, draw func(uintptr)) {
	w, h := int(r.R-r.L), int(r.B-r.T)
	if w <= 0 || h <= 0 {
		return
	}
	mem := api(gdi, "CreateCompatibleDC", dc)
	if mem == 0 {
		draw(dc)
		return
	}
	defer api(gdi, "DeleteDC", mem)
	bmp := api(gdi, "CreateCompatibleBitmap", dc, w, h)
	if bmp == 0 {
		draw(dc)
		return
	}
	defer api(gdi, "DeleteObject", bmp)
	old := api(gdi, "SelectObject", mem, bmp)
	if old == 0 || old == ^uintptr(0) {
		draw(dc)
		return
	}
	defer api(gdi, "SelectObject", mem, old)
	if api(gdi, "SetViewportOrgEx", mem, -int(r.L), -int(r.T), 0) == 0 {
		draw(dc)
		return
	}
	draw(mem)
	if api(gdi, "BitBlt", dc, int(r.L), int(r.T), w, h, mem, int(r.L), int(r.T), 0x00CC0020) == 0 {
		draw(dc)
	}
}
func paintBackground(h uintptr) {
	var ps paintStruct
	dc := api(u32, "BeginPaint", h, unsafe.Pointer(&ps))
	if dc == 0 {
		return
	}
	defer api(u32, "EndPaint", h, unsafe.Pointer(&ps))
	// Buffer just the invalidated rectangle; the destination DC retains the
	// system's update-region and child-window clipping.
	buffered(dc, ps.Rect, func(target uintptr) {
		r := ps.Rect
		api(u32, "FillRect", target, unsafe.Pointer(&r), brushes[0])
		for _, p := range panels {
			r = rect{int32(scaled(p.x, dpi)), int32(scaled(p.y-scrollY, dpi)), int32(scaled(p.x+p.w, dpi)), int32(scaled(p.y+p.h-scrollY, dpi))}
			if r.R <= ps.Rect.L || r.L >= ps.Rect.R || r.B <= ps.Rect.T || r.T >= ps.Rect.B {
				continue
			}
			radius := scaled(8, dpi)
			if skin.high {
				radius = 0
			}
			round(target, r, skin.card, skin.border, radius)
		}
	})
}
func drawButton(l uintptr) {
	var d drawItem
	api(ntd, "RtlMoveMemory", unsafe.Pointer(&d), l, unsafe.Sizeof(d))
	if d.Kind != 4 {
		return
	}
	buffered(d.DC, d.Rect, func(dc uintptr) {
		d.DC = dc
		paintButton(d)
	})
}
func paintButton(d drawItem) {
	r := d.Rect
	api(u32, "FillRect", d.DC, unsafe.Pointer(&r), brushes[1])
	bg, fg, edge := skin.button, skin.fg, skin.border
	disabled := d.State&4 != 0
	selected := d.State&1 != 0
	primary := d.ID == idNetworkApply || d.ID == 104 || d.ID == idAgentInstall || (d.ID == 101 && current.online && current.key == "")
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
				if p.id == idStatus && current.mcp {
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
