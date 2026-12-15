# v0.6.0 验证记录

## 本次实际执行（Linux，Go 1.23.2）

| 检查 | 结果 |
|---|---|
| gofmt | 通过 |
| go test -count=1 -cover ./... | 通过：Manager 74.9%，Bridge 71.9%（不含 Windows 专用分支） |
| go vet ./... | 通过 |
| GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./... | 通过 |
| go test -race -count=1 ./... | 通过 |
| Windows x64 GUI 与 bridge 交叉编译 | 通过 |
| Windows x64 manager 原生测试程序交叉编译 | 通过，未运行 |
| 上游命令构造、无任意 shell、错误参数拒绝 | Go 测试通过 |
| 检查失败不执行安装、桌面/IDE 命令分离 | Go 模拟测试通过 |
| 模型 JSON 字段、密钥必填、不同模型 ID | Go 测试通过 |
| 安装文件路径类型、进程名称规则、输出限制、环境过滤 | Go 测试通过 |

## 源码复核

基于 v0.5.0 ZIP，不重写网关或原有 Agent 配置机制。新增模块 addon.go、addon_windows.go、addon_test.go。布局保持单列下拉选择面板，只增一行扩展菜单。使用上游文档与 deploy.mjs / ide.mjs / schemaValidator.ts / providers.ts 的公开内容核对命令和字段。安装先执行 check，随后检查常见进程；不主动终止进程。恢复由上游校验。进程检测不保证排除所有改名或后来启动的进程；用户必须完全退出客户端并避免在操作中重启或更新。未启用二进制补丁。不把 Google OAuth 凭证传入扩展；导入 JSON 只含网关密钥。代理 stdout 不展示，因为可能包含访问令牌。扩展安装期间正常窗口关闭被拦截；无法保证系统强制关机时的事务完整性。

## 尚未执行（不能标为通过）

- 本环境 GitHub DNS 不可达，无法克隆两个上游或安装扩展 npm 依赖；PowerShell 未安装。没有执行 Windows Actions、npm test、实际打包或随包上游 smoke。CI 设为失败即不发布正常包；默认跟随 main，成功后应锁定实际 commit。
- 未在 Windows 11 实机运行 GUI、安装/恢复真实 Antigravity App 或 IDE、验证备份、登录、模型选择器、流式响应或 Agent 工具调用。上游兼容性预检不等同于最终兼容。
- 未独立验证账号资格和额度行为，B/C 类账号的结果不能保证。非官方扩展可能影响账号、更新、签名与安全；未进行完整供应链/第三方依赖安全审计。
- 本次交付为可构建源码及未签名测试 EXE，不是完整已经打包验证的 Windows 发布包。需要 GitHub Actions 成功后下载完整包。旧目录只换 EXE 无法使用新增安装器。
