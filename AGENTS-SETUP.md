# Agent 接入 · 0.6.1

Windows 本机使用。首先打开 Manager，完成 Google 登录与本地 MCP 自检。在「Agent 接入管理」中点击当前客户端名称的下拉选择按钮。8 个客户端均可生成带真实密钥的专用配置。配置文件存在不等于客户端已安装或已连接；以客户端实际工具列表和调用结果为准。

| Agent | 接入方式 | 用户级配置 / 操作 |
|---|---|---|
| Google Antigravity | Streamable HTTP | Customizations → Installed → MCP Servers → Copy Config File Path。程序检查已存在的 `.gemini/config/mcp_config.json` 与 `.gemini/antigravity/mcp_config.json` 候选；若无唯一候选，选择官方界面给出的实际文件。不要将 CLI 路径自动当作 App 路径。 |
| 腾讯 WorkBuddy | stdio | `%USERPROFILE%\.workbuddy\mcp.json` 候选；完全退出客户端后确认路径；新版本可在连接器管理界面确认。|
| DeepSeek Harness | Streamable HTTP | Settings → MCP，按下方字段新增；不修改内部文件。|
| Claude Code | Streamable HTTP | `%USERPROFILE%\.claude.json`，用户级 `mcpServers`。 |
| OpenAI Codex | Streamable HTTP | `%USERPROFILE%\.codex\config.toml`，或 `%CODEX_HOME%\config.toml`。新文件/空文件可自动写入；现有非空 TOML 使用复制专用段并手动合并。 |
| Cursor | Streamable HTTP | `%USERPROFILE%\.cursor\mcp.json`，用户级 `mcpServers`。 |
| OpenCode V2 | Streamable HTTP | `%USERPROFILE%\.config\opencode\opencode.json` 或 `.jsonc`，支持 `XDG_CONFIG_HOME`；有 `OPENCODE_CONFIG` 时手动选择。V2 的 `mcp.servers`。V1 与含注释/尾逗号 JSONC 需手动处理。 |
| Claude Desktop | stdio | `%APPDATA%\Claude\claude_desktop_config.json`，完全退出（包括托盘）后编辑。 |

## 一键接入与恢复

1. 完全退出目标 Agent，避免它在运行中覆盖配置。点击相应「一键接入」，确认显示的文件路径，或选择其他已存在的配置文件。
2. 程序仅合并自己的 `gemini` 条目，保留其他 JSON 键值。非标准 JSON、重复键、非对象、已有不同同名服务会拒绝写入；不能保证保留原 JSON 的空白、缩进、键顺序。OpenCode V1 的旧结构不自动合并。Codex 已有非空 TOML 不自动编辑（除完全一致的已生成文件）。
3. 修改前在 `%LOCALAPPDATA%\GeminiMCPManager\agent-backups` 保存原始字节（JSON 内 base64 编码，不是加密）与安装后 SHA256。该目录可能包含其他服务的密钥，请勿分享。写入采用同目录临时文件后替换；写入前再次检查原文件。无法完全排除外部进程同时写入的竞态，因此必须先关闭目标客户端。
4. 重启 Agent，在其 MCP 设置中确认 `gemini` 已连接并加载工具。Manager 的「检测连接」仅测试自身 Gateway，不模拟客户端。配置有密钥，务必不要提交到 GitHub。
5. 恢复时先关闭目标 Agent，再选择目标客户端并点击「恢复」并确认同一路径。如果文件从安装后发生任何字节变化，会拒绝自动恢复；此时可手动合并备份。若原文件不存在，恢复会删除本程序创建的文件。不能恢复客户端自身做的其他改动。恢复后重启客户端。

检测只基于已知候选路径、配置内容及恢复记录；不扫描进程、注册表或整块硬盘，不代表安装状态。手动选择的其他文件路径不持久化，需要恢复时再次选择同一路径。用户选择错误文件的风险由路径确认及扩展名、JSON 结构检查降低，但不能完全消除。

## DeepSeek Harness

点击「复制配置」获得 JSON 字段参考（不是保证可直接导入的完整配置文件）。在 Harness 的 MCP Settings 新增服务：

- `serverName`: `gemini`
- `transport`: `streamable-http`
- `url`: `http://127.0.0.1:18989/mcp`
- Header: `Authorization`，值 `Bearer <实际密钥>`（从专用配置或首页复制密钥）
- `toolCallTimeoutMs`: `330000`，如果当前设置界面支持

高级 Cordis 自定义 composition 用户可把这些字段放入 `name: '@deepseek-ai/dsh-mcp-client'` 的 `config`；不是整个 Harness 配置。桌面 Settings 管理自身状态，不建议直接编辑其数据库。

## OpenCode 版本区别

本版默认模板按当前 V2 文档使用 `mcp.servers.gemini`、`type: remote`、`oauth: false`、`protocol: legacy` 和 `timeout.execution`。旧 V1 客户端通常使用 `mcp.gemini`、`enabled: true`、数字毫秒 `timeout`，去掉 V2 的 `protocol` 与对象 `timeout`。如果未安装/未识别版本，请先确认客户端版本，不要将两种结构混用。

## 参考（本次复核）

- Antigravity: https://antigravity.google/docs/mcp/
- WorkBuddy: https://www.codebuddy.ai/docs/zh/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/MCP-Guide （路径候选参考 https://developer.cloud.tencent.com/article/2749462）
- DeepSeek Harness: https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/subsystems/mcp.md ; https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/mcp/mcp-client/README.md
- Claude Code: https://code.claude.com/docs/en/mcp
- Codex: https://developers.openai.com/codex/mcp
- Cursor: https://cursor.com/docs/mcp
- OpenCode: https://opencode.ai/docs/mcp-servers/ ; https://opencode.ai/docs/config/
- Claude Desktop: https://py.sdk.modelcontextprotocol.io/get-started/real-host/

所有客户端均尚未在本次环境进行实机验证。实际菜单/路径、版本兼容、客户端加载和调用由 Windows 用户验证；不声称完成全部八款客户端自动安装或认证。

## 主模型 API（与 MCP 独立）

在 Manager 的主模型 API 区选择模型并点击测试，确认有效响应后复制主模型配置。填入支持 OpenAI Chat Completions 兼容接口的客户端。Antigravity 桌面不能因此获得账号资格或恢复额度；MCP 不替换其主模型。

OpenCode V2：点击 OpenCode API，手动合并复制出的 `providers.gemini-local`，在 OpenCode `/connect` 选择该 provider，填入 Manager 密钥，然后选中 `gemini-local/<模型ID>`。模板使用官方 V2 `@opencode/ai/providers/openai-compatible` package；不自动修改现有 provider 或默认模型。V1 配置结构不同，不直接导入。文档：https://opencode.ai/docs/providers/ 。其他客户端是否可用自定义主模型地址请以实际版本为准；本版对八款客户端保留的是 MCP 专用配置，而非八款主模型 API 专用配置。

## Antigravity 主模型（非 MCP）

请阅读 [ANTIGRAVITY-SETUP.md](ANTIGRAVITY-SETUP.md)，这是可选的非官方扩展，不会自动安装。
