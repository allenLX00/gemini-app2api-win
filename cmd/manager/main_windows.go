//go:build windows

package main

import (
	"fmt"
	"os"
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
func ptr(s string) string      { return s }
func text(h uintptr, s string) { api(u32, "SetWindowTextW", h, ptr(s)) }
func message(s string)         { api(u32, "MessageBoxW", window, ptr(s), ptr("Gemini MCP Manager"), 0x40) }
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
	status, detail, key string
	online              bool
}
type task int

const (
	start task = iota
	refresh
	stop
	restart
	quit
)

var window, statusLabel, detailLabel, feedback, loginBtn uintptr
var buttons = map[int]uintptr{}
var tasks = make(chan task, 1)
var results = make(chan view, 1)
var current view
var busy, closing bool
var root, data string

func enable(h uintptr, on bool) {
	var v uintptr
	if on {
		v = 1
	}
	api(u32, "EnableWindow", h, v)
}
func paint(v view) {
	current = v
	text(statusLabel, v.status)
	text(detailLabel, v.detail)
	redraw()
	enable(loginBtn, v.online && !busy && !closing)
	for _, id := range []int{104, 105, 106, 107, 110, 111} {
		enable(buttons[id], v.online && v.key != "" && !busy && !closing)
	}
	enable(buttons[103], v.online && !busy && !closing)
	enable(buttons[108], !busy && !closing)
	enable(buttons[109], v.online && !busy && !closing)
	updateAgentRows()
}
func dispatch(t task) {
	if busy || closing {
		return
	}
	busy = true
	paint(view{status: "正在处理，请稍候…", detail: current.detail, online: current.online})
	tasks <- t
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
	for t := range tasks {
		if t == quit {
			c.stop()
			results <- view{status: "已退出"}
			return
		}
		if t == stop || t == restart {
			c.stop()
			c = nil
			key = ""
		}
		if t == stop {
			results <- view{status: "服务已停止", detail: "点击“启动 / 重启”恢复。"}
			continue
		}
		if t == start || t == restart {
			var e error
			c, e = startChild(root, data)
			if e != nil {
				results <- view{status: "启动失败", detail: e.Error()}
				continue
			}
			g = newGateway(origin)
		}
		if !c.alive() {
			results <- view{status: "服务未运行", detail: "请点击“启动 / 重启”。"}
			continue
		}
		v := view{status: "服务已启动", online: true}
		if e := g.session(); e != nil {
			v.detail = "管理接口检查失败：" + e.Error()
			results <- v
			continue
		}
		o, e := g.overview()
		if e != nil {
			v.detail = "状态检查失败：" + e.Error()
			results <- v
			continue
		}
		if !o.Ready {
			v.status = "等待 Google 账号就绪"
			v.detail = "请点击“Google 登录 / 账号管理”，添加账号并测试，然后返回。"
			if len(o.Accounts) > 0 {
				v.detail = "已有账号但暂无可用模型路由；请检查账号、额度或稍后重新检测。"
			}
			results <- v
			continue
		}
		if o.Settings.MCPEnabled != nil && !*o.Settings.MCPEnabled {
			v.detail = "MCP 已关闭：请在管理后台的设置中启用 MCP。"
			results <- v
			continue
		}
		if key == "" {
			key, e = g.key()
		}
		if e != nil {
			v.detail = "创建或读取密钥失败：" + e.Error()
			results <- v
			continue
		}
		names, e := g.tools(key)
		if e != nil {
			key = ""
			v.detail = "MCP 自检失败：" + e.Error()
			results <- v
			continue
		}
		v.status = "MCP 已就绪 · 本地协议测试通过"
		v.detail = "工具：" + strings.Join(names, "、") + "\r\n真实模型调用请在账号管理中测试。"
		v.key = key
		results <- v
	}
}
func wndproc(h uintptr, m uint32, w, l uintptr) uintptr {
	if r, handled := uiMessage(h, m, w, l); handled {
		return r
	}
	switch m {
	case 0x111:
		if closing || busy {
			return 0
		}
		if w>>16 != 0 || l == 0 {
			return 0
		}
		id := int(w & 0xffff)
		if id >= 300 && id < 300+len(agentProfiles)*5 {
			agentAction((id-300)/5, (id-300)%5)
			return 0
		}
		switch id {
		case idMore:
			scrollTo(652)
			api(u32, "SetFocus", buttons[agentID(0, 2)])
		case 101:
			if current.online {
				open(origin + "/admin/#accounts")
			}
		case 103:
			dispatch(refresh)
		case 104:
			if current.key != "" {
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
			if current.key != "" {
				copyText(stdioConfig(origin, current.key, filepath.Join(root, "gemini-mcp-bridge.exe")))
			}
		case 108:
			dispatch(restart)
		case 109:
			dispatch(stop)
		case 111:
			if current.key != "" {
				copyText(codexConfig(origin, current.key))
			}
		case 110:
			if current.key != "" {
				copyText("Base URL: " + origin + "/v1\r\nAPI Key: " + current.key)
			}
		}
		return 0
	case 0x113:
		select {
		case v := <-results:
			busy = false
			if closing {
				if v.status == "已退出" {
					api(u32, "DestroyWindow", h)
					return 0
				}
				busy = true
				return 0
			}
			paint(v)
		default:
		}
		if !busy && !closing && current.online {
			ticks++
			if ticks >= 20 {
				ticks = 0
				busy = true
				paint(current)
				tasks <- refresh
			}
		}
		return 0
	case 0x10:
		if !closing {
			if api(u32, "MessageBoxW", h, ptr("关闭软件将停止 MCP 服务，其他 Agent 暂时无法调用。确定退出？"), ptr("退出确认"), 0x24) != 6 {
				return 0
			}
			closing = true
			busy = true
			text(statusLabel, "正在关闭服务…")
			redraw()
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

var ticks int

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
	}
	if e != nil {
		_ = os.WriteFile(report, []byte("FAIL: "+e.Error()), 0600)
		return 1
	}
	if e = os.WriteFile(report, []byte("PASS: bundled Node gateway, admin session, key creation/reveal, MCP initialize/tools/list (no Google account)\n"), 0600); e != nil {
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
