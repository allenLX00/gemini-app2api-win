# Gemini MCP Manager 0.4.0 · Fluent · Windows 便携版

基于 [ShawTim/gemini-app2api](https://github.com/ShawTim/gemini-app2api) 的非官方本地桌面管理器。适用个人、可信的 Windows 10/11 x64 电脑。使用自己的合格 Google 账号，遵守服务条款。不会附带账号、用户 token 或订阅额度。

## 普通用户：只需四步

1. 在 GitHub Actions 成功的构建中下载 `GeminiMCPManager-windows-x64` artifact，解压外层 artifact，再解压里面的 `GeminiMCPManager-windows-x64.zip`。保留整个目录，不要单独移动 EXE。
2. 双击 `GeminiMCPManager.exe`。内置 Node.js 运行时和上游服务自动启动，不需要安装任何开发环境，也不需要管理员权限。首次运行 Windows 可能提示未签名程序；应先验证下载来源和 SHA256，不要盲目绕过安全提示。
3. 点击「Google 登录 / 账号管理」，在默认浏览器进入上游管理台，选择「+ Google sign-in」，自行阅读并同意授权，然后按上游流程测试账号。若 Google 显示额外授权或服务条款，需本人完成。切换语言可在上游管理台操作。
4. 回到桌面窗口，「检测连接」或等自动检测。在 MCP 本地协议自检通过后，点击「选择 Agent / 一键接入」，选取八款客户端中的一款，点击「复制配置」或「一键接入」。先关闭目标客户端，确认路径，写入后重启客户端。DeepSeek Harness 和已有 Codex TOML 使用安全的手动接入方式。不要把真实密钥提交到 GitHub 或聊天中。详见 [AGENTS-SETUP.md](AGENTS-SETUP.md)。

程序最小化后继续运行；退出或停止服务时，所有 Agent 将暂时无法调用。本地账号与 API 密钥由上游保存到 `%LOCALAPPDATA%\GeminiMCPManager\gateway-state`，更新软件或更换解压目录不会自动删除数据。请不要复制或公开此目录；其中可能包含 OAuth 凭证。若手动移动软件，stdio 的 EXE 路径变化，需要重新复制配置。

## 新增：八款 Agent 专用接入

支持 Antigravity、WorkBuddy、DeepSeek Harness、Claude Code、Codex、Cursor、OpenCode V2 与 Claude Desktop 的专用配置生成；支持安全 JSON 合并、备份、恢复及配置文件检测。具体自动化范围与版本限制见 [Agent 接入说明](AGENTS-SETUP.md)。

## 接口与配置

- MCP URL：`http://127.0.0.1:18989/mcp`；类型 Streamable HTTP（POST JSON-RPC）。
- OpenAI 兼容 Base URL：`http://127.0.0.1:18989/v1`；同一 API Key。
- 管理台：`http://127.0.0.1:18989/admin/`；OAuth callback 端口 18765。
- 支持的模型、工具、额度由上游动态决定。
- GUI 的「复制完整 MCP 配置」产生 `mcpServers` JSON，含真实 Bearer 密钥；适合支持该格式的客户端（例如 Cursor、Claude Code）。VS Code 顶层需改成 `servers`；Codex 需要 TOML 或其 MCP CLI。不同 Agent 的导入界面有差异，不承诺任意 Agent 仅粘贴 URL 即可，须支持 Streamable HTTP + Bearer 或 stdio。
- Claude Desktop 等 stdio 客户端可使用「复制 stdio 配置」产生的 `command`、`args`、`env`。随包的 Go bridge 自动转发本地网关的 JSON-RPC；不负责启动网关，Manager 必须保持运行。不能把 stdio EXE 当成 GUI 双击启动。
- Codex（HTTP MCP）：点击「复制 Codex TOML」，粘贴到用户级 `%USERPROFILE%\.codex\config.toml`（不要覆盖原有设置；若已存在同名段则替换该段），重启 Codex。使用 `http_headers` 传递密钥，不需设置环境变量；配置文件含明文密钥，请勿提交。也可以使用 Codex 支持的 `bearer_token_env_var` 方式。
- 复制的 OpenAI 配置是 Base URL 与 Key 两行，需分别填入支持 OpenAI 兼容接口的客户端，并选择上游提供的模型。

### 安全与限制

这是本机个人便携版，默认只监听 `127.0.0.1`，不对局域网、WSL、容器或远程云 Agent 自动开放。上游 loopback 模式免管理密码（单用户使用假设），本机其他能够访问该地址的进程也能访问管理接口。请勿在多人共享、不可信进程或公网环境使用此版，不要做端口转发。MCP 和模型 API 仍保留 Bearer 验证。软件不保存第二份密钥，自动复用名为 `Gemini MCP Manager` 的上游密钥；若撤销它，自动检测可能生成替代密钥，请更新 Agent 配置。用户可在上游管理台撤销其他密钥。复制操作会把明文密钥放进 Windows 剪贴板，可能被剪贴板历史记录保存。

上游为非官方互操作项目；Google 可能调整接口、授权、额度或限制。请阅读上游免责声明与 OAuth 授权范围，确认只使用本人有权使用的账号。GUI 自检仅验证本地 MCP 握手及工具发现，不证明真实 Gemini 推理成功；真实调用由你在上游管理台主动测试。

## GitHub 构建（只需仓库维护者操作）

将源码 ZIP 解压到新的 GitHub 仓库根目录，包括隐藏的 `.github/workflows/windows.yml`。推送后自动运行 `Build Windows portable app`，也可在 Actions 页面手动运行。手动输入 `upstream_ref` 可锁定上游 commit；默认 main，在每次构建后通过 `BUILDINFO.txt` 记录实际 commit、上游版本、Node 版本及校验值。为可重复构建，后续应指定同一 commit；Node 24 采用构建时最新补丁版，也会记录实际版本。

CI 下载上游源码、官方 Node 24 Windows x64 ZIP，校验官方 SHA256（经 HTTPS 获取，不等价于独立签名审计）。Go 仅使用标准库，`CGO_ENABLED=0`，Win32 GUI 和 stdio 两个 EXE 均由 Go 生成。上游目前无 npm 生产依赖，因此不运行 npm install。打包后自动启动真实随包网关，以临时独立数据目录测试 admin session、API key 创建与复用、MCP initialize 和 tools/list；不调用真实 Google 模型、不使用账号。失败时 workflow 不发布正常 artifact，检查 `build-diagnostics` 及日志。

## 常见问题

- **端口被占用**：关闭旧版网关或占用 18989 的程序，再点启动。若授权回调失败，检查 18765 是否被其他程序占用，或根据上游网页提示完成授权。
- **启动失败 / STATE_LOCK_UNAVAILABLE**：先检查 CI 的实际 smoke 测试与 Node 版本。不要手动删除状态锁，避免数据损坏。
- **复制按钮灰色**：完成 Google 登录、账号测试，检查 MCP 开关和状态提示。登录不代表模型一定有额度。
- **Google 页面拒绝或授权失效**：依照 Google/上游提示处理，不能通过本程序绕过访问限制。
- **需要远程 Agent 使用**：此版有意仅支持 Windows 本机；不要把地址 `127.0.0.1` 当公网地址。

## 许可证

桌面管理器及 Go bridge 使用本仓库 LICENSE；随包的上游 MIT LICENSE 和 Node.js LICENSE 保留在各自目录。未签名便携版，无安装器、自动更新和系统服务。关闭程序后不会常驻。

## Windows 11 界面（0.4.0）

- 采用原生 Win32 窗口、系统标题栏与 DWM 圆角，保留最大化、系统菜单和 Windows 窗口管理行为。
- 参照 [Microsoft Windows 设计指南](https://learn.microsoft.com/windows/apps/design/guidelines-overview) 实现 Fluent 风格卡片、Segoe UI Variable 字体、蓝色主操作、浅色/深色和系统高对比度色板。不是 WinUI 3 控件库；没有实现真实 Mica/Acrylic、系统强调色联动、完整动画和全部 UI Automation 模式。
- 使用 Per-Monitor V2 DPI 感知；窗口缩放和 DPI 变化时重新布局/创建字体，窄高窗口支持垂直滚动。Tab/Shift+Tab 移动焦点，Enter/Space 激活按钮；窗口可最小化。极窄屏幕或特殊辅助显示设置仍需要实机验证。
- 首屏重点：Google 登录、服务状态、MCP 地址、复制完整配置。复制反馈位于主按钮下方。其他接入方式在同一卡片底部，Agent 专用入口可跳转到八款客户端卡片。
- 不添加 WebView2、Windows App SDK、Fyne 或额外安装要求。保留原版内置 Node.js 与上游打包流程。
- GitHub Windows job 在打包之前执行 `TestNativeFluentWindow`（真实创建控件、状态、窗口尺寸、滚动与坐标检查，无需账号）。主题外观、屏幕阅读器、实际跨显示器与剪贴板需要 Windows 11 人工验收。见 `UI-ACCEPTANCE.md`。
