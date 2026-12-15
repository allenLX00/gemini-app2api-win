//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var u32 = syscall.NewLazyDLL("user32.dll")
var k32 = syscall.NewLazyDLL("kernel32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")

// Keep UTF-16 buffers and typed pointers live for the complete Win32 call.
func api(d *syscall.LazyDLL, n string, args ...any) uintptr {
	a := make([]uintptr, len(args))
	buffers := make([][]uint16, 0, len(args))
	for i, x := range args {
		switch v := x.(type) {
		case int:
			a[i] = uintptr(v)
		case uintptr:
			a[i] = v
		case uint32:
			a[i] = uintptr(v)
		case string:
			b, e := syscall.UTF16FromString(v)
			if e != nil {
				return 0
			}
			buffers = append(buffers, b)
			a[i] = uintptr(unsafe.Pointer(&b[0]))
		case unsafe.Pointer:
			a[i] = uintptr(v)
		default:
			panic("unsupported Win32 argument")
		}
	}
	r, _, _ := d.NewProc(n).Call(a...)
	runtime.KeepAlive(buffers)
	runtime.KeepAlive(args)
	return r
}
func ptr(s string) string { return s }

// Win32 STATIC/EDIT controls repaint on WM_SETTEXT even when the string is unchanged.
// Only write actual changes. All accesses occur on the window thread.
var renderedText = map[uintptr]string{}

func text(h uintptr, s string) bool {
	if h == 0 {
		return false
	}
	if old, ok := renderedText[h]; ok && old == s {
		return false
	}
	if api(u32, "SetWindowTextW", h, ptr(s)) == 0 {
		return false
	}
	renderedText[h] = s
	return true
}
func message(s string) { api(u32, "MessageBoxW", window, ptr(s), ptr("Gemini MCP Manager"), 0x40) }
func open(s string) {
	if api(shell, "ShellExecuteW", window, ptr("open"), ptr(s), 0, 0, 1) <= 32 {
		message("无法打开浏览器或目录。")
	}
}
func clipboard(s string) bool {
	v, e := syscall.UTF16FromString(s)
	if e != nil {
		return false
	}
	if api(u32, "OpenClipboard", window) == 0 {
		return false
	}
	defer api(u32, "CloseClipboard")
	if api(u32, "EmptyClipboard") == 0 {
		return false
	}
	h := api(k32, "GlobalAlloc", 2, uintptr(len(v)*2))
	if h == 0 {
		return false
	}
	p := api(k32, "GlobalLock", h)
	if p == 0 {
		api(k32, "GlobalFree", h)
		return false
	}
	api(syscall.NewLazyDLL("ntdll.dll"), "RtlMoveMemory", p, unsafe.Pointer(&v[0]), uintptr(len(v)*2))
	api(k32, "GlobalUnlock", h)
	if api(u32, "SetClipboardData", 13, h) == 0 {
		api(k32, "GlobalFree", h)
		return false
	}
	return true
}

type wndclass struct {
	Style                                           uint32
	Proc                                            uintptr
	ClsExtra, WndExtra                              int32
	Instance, Icon, Cursor, Background, Menu, Class uintptr
}
type msg struct {
	Hwnd           uintptr
	Message        uint32
	Wparam, Lparam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}
type view struct {
	status, detail, key, models, oauth string
	online, mcp                        bool
}
type task int

const (
	start task = iota
	refresh
	stop
	restart
	testModel
	quit
)

var window, statusLabel, detailLabel, feedback, loginBtn uintptr
var buttons = map[int]uintptr{}
var tasks = make(chan task, 1)
var results = make(chan view, 1)
var current view
var busy, closing bool
var poll refreshState
var root, data string
var selectedModel string
var modelResult = "尚未测试真实模型（手动测试会消耗额度）。"

type modelRequest struct {
	model string
	ctx   context.Context
}

var modelRequests = make(chan modelRequest, 1)
var cancelModel context.CancelFunc

type modelOutcome struct{ model, key, text string }

var modelResults = make(chan modelOutcome, 1)

