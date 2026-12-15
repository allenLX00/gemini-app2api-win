//go:build windows

package main

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// Read only; never change Windows networking. PAC/WPAD are deliberately not
// evaluated. A static proxy must be explicitly enabled in Windows Settings.
func systemProxy() (string, error) {
	const path = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	const hkcu = uintptr(0xffffffff80000001)
	var on, n uint32
	n = 4
	if api(adv, "RegGetValueW", hkcu, path, "ProxyEnable", 0x10, 0, unsafe.Pointer(&on), unsafe.Pointer(&n)) != 0 || on == 0 {
		return "", errors.New("Windows 未启用手动代理；请使用手动模式填写 HTTP 端口（不支持 PAC/WPAD）")
	}
	var buf [2048]uint16
	n = uint32(len(buf) * 2)
	if api(adv, "RegGetValueW", hkcu, path, "ProxyServer", 0x02, 0, unsafe.Pointer(&buf[0]), unsafe.Pointer(&n)) != 0 {
		return "", errors.New("无法读取 Windows 手动代理")
	}
	return staticProxy(syscall.UTF16ToString(buf[:]))
}

var networkDraft = defaultNetwork()
var networkNotice = "仅设置网关出站；本机接口直连。"
var networkProbeBusy bool
var networkProbeResults = make(chan string, 1)

func networkModeIndex() int {
	switch networkDraft.Mode {
	case "system":
		return 1
	case "manual":
		return 2
	}
	return 0
}

var networkModes = []string{"直接连接", "Windows 手动代理", "手动 HTTP(S) 代理"}

func networkEdit() string {
	var b [513]uint16
	api(u32, "GetWindowTextW", controls[idNetworkAddress], unsafe.Pointer(&b[0]), len(b))
	return syscall.UTF16ToString(b[:])
}
func updateNetworkPanel() {
	text(buttons[idNetworkMode], networkModes[networkModeIndex()]+"  ▾")
	text(controls[idNetworkNotice], networkNotice)
	enable(buttons[idNetworkMode], !busy && !closing && !networkProbeBusy)
	enable(controls[idNetworkAddress], networkDraft.Mode == "manual" && !busy && !closing && !networkProbeBusy)
	enable(buttons[idNetworkProbe], !busy && !closing && !networkProbeBusy)
	enable(buttons[idNetworkApply], !busy && !closing && !networkProbeBusy && !addonBusy)
}
func selectNetworkMode() {
	n := chooseMenu(buttons[idNetworkMode], networkModes, networkModeIndex())
	if n < 0 || busy || closing {
		return
	}
	networkDraft.Address = networkEdit()
	networkDraft.Mode = []string{"direct", "system", "manual"}[n]
	if networkDraft.Address == "" {
		networkDraft.Address = "http://127.0.0.1:7890"
	}
	networkNotice = "尚未应用；测试或保存并应用。"
	updateNetworkPanel()
}
func networkAction(apply bool) {
	if networkProbeBusy || closing || busy {
		return
	}
	draft := networkDraft
	draft.Address = networkEdit()
	s, e := draft.normalized()
	if e != nil {
		message(e.Error())
		return
	}
	proxy, e := s.resolve(systemProxy)
	if e != nil {
		message(e.Error())
		return
	}
	if apply {
		if addonBusy {
			return
		}
		if current.online && api(u32, "MessageBoxW", window, "应用网络设置将重启网关，并可能中断当前 Agent 请求。继续？", "网络设置", 0x24) != 6 {
			return
		}
		if e = saveNetwork(data, s); e != nil {
			message("保存网络设置失败：" + e.Error())
			return
		}
		networkDraft = s
		networkNotice = "已保存；正在应用。请在主模型区域进行真实请求测试。"
		updateNetworkPanel()
		dispatch(restart)
		return
	}
	networkProbeBusy = true
	networkNotice = "正在测试 Google HTTPS 连通性（不发送账号凭证）…"
	updateNetworkPanel()
	go func() {
		code, err := probeNetwork(proxy, "https://oauth2.googleapis.com/token")
		if err != nil {
			networkProbeResults <- "测试失败：请检查代理地址、端口、节点及网络。"
			return
		}
		networkProbeResults <- fmt.Sprintf("Google HTTPS 可达（HTTP %d）；尚未验证真实模型或续期。", code)
	}()
}
func finishNetworkProbe() {
	select {
	case s := <-networkProbeResults:
		networkProbeBusy = false
		networkNotice = s
		updateNetworkPanel()
	default:
	}
}
