# v0.5.0 源码复核与验证报告

基线：实际解压上一轮 v0.4.1 源码 ZIP，保留原版 Go bridge、内置 Node.js + 上游打包、账号数据目录及八款 MCP 客户端配置备份逻辑。

## 本轮审查

- GUI 原来为每个 Agent 创建独立一行及三组按钮；本版替换为一个原生弹出选择菜单、一组状态和三组操作按钮。总布局高度从 1502 DIP 降至 1090 DIP（另新增 API 区），Agent 面板高度从 772 降至 230 DIP。保持可滚动、主题、DPI、键盘焦点和双缓冲布局。选择时不创建或移动控件。
- v0.4.1 静默自动检测、状态差异更新和 GDI 双缓冲保持；后台 worker 串行执行，防止旧轮询覆盖手动停止结果。
- API 与 MCP 能力独立探测。新增认证模型列表请求、手动真实模型请求、90 秒超时与退出取消、HTTP 错误码及有界文本摘要；不自动重试生成。只接受有效文本响应为成功，不将协议就绪标为推理成功。模型测试使用上游当前路由，不承诺选定某个账号。
- 复制主模型 API 通用参数、OpenCode V2 provider 模板。保留八款 MCP 配置；不会直接修改现有 TOML、JSONC 或 Harness 内部设置。配置文件安全写入仍有外部并发修改的固有竞态，应退出目标客户端。
- Google 默认浏览器 / Edge InPrivate 打开管理后台，OAuth 不由 Manager 重新实现。账户数读取 overview，详细额度与单账号测试保留上游后台。
- 依据上游公开 README/API（https://github.com/ShawTim/gemini-app2api）与 OpenCode providers 文档（https://opencode.ai/docs/providers/）复核接口；容器 git ls-remote 因 DNS 失败，未能锁定或直接运行上游当前 commit。CI 默认 main，支持指定 ref，记录实际版本。

## 本轮实际执行（Linux x86_64，Go 1.23.2）

| 项目 | 状态 |
|---|---|
| gofmt / go test -count=1 ./... | PASS |
| go vet ./... | PASS |
| GOOS=windows GOARCH=amd64 go vet ./... | PASS |
| go test -race -count=1 ./... | PASS |
| 模拟 API 模型列表、重复 ID 过滤、认证头、真实请求体、中文响应、HTTP 502 前置条件错误、空响应、取消 | PASS |
| 紧凑 Agent 单面板布局与现有多尺寸布局测试 | PASS |
| 原有八款客户端配置、备份恢复与 bridge 测试 | PASS |
| Windows x64 GUI 与 bridge 交叉编译 | PASS |
| Windows 原生窗口回归测试交叉编译 | PASS（仅编译） |
| Linux 可执行测试覆盖率：manager 75.9%，bridge 71.9% | PASS（不包含 Windows 专用 GUI） |

## 尚未验证 / 发布门槛

- 没有 Windows 11 实机、Google 凭据、八款 Agent 或完整上游仓库运行环境；不宣称 Windows 视觉、防闪烁、无痕 OAuth 或真实模型端到端已通过。用户此前截图的 HTTP 200 是旧版本上游管理台的实测证据，不是本版验证。
- GitHub Windows job 在打包之前执行原生窗口测试，并在完整发布包启动上游后检查 admin session、key、MCP 和 `/v1/models`；不发起真实模型请求。必须由 GitHub 实际执行后确认结果。
- 未实现 Mica、WinUI 3、托盘、逐账号额度的桌面原生显示、八款主模型 API 专用自动安装；OpenCode V2 主模型配置为复制模板。详见 UI-ACCEPTANCE.md。
- EXE 未签名，仅作为旧版同目录替换试用，不是独立完整包；完整源码含所有 GitHub Actions 构建文件。
