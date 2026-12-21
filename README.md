# Gemini MCP Manager 0.6.3 · Fluent · Windows 便携版

基于 [ShawTim/gemini-app2api](https://github.com/ShawTim/gemini-app2api) 的非官方本地桌面管理器。适用个人、可信的 Windows 10/11 x64 电脑。使用自己的合格 Google 账号，遵守服务条款。不会附带账号、用户 token 或订阅额度。

## v0.6.3 同步上游 v1.19.0 模型目录

- 上游 v1.19.0 公开模型为 `gemini-neon`（默认）、`gemini-carbon`、`gemini-helium`（FAST）、`gemini-auto`（动态路由，Free 档默认）。`gemini-hydrogen` 已从 `/v1/models` 公开列表移除，仅作为指向 `gemini-helium` 的兼容别名；旧 `gemini-helium-low` / `gemini-flash-lite` 同样只作别名解析到 `gemini-auto`。
- Manager「主模型 API」的默认选中模型由 `gemini-hydrogen` 改为 `gemini-helium`。连接旧版网关（列表只有 `gemini-hydrogen`）时仍优先它；两者都不存在时退回 `gemini-auto`，最后才取列表首项。已手动选择的模型只要仍在列表中就不变。
- Free 档账号请选 `gemini-auto`：上游 v1.19.0 拒绝向确认 Free 的账号路由显式模型，并返回 `400 MODEL_REQUIRES_PAID_PLAN`。上游 v1.18.0 起显式模型（`gemini-neon` / `gemini-carbon` / `gemini-helium`）需要开启账号的 Gemini 历史记录（Apps Activity），`gemini-auto` 走无历史临时会话。
- 网络代理、OAuth 诊断、外观、扩展与 Agent 接入逻辑本次未改动；构建仍由 GitHub Actions 从上游 `main` 取网关，实际上游版本与提交记录在包内 `BUILDINFO.txt`。

## 普通用户：只需四步

1. 在 GitHub Actions 成功的构建中下载 `GeminiMCPManager-windows-x64` artifact，解压外层 artifact，再解压里面的 `GeminiMCPManager-windows-x64.zip`。保留整个目录，不要单独移动 EXE。
2. 双击 `GeminiMCPManager.exe`。内置 Node.js 运行时和上游服务自动启动，不需要安装任何开发环境，也不需要管理员权限。首次运行 Windows 可能提示未签名程序；应先验证下载来源和 SHA256，不要盲目绕过安全提示。
3. 点击「Google 登录 / 账号管理」，选择默认浏览器或 Edge InPrivate 进入上游管理台，选择「+ Google sign-in」，自行阅读并同意授权，然后按上游流程测试账号。若 Google 显示额外授权或服务条款，需本人完成。切换语言可在上游管理台操作。
4. 回到桌面窗口，「检测连接」或等自动检测。在 MCP 本地协议自检通过后，在「Agent 接入管理」下拉菜单中选取八款客户端中的一款，点击「复制配置」或「一键接入」。先关闭目标客户端，确认路径，写入后重启客户端。DeepSeek Harness 和已有 Codex TOML 使用安全的手动接入方式。不要把真实密钥提交到 GitHub 或聊天中。详见 [AGENTS-SETUP.md](AGENTS-SETUP.md)。

程序最小化后继续运行；退出或停止服务时，所有 Agent 将暂时无法调用。本地账号与 API 密钥由上游保存到 `%LOCALAPPDATA%\GeminiMCPManager\gateway-state`，更新软件或更换解压目录不会自动删除数据。请不要复制或公开此目录；其中可能包含 OAuth 凭证。若手动移动软件，stdio 的 EXE 路径变化，需要重新复制配置。

## v0.6.2 OAuth 网络诊断（针对 Token exchange was rejected）

1. 完全退出旧版。使用完整 CI 发布包，或备份并覆盖同一 v0.6.1 便携目录中的 `GeminiMCPManager.exe`、`gateway/launcher.mjs`、`gateway/oauth-observer.mjs`。不要覆盖账号数据目录。升级包不是完整运行环境。
2. 启动后设置 HTTP/mixed 代理，点击「网络诊断」。弹窗分别显示登录站点、`www.googleapis.com/oauth2/v4/token`、`oauth2.googleapis.com/token` 和本地 `/health` 的响应状态、协议、耗时及已知错误码。两个 Token 地址都是兼容性诊断候选；没有发送任何 OAuth 参数、凭证或生成请求。空 POST 的 HTTP 400/401 不代表真实账号错误；CONNECT 407 表示代理拒绝连接；TLS 错误不要关闭证书验证。
3. 点击「保存并应用」，等待网关重启。浏览器 Google 登录仍需要其自己的网络连接。关闭旧失败页面，重新发起登录，不要重复使用旧授权码或分享地址栏截图。
4. 若再次失败，回到 Manager，等待自动状态刷新或点击「检测连接」，点击「OAuth 记录」。新版 launcher 通过 Node diagnostics_channel 观察已识别 HTTPS Token 请求的 HTTP 状态或白名单网络错误码；内存中仅保留最近一次观察及时间。不会读取请求/响应正文、授权码、Token、Header 内容（只匹配 Host）或账号资料，不写诊断文件。此记录不保证是本次登录（也可能是续期）；不会从 HTTP 400 猜测 `invalid_grant` 或 `invalid_client`。如果没有观察记录，可能是上游使用其他传输方式或未更新 launcher。
5. 模型真实测试与 OAuth 独立；网络诊断通过不表示模型可用。本版没有更改上游 OAuth 客户端、资格检查、请求重试、条款、Token 保存、超时或安全策略。请使用合格账号；真实拒绝需按上游和 Google 的错误处理。

## v0.6.1 网络与外观设置

- 保持 Clash 等代理客户端运行并启用本地 HTTP 或 mixed 监听端口，不需要启用 TUN 或 Windows 全局代理。Manager 选择「网络与代理设置 → 手动 HTTP(S) 代理」，填写 `http://127.0.0.1:7890`（仅示例，使用实际端口），先「网络诊断」，再「保存并应用」。保存会重启网关，可能中断正在执行的 Agent 请求；随后点击「测试模型」确认真实生成。
- 「直接连接」清除网关子进程继承的代理变量；「Windows 手动代理」只读取系统已启用的静态代理（不支持 PAC/WPAD，不会修改系统配置）；「手动 HTTP(S) 代理」使用指定 CONNECT 端口。不支持纯 SOCKS5 或带账号密码的代理。配置保存在 `%LOCALAPPDATA%\GeminiMCPManager\network-settings.json`。无有效代理时不会静默回退直连。网络诊断分别探测 Google 登录站点、两个 Token 候选端点及本地 /health；不验证账号权限、真实 Token 续期、原生 RPC 或 MCP 认证。
- 网关按上游 `HTTP_PROXY`、`HTTPS_PROXY`、`NO_PROXY` 约定访问 Google OAuth 和 native RPC；Manager 本地访问 API/MCP 不使用代理，Go stdio 的 loopback 连接也直连。其他 Agent 自身的云模型请求与浏览器 Google 登录仍遵循它们各自的网络设置；本设置不替代浏览器代理，也不配置 Antigravity 自身的外网请求。遵守当地法规及服务条款。
- 窗口顶部「外观」可选跟随系统（默认）、浅色、深色。立即切换配色并保存至 `%LOCALAPPDATA%\GeminiMCPManager\appearance.json`，不重启网关。系统高对比度模式优先；系统菜单、滚动条、对话框和浏览器页面可能仍使用系统自身主题。DWM 标题栏与应用自绘控件使用所选配色。非 WinUI 3，不宣称完全覆盖所有系统控件的深色样式。
- 已有完整 v0.6.1 目录可先备份并覆盖升级包中的三个文件；仅替换 GUI EXE 无法启用新的 OAuth 观察器。账号、API Key、网关数据目录和扩展不变。正式包优先使用 CI 构建结果。

## v0.6.0 可选 Antigravity 主模型扩展（实验性）

Agent 下拉面板仍只显示当前客户端。新增一个「Antigravity 主模型扩展」菜单，区分独立 App 与 IDE；支持复制当前模型的 Import JSON、路径确认、只读兼容性检查、显式安装与恢复、IDE 代理管理。未启用时不修改客户端。非官方扩展涉及本地程序修改与代理转发，存在账号、更新与安全风险，不解除资格检查或额度限制。详见 [ANTIGRAVITY-SETUP.md](ANTIGRAVITY-SETUP.md)。

**首次使用 v0.6.0 及后续版本的扩展功能必须下载完整便携包**，因为增加了 `addon/`。仅替换 EXE 可以使用旧功能/复制 JSON，不能安装或恢复扩展。Google 账号及网关密钥保持原数据目录。IDE 代理独立运行，可在菜单中手动停止。

## v0.5.0 紧凑 Agent 面板、API 与 MCP 双模式

- Agent 区只有一组操作控件。点击带下箭头的选择按钮切换客户端，状态及接入按钮随选择更新，不再逐行显示八款客户端。
- 主模型 API 区通过 `GET /v1/models` 获取模型列表，默认优先选中 `gemini-helium`（FAST；旧版网关仍识别 `gemini-hydrogen`，详见上方 v0.6.3 说明）。列表成功不代表模型可调用。手动点击「测试模型」才会向 `/v1/chat/completions` 发出一次请求；显示实际响应摘要、耗时或 HTTP 错误码。最多 90 秒，关闭窗口时取消本地请求，不保证上游已消耗额度被撤回。后台检测不发起生成请求。
- 复制主模型 API 配置包括 Base URL、Key 和选中的 Model ID。OpenCode V2 专用按钮生成 provider JSON，手动合并到配置后使用 `/connect` 填写密钥；不自动改写主模型或覆盖其他 provider。
- API 模型发现和 MCP 工具发现分别判断，不要求同时成功。账号数量来自上游 overview；单账号详细额度、服务条款、OAuth 与单账号测试继续使用上游后台。
- 无痕登录使用已安装 Edge 打开本地管理页，Google 授权由浏览器和上游完成；不保证 Google 接受每个账号的授权。

## 保留 v0.4.1 防闪烁修复与原位升级

v0.4.0 每约 5 秒自动检测时会禁用按钮并整窗重绘，检测结束再重绘；滚动时逐控件同步重绘。本版将自动检测与手动操作状态分离，状态不变时不再改写控件；批量布局、重入保护、背景与自绘按钮双缓冲，减少滚动及缩放闪烁。检测期间仍可复制配置；如果检测确实发现服务失效，则会更新状态并禁用相关按钮。

已有 v0.4.0 / v0.4.1 完整目录的用户：先关闭旧版并确认停止服务，将新版 `GeminiMCPManager.exe` 替换原目录中的同名文件（建议备份旧 EXE）；不替换 gateway、runtime 和 bridge，不删除 `%LOCALAPPDATA%\GeminiMCPManager`。账号、密钥及已写入的 Agent 配置保持原位置。独立 EXE 不是完整便携包，必须放在原目录中。新 EXE 由 Linux 交叉编译，未签名、未做 Windows 11 实机验收；可优先使用 GitHub Actions 通过后生成的完整包。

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
- 复制的主模型 API 配置包含类型、Base URL、Key、Model ID，需分别填入支持 OpenAI 兼容接口的客户端。

### 安全与限制

这是本机个人便携版，默认只监听 `127.0.0.1`，不对局域网、WSL、容器或远程云 Agent 自动开放。上游 loopback 模式免管理密码（单用户使用假设），本机其他能够访问该地址的进程也能访问管理接口。请勿在多人共享、不可信进程或公网环境使用此版，不要做端口转发。MCP 和模型 API 仍保留 Bearer 验证。软件不保存第二份密钥，自动复用名为 `Gemini MCP Manager` 的上游密钥；若撤销它，自动检测可能生成替代密钥，请更新 Agent 配置。用户可在上游管理台撤销其他密钥。复制操作会把明文密钥放进 Windows 剪贴板，可能被剪贴板历史记录保存。

上游为非官方互操作项目；Google 可能调整接口、授权、额度或限制。请阅读上游免责声明与 OAuth 授权范围，确认只使用本人有权使用的账号。GUI 自动自检仅验证本地 API 模型列表、MCP 握手及工具发现，不证明真实 Gemini 推理成功；可主动点击测试模型或在上游管理台做单账号测试。

## GitHub 构建（只需仓库维护者操作）

将源码 ZIP 解压到新的 GitHub 仓库根目录，包括隐藏的 `.github/workflows/windows.yml`。推送后自动运行 `Build Windows portable app`，也可在 Actions 页面手动运行。手动输入 `upstream_ref` 可锁定上游 commit；默认 main，在每次构建后通过 `BUILDINFO.txt` 记录实际 commit、上游版本、Node 版本及校验值。为可重复构建，后续应指定同一 commit；Node 24 采用构建时最新补丁版，也会记录实际版本。

CI 下载上游源码、官方 Node 24 Windows x64 ZIP，校验官方 SHA256（经 HTTPS 获取，不等价于独立签名审计）。Go 仅使用标准库，`CGO_ENABLED=0`，Win32 GUI 和 stdio 两个 EXE 均由 Go 生成。Gemini App2API 仍沿用原打包方式；新增 Antigravity 扩展通过 `npm ci --ignore-scripts --include=dev`、`npm run build`、`npm test` 构建，保留 ASAR 等必要 devDependency 及许可证，并运行随包 Node 的 CLI 检查。`addon_ref` 可指定扩展提交，默认 main，实际提交记录在 BUILDINFO。打包后自动启动真实随包网关，以临时独立数据目录测试 admin session、API key 创建与复用、MCP initialize、tools/list 及 /v1/models；不调用真实 Google 模型、不使用账号。失败时 workflow 不发布正常 artifact，检查 `build-diagnostics` 及日志。

## 常见问题

- **端口被占用**：关闭旧版网关或占用 18989 的程序，再点启动。若授权回调失败，检查 18765 是否被其他程序占用，或根据上游网页提示完成授权。
- **启动失败 / STATE_LOCK_UNAVAILABLE**：先检查 CI 的实际 smoke 测试与 Node 版本。不要手动删除状态锁，避免数据损坏。
- **复制按钮灰色**：完成 Google 登录、账号测试，检查 MCP 开关和状态提示。登录不代表模型一定有额度。
- **Google 页面拒绝或授权失效**：依照 Google/上游提示处理，不能通过本程序绕过访问限制。
- **需要远程 Agent 使用**：此版有意仅支持 Windows 本机；不要把地址 `127.0.0.1` 当公网地址。

## 许可证

桌面管理器及 Go bridge 使用本仓库 LICENSE；随包的上游 MIT LICENSE 和 Node.js LICENSE 保留在各自目录。未签名便携版，无安装器、自动更新和系统服务。关闭 Manager 后原网关停止；若已启动可选 IDE 代理，它独立运行，可在扩展菜单停止。

## Windows 11 界面（0.5.0）

- 采用原生 Win32 窗口、系统标题栏与 DWM 圆角，保留最大化、系统菜单和 Windows 窗口管理行为。
- 参照 [Microsoft Windows 设计指南](https://learn.microsoft.com/windows/apps/design/guidelines-overview) 实现 Fluent 风格卡片、Segoe UI Variable 字体、蓝色主操作、浅色/深色和系统高对比度色板。不是 WinUI 3 控件库；没有实现真实 Mica/Acrylic、系统强调色联动、完整动画和全部 UI Automation 模式。
- 使用 Per-Monitor V2 DPI 感知；窗口缩放和 DPI 变化时重新布局/创建字体，窄高窗口支持垂直滚动。Tab/Shift+Tab 移动焦点，Enter/Space 激活按钮；窗口可最小化。选择菜单使用 Win32 原生弹出菜单，支持键盘上下键及 Esc 取消。极窄屏幕或特殊辅助显示设置仍需要实机验证。
- 首屏重点：Google 登录、服务状态、MCP 地址、复制完整配置。复制反馈位于主按钮下方。其他通用接入方式在同一卡片底部；下方为 API 测试区和单个 Agent 选择面板。
- 不添加 WebView2、Windows App SDK、Fyne 或额外安装要求。保留原版内置 Node.js 与上游打包流程。
- GitHub Windows job 在打包之前执行 `TestNativeFluentWindow`（真实创建控件、状态、窗口尺寸、滚动与坐标检查，无需账号）。主题外观、屏幕阅读器、实际跨显示器与剪贴板需要 Windows 11 人工验收。见 `UI-ACCEPTANCE.md`。
