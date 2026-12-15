# v0.6.1 验证记录 · 网络代理与外观

基于 v0.6.0 源码，保留内置运行环境、Antigravity 可选扩展、API/MCP、紧凑 Agent 面板及防闪烁机制。新增 network*.go、appearance*.go、settings_test.go，更新原生 GUI、布局及原生测试。

## 本次实际执行（Linux，Go 1.23.2）

| 检查 | 结果 |
|---|---|
| gofmt | 通过，无未格式化文件 |
| go test -count=1 -cover ./... | 通过：Manager 76.2%，Bridge 71.9%（不包含 Windows 专用代码） |
| go vet ./... | 通过 |
| GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./... | 通过 |
| go test -race -count=1 ./... | 通过 |
| Windows x64 GUI / Bridge 交叉编译 | 通过，PE32+ x86-64，GUI / console 子系统正确 |
| Windows 原生窗口测试程序交叉编译 | 通过，未运行 |
| GitHub Actions YAML 解析 | 通过（语法检查，不等价于 CI 运行） |
| 布局测试 | 通过，600–1800 DIP，主题与代理控件无重叠 |
| 网络设置保存、读取、默认模式、非法配置拒绝 | 通过 |
| 代理地址校验、HTTPS 映射解析、继承变量清理、localhost 排除 | 通过 |
| 本地 HTTP 直连 / 显式代理请求、HTTPS CONNECT 拒绝错误 | 本地模拟测试通过 |
| 三种主题持久化、系统主题优先规则、无效配置回退 | 通过 |

## 复核说明

- 上游公开文档说明 HTTP(S) CONNECT 支持 Google OAuth 与原生 HTTP/2： https://github.com/ShawTim/gemini-app2api 。设置仅注入网关子进程，不改变系统代理、TUN、浏览器或 Agent 的外部连接。Manager 对本机 API 的 HTTP transport 禁用代理；stdio 使用 Go 的 loopback 直连规则。直接连接显式清除继承的代理变量；系统模式仅读取已启用的静态 Windows 代理，不执行 PAC/WPAD。手动代理不支持 SOCKS5 或用户名密码。TLS 验证保持开启。
- 网络探测使用无凭证的 Google OAuth HTTPS GET，不消耗模型生成额度；HTTP 响应代表网络可达，不代表授权、续期或模型正常。保存后重启网关，需再手动进行真实模型测试。Windows 系统代理变更后需重启/重新应用网关设置。
- 外观遵循微软 Win32 深浅主题指导：https://learn.microsoft.com/windows/apps/desktop/modernize/ui/apply-windows-themes 。默认跟随系统，提供手动浅色/深色；系统高对比度优先。手动切换不重启服务，复用现有差异化刷新及双缓冲绘制。原生系统弹出菜单、滚动条、对话框和浏览器主题仍由系统/浏览器控制。
- 新增 Windows 原生测试覆盖主题状态、代理输入框启用逻辑；需由 GitHub Windows runner 执行。

## 尚未验证

- 没有 Windows 11 实机 GUI 视觉验证、真实 Google HTTPS CONNECT / HTTP2 流量、真实 OAuth Token 续期、关闭 TUN 后的实际模型调用；模拟测试不证明这些功能端到端可用。
- 未执行 Windows PowerShell 完整打包、GitHub Actions、上游源码及 Antigravity npm 构建。CI 保留真实随包网关 smoke 与上游扩展测试门槛，默认 main 并记录实际提交。
- 旧版 Antigravity 扩展安装/恢复、第三方客户端联调仍需实机测试；未修改账号资格检查。非官方扩展存在更新及安全风险。
- 单独 EXE 是未签名交叉编译测试产物，必须放在原 v0.6.0 完整便携目录，不能独立运行；正式分发以 CI 成功产物为准。