func enable(h uintptr, on bool) bool {
	if h == 0 || (api(u32, "IsWindowEnabled", h) != 0) == on {
		return false
	}
	var v uintptr
	if on {
		v = 1
	}
	api(u32, "EnableWindow", h, v)
	return true
}
func paint(v view) {
	old := current
	current = v
	text(statusLabel, v.status)
	text(detailLabel, v.detail)
	if old.mcp != v.mcp {
		invalidate(statusLabel)
	}
	if (old.online && old.key == "") != (v.online && v.key == "") {
		invalidate(loginBtn)
	}
	if !busy && (old.key != v.key || old.models != v.models) {
		selectedModel = chooseModel(v.models, selectedModel)
		modelResult = "尚未测试真实模型（手动测试会消耗额度）。"
	}
	if old.mcp != v.mcp {
		if v.mcp {
			text(feedback, "可复制 MCP 配置，或在下方选择 Agent。")
		} else {
			text(feedback, "MCP 尚未就绪；API 状态见下方。")
		}
	}
	enable(loginBtn, v.online && !busy && !closing)
	for _, id := range []int{104, 105, 107, 111} {
		enable(buttons[id], v.online && v.mcp && v.key != "" && !busy && !closing)
	}
	enable(buttons[106], v.online && v.key != "" && !busy && !closing)
	enable(buttons[103], v.online && !busy && !closing)
	enable(buttons[108], !busy && !closing)
	enable(buttons[109], v.online && !busy && !closing)
	updateModelPanel()
	updateAgentRows()
	enable(buttons[idAddon], !busy && !closing && !addonBusy)
	updateNetworkPanel()
}
func updateModelPanel() {
	title := "选择模型 ▾"
	if selectedModel != "" {
		title = selectedModel + "  ▾"
	}
	text(buttons[idModelSelect], title)
	text(controls[idModelResult], modelResult)
	ready := current.online && current.key != "" && selectedModel != "" && current.models != "" && !busy && !closing
	for _, id := range []int{idModelSelect, idTestModel, 110, idOpenCodeAPI} {
		enable(buttons[id], ready)
	}
}
func dispatch(t task) {
	if busy || closing {
		return
	}
	// The worker serializes tasks. A manual action can queue behind a poll;
	// the stale poll result is ignored while that action is pending.
	busy = true
	poll.ticks = 0
	if t == testModel {
		modelResult = "正在发送真实请求…（最多 90 秒）"
		ctx, cancel := context.WithCancel(context.Background())
		cancelModel = cancel
		modelRequests <- modelRequest{selectedModel, ctx}
		paint(current)
	} else {
		if t == stop || t == restart {
			selectedModel = ""
			modelResult = "尚未测试真实模型。"
		}
		// Keep the old inventory for a manual refresh, but disable controls.
		if t == refresh {
			paint(current)
		} else {
			paint(view{status: "正在处理，请稍候…", detail: current.detail, online: current.online})
		}
	}
	tasks <- t
}

