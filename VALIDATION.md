# v0.4.0 复核与验证报告

构建环境：Linux amd64，Go 1.23.2；目标 Windows x64。基于本次会话提供的 v0.3.0 ZIP 修改，而非重新获取上游源码。

## 本次实测通过

| 检查 | 结果 |
|---|---|
| gofmt -l cmd | 无未格式化文件 |
| go test -count=1 ./... | PASS |
| go vet ./... | PASS |
| go test -race -count=1 ./... | PASS |
| GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./cmd/... | PASS |
| Windows GUI（-H=windowsgui）与 stdio Bridge 交叉编译 | PASS |
| Windows 原生 UI 测试 EXE 编译 | PASS；未执行 |
| GitHub Actions YAML 解析 | PASS |
| Go 测试覆盖率 | Manager 73.3%，Bridge 71.9%（Linux 执行，不含 Windows 专用 GUI 分支） |

新增测试：8 种配置生成，HTTP Header / stdio 路径与 Unicode，6 种标准 JSON 合并与原始字节恢复，重复执行，同名冲突，重复 JSON 键，非法 JSON、UTF-8、非对象，其他服务与精确数字保留，Codex 非空 TOML 拒写，Harness 私有文件拒写，OpenCode V1 检测，外部改动拒绝恢复，新文件恢复删除，候选路径与自定义根目录，以及配置状态判断。

既有测试：模拟 admin/MCP 握手、密钥、网络重定向及桥接协议、取消、并发、布局几何与 DPI 缩放；Windows 原生控件测试增加八款客户端按钮状态检查。

## 未验证 / 限制

- 无 Windows 实机，本次不能运行 Windows GUI、文件选择器、系统主题、原生控件测试或实际 Windows 文件替换测试；GitHub Windows Runner 会运行所有 Go 测试。
- 当前环境无外部下载能力，未实际克隆/启动上游 Gateway，未执行 PowerShell 打包、官方 Node 下载、CI 上游 smoke test，也未运行 GitHub Actions。原有 CI 构建与自检门槛保留。
- 无 Google 账号、无第三方客户端实机：未验证 OAuth、Gemini 真实生成、8 客户端实际连接与加载。MCP 网关自检不代表客户端已连接。
- 6 款标准 JSON 客户端支持路径确认后的安全合并；Codex 支持新建/空文件，非空 TOML 仅复制配置（除完全一致的已生成文件）；Harness 桌面版仅复制配置与 Settings 引导。OpenCode 按 V2 文档生成，旧 V1 需要手动配置。JSONC 含注释或尾逗号时拒写。
- 检测的是配置文件而非应用安装状态；非默认路径可手选但不持久化。恢复仅在安装后文件未变时执行。无法保证其他应用并发写入不产生竞态，必须先关闭目标客户端。
- Windows 11 Fluent 风格 Win32，不是 WinUI 3；UI 人工验收、代码签名、Mica 等仍未完成。详见 UI-ACCEPTANCE.md。
- 仅本机服务；管理员免密码 loopback 与明文客户端密钥/备份风险沿用 v0.3.0，适用于可信个人 Windows 账号。备份可能包含第三方密钥，不可公开。
