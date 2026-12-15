//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var dialogs = syscall.NewLazyDLL("comdlg32.dll")

// OPENFILENAMEW, with pointer-aligned fields on Windows x64.
type openFileName struct {
	Size                                             uint32
	Owner, Instance, Filter, CustomFilter            uintptr
	MaxCustom, FilterIndex                           uint32
	File                                             uintptr
	MaxFile                                          uint32
	FileTitle                                        uintptr
	MaxFileTitle                                     uint32
	InitialDir, Title                                uintptr
	Flags                                            uint32
	FileOffset, FileExtension                        uint16
	DefaultExt, CustomData, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx                               uint32
}

func pickConfig() string {
	buf := make([]uint16, 32768)
	title, _ := syscall.UTF16FromString("选择目标 Agent 的配置文件（先关闭客户端）")
	filter := []uint16{'C', 'o', 'n', 'f', 'i', 'g', 0, '*', '.', 'j', 's', 'o', 'n', ';', '*', '.', 'j', 's', 'o', 'n', 'c', ';', '*', '.', 't', 'o', 'm', 'l', 0, 0}
	o := openFileName{Owner: window, Filter: uintptr(unsafe.Pointer(&filter[0])), FilterIndex: 1, File: uintptr(unsafe.Pointer(&buf[0])), MaxFile: uint32(len(buf)), Title: uintptr(unsafe.Pointer(&title[0])), Flags: 0x1000 | 0x800 | 0x8 | 0x200000}
	o.Size = uint32(unsafe.Sizeof(o))
	r := api(dialogs, "GetOpenFileNameW", unsafe.Pointer(&o))
	runtime.KeepAlive(buf)
	runtime.KeepAlive(title)
	runtime.KeepAlive(filter)
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
func defaultAgentPath(a agentProfile) string {
	home, _ := os.UserHomeDir()
	return agentPath(a, home, os.Getenv("APPDATA"))
}
func backupDir() string { return filepath.Join(filepath.Dir(data), "agent-backups") }

var selectedAgent int

func updateAgentRows() {
	a := agentProfiles[selectedAgent]
	p := defaultAgentPath(a)
	s := agentFileStatus(a, p, current.key, filepath.Join(root, "gemini-mcp-bridge.exe"))
	if p != "" {
		if _, e := os.Stat(backupPath(backupDir(), p)); e == nil {
			s += " · 有恢复备份"
		}
	}
	text(buttons[idAgentSelect], a.name+"  ·  "+a.transport+"  ▾")
	text(controls[idAgentState], s)
	action := "一键接入"
	if a.format == "dsh" {
		action = "接入说明"
	}
	text(buttons[idAgentInstall], action)
	ready := current.online && current.mcp && current.key != "" && !busy && !closing
	enable(buttons[idAgentSelect], !closing && !busy)
	enable(buttons[idAgentCopy], ready)
	enable(buttons[idAgentInstall], (!busy && !closing && a.format == "dsh") || ready)
	enable(buttons[idAgentRestore], !busy && !closing && a.format != "dsh")
}

// A real native popup menu provides keyboard navigation, focus and system scaling.
// Only one client panel exists; switching selection never relayouts the window.
func chooseMenu(button uintptr, items []string, selected int) int {
	if len(items) == 0 {
		return -1
	}
	menu := api(u32, "CreatePopupMenu")
	if menu == 0 {
		return -1
	}
	defer api(u32, "DestroyMenu", menu)
	for i, item := range items {
		flags := 0
		if i == selected {
			flags = 8
		}
		if api(u32, "AppendMenuW", menu, flags, i+1, item) == 0 {
			return -1
		}
	}
	var r rect
	if api(u32, "GetWindowRect", button, unsafe.Pointer(&r)) == 0 {
		return -1
	}
	n := int(api(u32, "TrackPopupMenu", menu, 0x0100|0x0080, int(r.L), int(r.B), 0, window, 0))
	if n < 1 || n > len(items) {
		return -1
	}
	return n - 1
}
func selectAgent(i int) {
	if i >= 0 && i < len(agentProfiles) {
		selectedAgent = i
		updateAgentRows()
	}
}
func selectAgentMenu() {
	names := make([]string, 0, len(agentProfiles))
	for _, a := range agentProfiles {
		names = append(names, a.name+" · "+a.transport)
	}
	selectAgent(chooseMenu(buttons[idAgentSelect], names, selectedAgent))
}
func chooseAgentPath(a agentProfile, restore bool) string {
	p := defaultAgentPath(a)
	if p != "" {
		verb := "写入"
		if restore {
			verb = "恢复"
		}
		r := api(u32, "MessageBoxW", window, "请先完全退出目标客户端。\r\n\r\n"+verb+"以下配置文件？\r\n"+p+"\r\n\r\n是：使用此路径；否：选择其他现有文件；取消：不修改。", "确认配置路径", 0x23)
		if r == 6 {
			return p
		}
		if r != 7 {
			return ""
		}
	} else if a.format == "antigravity" {
		message("在 Antigravity 的 Customizations → Installed → MCP Servers 点击 Copy Config File Path，完全退出客户端后选择该文件。")
	}
	return pickConfig()
}
func agentAction(i, k int) {
	a := agentProfiles[i]
	exe := filepath.Join(root, "gemini-mcp-bridge.exe")
	if k == 2 && current.mcp && current.key != "" {
		if clipboard(agentConfig(a, current.key, exe)) {
			message(a.name + " 专用配置已复制。含认证密钥，请勿分享。")
		} else {
			message("复制失败，请重试。")
		}
		return
	}
	if a.format == "dsh" {
		if k == 3 {
			message("打开 DeepSeek Harness → Settings → MCP。新增服务 gemini，类型 Streamable HTTP，URL 为 " + origin + "/mcp，添加 Authorization: Bearer <密钥>，超时 330000 ms。点击复制配置可获得真实密钥对应的字段。保存后在客户端测试。")
		}
		return
	}
	if k != 3 && k != 4 {
		return
	}
	if k == 3 && (!current.mcp || current.key == "") {
		return
	}
	p := chooseAgentPath(a, k == 4)
	if p == "" {
		return
	}
	var e error
	if k == 3 {
		e = installAgent(a, p, backupDir(), current.key, exe)
	} else {
		e = restoreAgent(p, backupDir())
	}
	if e != nil {
		message("未完成操作：" + e.Error() + "\r\n可使用复制配置手动操作。")
		return
	}
	updateAgentRows()
	if k == 3 {
		message("配置已写入或已一致。请重新启动 " + a.name + "，在其 MCP 设置中确认连接。此操作不代表客户端联调已通过。")
	} else {
		message("已恢复原始配置。请重启目标客户端。")
	}
}