// Automatic checks do not change the UI or disable its controls while in flight.
func timerTick(h uintptr) {
	finishAddon()
	finishNetworkProbe()
	select {
	case v := <-results:
		if closing {
			if v.status == "已退出" {
				api(u32, "DestroyWindow", h)
			}
			return
		}
		if !poll.finish(busy) {
			return
		}
		busy = false
		paint(v)
		select {
		case result := <-modelResults:
			if cancelModel != nil {
				cancelModel()
				cancelModel = nil
			}
			if result.model == selectedModel && result.key == current.key {
				modelResult = result.text
			} else {
				modelResult = "服务或模型已变化，请重新测试。"
			}
			updateModelPanel()
		default:
		}
		return
	default:
	}
	if poll.tick(current.online, busy, closing) {
		tasks <- refresh
	}

}
func copyText(s string) {
	if clipboard(s) {
		text(feedback, "已复制到剪贴板。配置含密钥，请勿公开分享。")
	} else {
		text(feedback, "复制失败，请重试。")
	}
}
func work() {
	var c *child
	g := newGateway(origin)
	var key string
	var last view
	send := func(v view) { last = v; results <- v }
	for t := range tasks {
		if t == testModel {
			req := <-modelRequests
			model := req.model
			began := time.Now()
			var response string
			var err error
			if !c.alive() || last.key == "" || chooseModel(last.models, model) != model {
				err = fmt.Errorf("服务或模型列表已变化，请重新检测")
			} else {
				response, err = g.testModel(req.ctx, last.key, model)
			}
			result := "测试成功 · " + fmt.Sprintf("%.1f 秒 · ", time.Since(began).Seconds()) + response
			if err != nil {
				result = "测试失败 · " + err.Error()
			}
			modelResults <- modelOutcome{model, last.key, result}
			results <- last
			continue
		}
		if t == quit {
			c.stop()
			send(view{status: "已退出"})
			return
		}
		if t == stop || t == restart {
			c.stop()
			c = nil
			key = ""
		}
		if t == stop {
			send(view{status: "服务已停止", detail: "点击“启动 / 重启”恢复。"})
			continue
		}
		if t == start || t == restart {
			var e error
			c, e = startChild(root, data)
			if e != nil {
				send(view{status: "启动失败", detail: e.Error()})
				continue
			}
			g = newGateway(origin)
		}
		if !c.alive() {
			send(view{status: "服务未运行", detail: "请点击“启动 / 重启”。"})
			continue
		}
		v := view{status: "服务已启动", online: true, oauth: c.oauthStatus()}
		if e := g.session(); e != nil {
			v.detail = "管理接口检查失败：" + e.Error()
			send(v)
			continue
		}
		o, e := g.overview()
		if e != nil {
			v.detail = "状态检查失败：" + e.Error()
			send(v)
			continue
		}
		v.detail = fmt.Sprintf("已登记账号：%d 个。额度及单账号测试请打开账号管理。", len(o.Accounts))
		if !o.Ready {
			v.status = "等待 Google 账号就绪"
			v.detail += "\r\n请检查授权、服务条款及账号额度。"
			send(v)
			continue
		}
		if key == "" {
			key, e = g.key()
		}
		if e != nil {
			v.detail += "\r\n密钥读取失败：" + e.Error()
			send(v)
			continue
		}
		ids, modelErr := g.models(key)
		if modelErr == nil {
			v.models = strings.Join(ids, "\n")
			v.key = key
		} else {
			v.detail += "\r\nAPI 列表失败：" + modelErr.Error()
		}
		if o.Settings.MCPEnabled != nil && !*o.Settings.MCPEnabled {
			v.status = "服务已启动 · MCP 已关闭"
		} else {
			names, err := g.tools(key)
			if err == nil {
				v.mcp = true
				v.key = key
				v.status = "MCP 已就绪 · 协议测试通过"
				v.detail += "\r\n工具：" + strings.Join(names, "、")
			} else {
				v.detail += "\r\nMCP 自检失败：" + err.Error()
			}
		}
		if v.key == "" {
			key = ""
		}
		send(v)
	}
}
func wndproc(h uintptr, m uint32, w, l uintptr) uintptr {
	if r, handled := uiMessage(h, m, w, l); handled {
		return r
	}
	switch m {
	case 0x111:
		if closing {
			return 0
		}
		if w>>16 != 0 || l == 0 || api(u32, "IsWindowEnabled", l) == 0 {
			return 0
		}
		id := int(w & 0xffff)
		if id == idTheme {
			appearanceMenu()
			return 0
		}
		if busy {
			return 0
		}
		switch id {
		case idNetworkMode:
			selectNetworkMode()
		case idNetworkProbe:
			networkAction(false)
		case idNetworkApply:
			networkAction(true)
		case idOAuthLog:
			showOAuthLog()
		case idAddon:
			addonMenu()
		case idAgentSelect:
			selectAgentMenu()
		case idAgentCopy:
			agentAction(selectedAgent, 2)
		case idAgentInstall:
			agentAction(selectedAgent, 3)
		case idAgentRestore:
			agentAction(selectedAgent, 4)
		case idModelSelect:
			if current.models != "" {
				ids := strings.Split(current.models, "\n")
				selected := -1
				for i, id := range ids {
					if id == selectedModel {
						selected = i
					}
				}
				n := chooseMenu(buttons[idModelSelect], ids, selected)
				if n >= 0 && !busy && !closing && chooseModel(current.models, ids[n]) == ids[n] && ids[n] != selectedModel {
					selectedModel = ids[n]
					modelResult = "尚未测试此模型。"
					updateModelPanel()
				}
			}
		case idTestModel:
			if selectedModel != "" && current.key != "" {
				dispatch(testModel)
			}
		case idOpenCodeAPI:
			if selectedModel != "" && current.key != "" {
				if clipboard(openCodeAPIConfig(selectedModel)) {
					message("OpenCode V2 provider 配置已复制。手动合并 providers，然后在 OpenCode /connect 中填写 Manager 密钥。不要覆盖已有设置。")
				}
			}
		case 101:
			if current.online {
				loginMenu()
			}
		case 103:
			dispatch(refresh)
		case 104:
			if current.mcp && current.key != "" {
				copyText(httpConfig(origin, current.key))
			}
		case 105:
			if current.key != "" {
				copyText(origin + "/mcp")
			}
		case 106:
			if current.key != "" {
				copyText(current.key)
			}
		case 107:
			if current.mcp && current.key != "" {
				copyText(stdioConfig(origin, current.key, filepath.Join(root, "gemini-mcp-bridge.exe")))
			}
		case 108:
			dispatch(restart)
		case 109:
			dispatch(stop)
		case 111:
			if current.mcp && current.key != "" {
				copyText(codexConfig(origin, current.key))
			}
		case 110:
			if current.key != "" {
				copyText(apiConfig(current.key, selectedModel))
			}
		}
		return 0
	case 0x113:
		timerTick(h)
		return 0
	case 0x10:
		if addonBusy {
			message("扩展操作正在运行，为保护安装文件，请在操作结束后退出。")
			return 0
		}
		if !closing {
			if api(u32, "MessageBoxW", h, ptr("关闭软件将停止 API 与 MCP 服务，其他 Agent 暂时无法调用。确定退出？"), ptr("退出确认"), 0x24) != 6 {
				return 0
			}
			closing = true
			if cancelModel != nil {
				cancelModel()
				cancelModel = nil
			}
			busy = true
			current.key = ""
			text(statusLabel, "正在关闭服务…")
			invalidate(statusLabel)
			for _, b := range buttons {
				enable(b, false)
			}
			enable(loginBtn, false)
			go func() { tasks <- quit }()
		}
		return 0
	case 2:
		api(u32, "PostQuitMessage", 0)
		return 0
	}
	return api(u32, "DefWindowProcW", h, uintptr(m), w, l)
}

