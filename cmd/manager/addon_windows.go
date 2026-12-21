//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var addonBusy bool
var addonResults = make(chan addonOutcome, 1)

type addonOutcome struct {
	action addonAction
	output string
	err    error
}

var addonTargets = map[string]string{}

func pickAddonFile(kind string) string {
	name := "app.asar"
	titleText := "选择独立版 Antigravity 的 resources\\app.asar"
	if kind == "ide" {
		name = "product.json"
		titleText = "选择 IDE 的 resources\\app\\product.json"
	}
	buf := make([]uint16, 32768)
	title, _ := syscall.UTF16FromString(titleText)
	filter := append(syscall.StringToUTF16(name), syscall.StringToUTF16(name)...)
	filter = append(filter, 0)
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
func targetAddon(kind string) string {
	p := addonTargets[kind]
	if p == "" {
		base := os.Getenv("LOCALAPPDATA")
		if filepath.IsAbs(base) {
			name := "antigravity"
			f := "app.asar"
			if kind == "ide" {
				name = "Antigravity IDE"
				f = filepath.Join("app", "product.json")
			}
			candidate := filepath.Join(base, "Programs", name, "resources", f)
			p, _ = addonResources(kind, candidate)
		}
	}
	if p != "" {
		r := api(u32, "MessageBoxW", window, "目标安装目录：\r\n"+p+"\r\n\r\n是：使用；否：重新选择；取消：返回。", "确认 Antigravity 安装路径", 0x23)
		if r == 6 {
			return p
		}
		if r != 7 {
			return ""
		}
	}
	selected := pickAddonFile(kind)
	if selected == "" {
		return ""
	}
	p, e := addonResources(kind, selected)
	if e != nil {
		message(e.Error())
		return ""
	}
	return p
}
func requireAddonClosed() error {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Errorf("无法确认 Antigravity 已退出: %w", err)
	}
	defer syscall.CloseHandle(snapshot)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snapshot, &entry); err != nil {
		return fmt.Errorf("无法检查运行进程: %w", err)
	}
	for {
		name := syscall.UTF16ToString(entry.ExeFile[:])
		if addonProcessName(name) {
			return fmt.Errorf("仍有相关进程运行: %s。请正常关闭后重试。", name)
		}
		err := syscall.Process32Next(snapshot, &entry)
		if err == syscall.Errno(18) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("无法完成进程检查: %w", err)
		}
	}
}
func addonMenu() {
	if addonBusy || busy || closing {
		return
	}
	n := chooseMenu(buttons[idAddon], []string{"复制所选主模型的导入 JSON", "独立 App · 检查兼容性", "独立 App · 安装扩展", "独立 App · 恢复原版", "IDE · 检查兼容性", "IDE · 安装适配器", "IDE · 恢复原版", "IDE · 打开模型管理（启动代理）", "IDE · 启动已配置 IDE", "IDE · 停止代理", "IDE · 适配器状态"}, -1)
	if n < 0 {
		return
	}
	if n == 0 {
		if !current.online || current.models == "" || selectedModel == "" || chooseModel(current.models, selectedModel) != selectedModel {
			message("请先启动服务并选择 API 模型。")
			return
		}
		s, e := addonImport(current.key, selectedModel)
		if e != nil {
			message(e.Error())
			return
		}
		if clipboard(s) {
			message("已复制含密钥的模型 JSON。请在扩展的 Custom Models → Import 中粘贴并保存；已有同名条目会更新。请勿公开分享。\r\n独立 App 与 IDE 的凭证存储可能不同，必要时重新输入密钥。")
		}
		return
	}
	if !addonReady(root) {
		message("请安装 GitHub 构建的 v0.6.3 完整便携包，旧版单 EXE 不包含扩展。\r\n仍可复制模型 JSON 给已安装扩展的客户端。")
		return
	}
	a := addonAction{kind: "desktop"}
	switch n {
	case 1:
		a.action = "check"
	case 2:
		a.action = "apply"
	case 3:
		a.action = "restore"
	case 4:
		a.kind = "ide"
		a.action = "check"
	case 5:
		a.kind = "ide"
		a.action = "apply"
	case 6:
		a.kind = "ide"
		a.action = "restore"
	case 7:
		a.kind = "proxy"
		a.action = "open"
	case 8:
		a.kind = "ide"
		a.action = "launch"
	case 9:
		a.kind = "proxy"
		a.action = "stop"
	case 10:
		a.kind = "ide"
		a.action = "status"
	}
	if a.kind != "proxy" {
		a.resources = targetAddon(a.kind)
		if a.resources == "" {
			return
		}
		addonTargets[a.kind] = a.resources
	}
	if a.action == "apply" || a.action == "restore" {
		warning := "请完全退出 Antigravity 与语言服务器后再继续。\r\n扩展非 Google 官方，可能影响更新、账号或安全；未知布局由上游拒绝。安装会先检查，恢复只使用上游验证的备份。\r\n不使用语言服务器二进制补丁，不解除账号资格限制。\r\n\r\n目标：" + a.resources + "\r\n继续？"
		if api(u32, "MessageBoxW", window, warning, "确认修改 Antigravity", 0x34) != 6 {
			return
		}
	}
	if a.action == "stop" && api(u32, "MessageBoxW", window, "停止扩展代理会中断 IDE 的模型请求，继续？", "确认停止", 0x24) != 6 {
		return
	}
	addonBusy = true
	enable(buttons[idAddon], false)
	text(buttons[idAddon], "Antigravity 扩展操作进行中…")
	go func() {
		s, e := executeAddon(a, func(x addonAction) (string, error) {
			if x.action == "apply" || x.action == "restore" {
				if e := requireAddonClosed(); e != nil {
					return "", e
				}
			}
			return runAddon(root, x)
		})
		addonResults <- addonOutcome{a, s, e}
	}()
}
func finishAddon() {
	select {
	case r := <-addonResults:
		addonBusy = false
		text(buttons[idAddon], "Antigravity 主模型扩展 ▾")
		enable(buttons[idAddon], !busy && !closing)
		s := r.output
		if r.err != nil {
			s = "未完成：" + r.err.Error() + "\r\n" + s
		} else {
			s = "上游操作已完成（尚未验证实际模型/工具调用）。\r\n" + s
		}
		if r.action.kind == "proxy" {
			s += "\r\n代理独立运行，退出 Manager 不会自动停止；可使用此菜单停止。"
		}
		message(s)
	default:
	}
}
