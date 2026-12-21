# Antigravity 自定义模型（v0.6.3，实验性可选扩展）

使用 [vahapogut/antigravity-add-model](https://github.com/vahapogut/antigravity-add-model) 的独立 App 安装器及 IDE 适配器。非 Google 官方功能，会改变本机 Antigravity 的运行/路由方式，可能影响更新、签名、账号使用和安全。仅在你有权使用客户端和模型服务、同意相关条款的情况下启用；不改变资格检查、登录限制或供应商额度。默认不会安装扩展，不自动改动 Antigravity，不开启第二套 Google 账号池或可选 gateway，不启用语言服务器二进制补丁。

## 获取完整软件

使用 GitHub Actions 生成的完整便携 ZIP。新增 `addon/` 是上游源代码、编译产物、依赖与许可证；`runtime/node.exe` 两个上游共用。不能只换 GUI EXE 就获得扩展功能。独立 EXE 可在旧完整目录中测试原功能和复制 JSON；没有 addon 时扩展命令会明确拒绝。保持整个便携目录，勿移除或移动运行中的 IDE 代理所用文件。

## 独立 Windows App（Electron）

1. 在 Manager 中正常授权可使用 Gemini 服务的账号；选择 `gemini-helium`（或 `gemini-auto` 等实际列出的模型，见 README v0.6.3）并点击测试模型，确认成功。
2. 向下滚动到 Agent 接入管理，点击「Antigravity 主模型扩展 ▾」→「独立 App · 检查兼容性」。默认查找 `%LOCALAPPDATA%\Programs\antigravity\resources\app.asar`，也能手动选择实际 `app.asar`。查看上游输出中的版本、路径及兼容性。
3. 完全退出 Antigravity 与相关语言服务器。选择「独立 App · 安装扩展」，确认目标路径和风险。Go 再次运行上游 check，失败就不运行 apply；执行写操作前检查常见相关进程。不要同时启动客户端或更新程序。上游执行备份和安装，Manager 不自行编辑 ASAR 或备份文件。
4. 重新打开 Antigravity，确保可以正常登录并进入 Settings → Models & Usage（旧版为 Models）→ Custom Models → Import。
5. 在 Manager 选择「复制所选主模型的导入 JSON」，在 Import 粘贴。JSON 含真实本机密钥；不保存成明文文件、不提交给 GitHub。扩展负责校验及加密保存。相同模型会使用相同内部 ID，重复导入会更新该条目；请注意保存过的自定义设置可能被同名导入覆盖。其他模型不应被覆盖。
6. 在 Antigravity 中测试连接、保存，在原生模型选择器中选择 Local Gemini 对应模型。先做普通对话，再做自己控制的临时项目里的只读工具测试。两种测试都成功才算完成端到端验证。Manager 的测试只证明网关可用，不证明 Antigravity 工具调用可用。

模型 JSON 采用 `provider=custom`, `apiFormat=openai`, `apiUrl=http://127.0.0.1:18989/v1`, `externalModelName` 等字段。模型名称来自实际 `/v1/models`，超时 300000 毫秒，配置 maxRetries=0；上下文和输出能力由扩展默认值处理，必要时按真实模型能力修改 Advanced settings。未验证所有模型的流式输出、工具调用、多模态和上下文管理。

## IDE（VS Code-based）

IDE 与独立 App 不使用同一个安装入口。选择 IDE 检查 / 安装适配器；自动尝试 `%LOCALAPPDATA%\Programs\Antigravity IDE\resources\app\product.json`，找不到就手选。适配器会按上游版本规则改变设置及受支持的启动器。安装成功后点「IDE · 打开模型管理（启动代理）」，在浏览器模型管理器 Import 粘贴 JSON；再点「IDE · 启动已配置 IDE」。使用上游默认端口、默认 IDE 用户配置及默认模型存储；不支持自定义 profile/port/data-dir 的自动管理。Electron 和 Node 的凭证加密可能不同，需要重新输入密钥。浏览器管理器访问令牌由上游单次登录链接管理；Manager 不显示代理 stdout，不把 token 写入日志。

IDE 代理是独立上游进程。退出 Manager 不会自动停止它，但 Gemini API 会停止。需要结束时先退出 IDE，点击「IDE · 停止代理」。Manager 不按端口强杀其他程序，不安装系统服务。恢复 IDE 适配器不会自动停止代理，请单独停止。

## 恢复及更新

- 完全退出客户端与语言服务器。选择对应「恢复原版」，确认安装路径。上游会核验备份和当前安装状态，拒绝恢复不匹配的版本。不要自己删除备份/锁文件；上游可能保留原文件供人工恢复。独立版新版上游使用 `%LOCALAPPDATA%\antigravity-add-model` 存放备份，旧版本可能在 resources 内保存；IDE 备份由上游管理。保留备份直到恢复成功。
- 官方更新前建议先恢复原版、停止 IDE 代理。更新后重新检查兼容性。没有后台自动重新打补丁，也没有自动禁止官方更新。遇到未识别布局、进程检测失败、权限不足或二进制补丁要求时停止，不以管理员强制执行；按上游文档排查。
- 本版未验证 B 类账号能进入 Antigravity、C 类账号是否可以通过自定义模型完成 Agent 任务；服务端资格及限额仍适用。

## 上游参考（2026-12-15 检视公开文件）

- https://github.com/vahapogut/antigravity-add-model/blob/main/README.md
- https://github.com/vahapogut/antigravity-add-model/blob/main/docs/configuration.md
- https://github.com/vahapogut/antigravity-add-model/blob/main/docs/ide.md
- https://github.com/vahapogut/antigravity-add-model/blob/main/scripts/deploy.mjs
- https://github.com/vahapogut/antigravity-add-model/blob/main/scripts/ide.mjs
- https://github.com/vahapogut/antigravity-add-model/blob/main/src/schemaValidator.ts

当前环境无法克隆真实仓库，构建器默认 main，实际提交会写入 BUILDINFO。建议成功验收后锁定两个上游的 commit SHA。代码只经过本地 Go 侧验证；Windows 实机、上游 npm 测试、完整 ZIP 打包与真实模型路由待验证。