func loginMenu() {
	switch chooseMenu(loginBtn, []string{"默认浏览器 / 账号管理", "Edge InPrivate / 账号管理"}, -1) {
	case 0:
		open(origin + "/admin/#accounts")
	case 1:
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if !filepath.IsAbs(base) {
				continue
			}
			exe := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
			if st, err := os.Stat(exe); err == nil && st.Mode().IsRegular() {
				cmd := exec.Command(exe, "--inprivate", origin+"/admin/#accounts")
				if err = cmd.Start(); err == nil {
					go func() { _ = cmd.Wait() }()
					return
				}
			}
		}
		message("未找到 Microsoft Edge。请手动在无痕窗口打开 " + origin + "/admin/#accounts，再点击 Google 登录。")
	}
}

func smoke(report string) int {
	tmp, e := os.MkdirTemp("", "gemini-manager-ci-")
	if e != nil {
		return 1
	}
	defer os.RemoveAll(tmp)
	c, e := startChild(root, filepath.Join(tmp, "state"))
	if e == nil {
		defer c.stop()
		g := newGateway(origin)
		e = g.session()
		if e == nil {
			_, e = g.overview()
		}
		var k string
		if e == nil {
			k, e = g.key()
		}
		if e == nil {
			var k2 string
			k2, e = g.key()
			if e == nil && k2 != k {
				e = fmt.Errorf("key not stable")
			}
		}
		if e == nil {
			_, e = g.tools(k)
		}
		if e == nil {
			_, e = g.models(k)
		}
	}
	if e != nil {
		_ = os.WriteFile(report, []byte("FAIL: "+e.Error()), 0600)
		return 1
	}
	if e = os.WriteFile(report, []byte("PASS: bundled Node gateway, admin session, key creation/reveal, MCP initialize/tools/list and API models (no Google account)\n"), 0600); e != nil {
		return 1
	}
	return 0
}
func main() {
	runtime.LockOSThread()
	api(u32, "SetProcessDpiAwarenessContext", ^uintptr(3)) // PER_MONITOR_AWARE_V2
	exe, e := os.Executable()
	if e != nil {
		message(e.Error())
		return
	}
	root = filepath.Dir(exe)
	if len(os.Args) == 3 && os.Args[1] == "--smoke-test" {
		os.Exit(smoke(os.Args[2]))
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		message("无法确定 Windows 用户数据目录。")
		return
	}
	data = filepath.Join(base, "GeminiMCPManager", "gateway-state")
	if e = os.MkdirAll(filepath.Dir(data), 0700); e != nil {
		message("无法创建数据目录：" + e.Error())
		return
	}
	// Single instance per Windows session; do not attach to unknown local gateways.
	name, _ := syscall.UTF16PtrFromString("Local\\GeminiMCPManager-v02")
	mutex, _, err := k32.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if mutex == 0 || err == syscall.Errno(183) {
		message("Gemini MCP Manager 已在运行。请切换到已有窗口。")
		return
	}
	defer api(k32, "CloseHandle", mutex)
	appearance, _ = loadAppearance(data)
	if s, err := loadNetwork(data); err == nil {
		networkDraft = s
		networkNotice = "已保存网络模式；本机 API/MCP 始终直连。"
	} else {
		networkNotice = "网络配置无效，请重新选择并保存。"
	}
	if e := createMainWindow(); e != nil {
		message(e.Error())
		return
	}
	defer releaseUI()
	busy = true
	paint(view{status: "正在启动内置服务…", detail: "首次运行需要 Google 授权。"})
	go work()
	tasks <- start
	api(u32, "SetTimer", window, 1, 250, 0)
	api(u32, "ShowWindow", window, 5)
	api(u32, "UpdateWindow", window)
	var m msg
	for {
		r := int32(api(u32, "GetMessageW", unsafe.Pointer(&m), 0, 0, 0))
		if r <= 0 {
			break
		}
		if keyboard(m) {
			continue
		}
		api(u32, "TranslateMessage", unsafe.Pointer(&m))
		api(u32, "DispatchMessageW", unsafe.Pointer(&m))
	}
	time.Sleep(10 * time.Millisecond)
}

