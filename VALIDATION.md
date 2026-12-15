# v0.6.2 验证报告 · OAuth 网络诊断

基于实际解压的 v0.6.1 源码增量修改。保留上游网关、账号数据、外观、Agent 及扩展；不修改 OAuth 请求、Google 资格、凭证存储或 TLS 安全策略。

## 实际验证（Linux, Go 1.23.2, Node 22.16.0）

| 项目 | 结果 |
|---|---|
| gofmt | 通过 |
| go test -count=1 -cover ./... | 通过；Manager 77.2%，Bridge 71.9%，不含 Windows 专用分支 |
| go vet ./... | 通过 |
| GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./... | 通过 |
| go test -race -count=1 ./... | 通过 |
| 空 OAuth POST、HTTP 400 错误白名单、拒绝重定向 | 本地模拟通过 |
| HTTP CONNECT 407、loopback 绕过代理、TLS 证书异常 | 本地模拟通过 |
| Node diagnostics_channel 观察器 | 2 项测试通过（模拟事件，验证不泄露 query/body/header/unknown code） |
| Go 最近 OAuth 记录白名单 | 通过 |
| Windows x64 GUI、Bridge 交叉编译 | 通过，PE32+ x86-64，GUI/console 子系统 |
| Windows 原生 GUI 测试程序交叉编译 | 通过，未执行 |
| GitHub Actions YAML 解析 | 通过，未执行 CI |

## 边界与待验证

- 公开上游文档确认 HTTPS_PROXY / HTTP_PROXY / NO_PROXY 支持 OAuth 与 native HTTP/2；本环境 DNS 无法解析 GitHub，完整上游仓库、实际安装版本及精确 OAuth 实现无法独立复核。因此把两个 token URL 当作诊断候选，未推断实际请求一定采用其中一个。
- 网络探测不发送凭证或生成请求，不等于真实 OAuth/续期或 native RPC 验证。HTTP/2 只表示探测目标协商；本地 /health 不等于 API/MCP 认证。
- Node 观察器只订阅标准诊断事件；未对真实网关的具体传输实现联调，也不读真实响应正文，所以不能报告实际 Google OAuth 错误正文中的 invalid_grant/invalid_client 等字段。只记录最近一次观察，可能是登录或续期；未知则显示未知。
- Windows 11 实机、关闭 TUN 后的真实 Google OAuth、Token 续期及 Gemini 模型调用均未执行。GitHub Actions 增加 Node 测试并保留既有 Windows GUI 和真实随包网关 smoke 门槛。上游及扩展的完整 PowerShell/npm 打包未执行。
- 交叉编译的升级包未签名，需基于已正常安装的 v0.6.1 便携版，覆盖 EXE 和两个网关脚本；单独 EXE 不提供实际 OAuth 观察器。