func createMainWindow() error {
	instance := api(k32, "GetModuleHandleW", 0)
	class, _ := syscall.UTF16PtrFromString("GeminiMCPManagerWindow")
	wc := wndclass{Proc: syscall.NewCallback(wndproc), Instance: instance, Cursor: api(u32, "LoadCursorW", 0, 32512), Icon: api(u32, "LoadIconW", 0, 32512), Class: uintptr(unsafe.Pointer(class))}
	if api(u32, "RegisterClassW", unsafe.Pointer(&wc)) == 0 {
		return fmt.Errorf("无法注册窗口")
	}
	d := int(api(u32, "GetDpiForSystem"))
	if d == 0 {
		d = 96
	}
	var workArea rect
	width, height := scaled(800, d), scaled(790, d)
	x, y := 0x80000000, 0x80000000
	if api(u32, "SystemParametersInfoW", 0x30, 0, unsafe.Pointer(&workArea), 0) != 0 {
		aw, ah := int(workArea.R-workArea.L), int(workArea.B-workArea.T)
		if width > aw {
			width = aw
		}
		if height > ah {
			height = ah
		}
		x = int(workArea.L) + (aw-width)/2
		y = int(workArea.T) + (ah-height)/2
	}
	window = api(u32, "CreateWindowExW", 0, wc.Class, "Gemini MCP Manager  ·  v"+version, 0x00CF0000|0x00200000|0x02000000, x, y, width, height, 0, 0, instance, 0)
	runtime.KeepAlive(class)
	if window == 0 {
		return fmt.Errorf("无法创建窗口")
	}
	if !initUI() {
		api(u32, "DestroyWindow", window)
		releaseUI()
		return fmt.Errorf("无法创建界面控件")
	}
	return nil
}
