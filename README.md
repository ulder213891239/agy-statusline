# agy-statusline

[Antigravity CLI](https://antigravity.google/) (`agy`) 的自定义状态栏——原生状态栏不显示 token 用量，本项目补上。

```
Gemini 4 Neon (High) │ ctx 48.2k/1.0M 4.6% │ in 48.5k out 3.7k │ cache r20.9k w0 │ wk 77% 4d20h │ skills 0 rules 1
```

## 显示内容

| 段 | 含义 |
|---|---|
| 模型名 | `model.display_name`，effort 未体现在名字里时补 `[low]` 等 |
| `ctx` | 上下文占用：当前量 / 窗口大小 / `used_percentage` |
| `in` / `out` | 会话累计输入 / 输出 token |
| `cache r/w` | 最近调用缓存：`r`=cache_read 命中，`w`=cache_creation 写创建 |
| `$` | `cost.total_usd` 估算成本 |
| `wk` | 周额度剩余 % + 重置倒计时（`{provider}-weekly` bucket；多存活桶显示 `wk·gemini` 前缀；满额零倒计时的占位桶不显示） |
| `skills` / `rules` | 按 agy customization 约定扫盘计数（`.agents/`、`.agent/`、`~/.gemini/config/` 等） |
| `agents` `plugins` `hooks` `mcp` | 同套约定，非零才显示 |

## 安装

### 1. 放二进制（推荐）或脚本

```bash
# 自行编译（跨平台，Go 1.20+）
go build -o statusline statusline.go   # macOS/Linux
go build -o statusline.exe statusline.go # Windows

# 免编译方案：直接用 statusline.js（需要 node）
```

放到 `~/.gemini/antigravity-cli/`（Windows 即 `C:\Users\<你>\.gemini\antigravity-cli\`）。

### 2. 配置 `~/.gemini/antigravity-cli/settings.json`

见 `settings.example.json`：

- `command`：Windows 指 `.exe` 全路径；macOS/Linux 可写 `~/.gemini/antigravity-cli/statusline`；用 JS 版就写 `node <路径>/statusline.js`
- `stack_with_default: true` = 自定义行叠在原生状态栏下方；删掉则替换原生栏

agy 每帧（≤300ms）经 `cmd /c`（Windows）/ `sh -c`（Unix）跑一次命令，把会话 JSON 喂 stdin，读 stdout 当状态栏。二进制版实测 ~22ms/帧，node 版 ~74ms。

### 3. 生效

重启 `agy`，或会话内 `/statusline enable`。

## 代理包装：`agyb.sh`

`agy.exe` 是 Go 程序，**不读 Windows 系统代理（WinINet）**，只认 `HTTP_PROXY`/`HTTPS_PROXY`——裸跑直连 Google 会超时（`loadCodeAssist ... i/o timeout` → `plan model not specified`）。macOS/Linux 若也需要代理同理。

`agyb.sh` 在进程内注入代理变量再拉起 `agy`（已设置的不覆盖），并自动加 `--dangerously-skip-permissions`：

```bash
echo 'source /path/to/agyb.sh' >> ~/.bashrc   # 或把函数体直接拷进 ~/.bashrc
agyb            # = agy --dangerously-skip-permissions
agyb acp        # 参数透传，flag 自动追加
```

需要 bash 环境：macOS/Linux 原生，Windows 用 Git Bash。只用 PowerShell/cmd 的等价写法：

```powershell
$env:HTTP_PROXY="http://127.0.0.1:7890"; $env:HTTPS_PROXY="http://127.0.0.1:7890"; agy
```

改脚本里的 `7890` 为你的代理端口。

注意 `export` 会留在当前 shell——跑一次 `agyb` 后同窗口裸 `agy` 也通。

## 新手速查：agy 的几个关键机制

这些是本项目开发中实测/翻 changelog 确认的、文档里不好找的点。

### statusLine 机制（本项目依赖的）

- 配置在 `~/.gemini/antigravity-cli/settings.json`（**注意是 `antigravity-cli` 子目录，不是 `~/.gemini/` 根下的 `settings.json`**，后者是另一份认证配置）。
- agy 每帧（节流 ≤300ms）经 `cmd /c`（Windows）/ `sh -c`（Unix）跑你的命令，会话 JSON 喂 **stdin**，**stdout** 当状态栏。多行输出、ANSI 颜色都支持。
- 命令单次 >5s 被杀；**连续失败 30 次本次会话停用**（`⚠ Statusline disabled after 30 consecutive failures`）——所以脚本必须静默容错，别抛错。
- `stack_with_default: true` 叠在原生栏下，不加则替换原生栏（原生栏有模型/步骤/计时器，建议保留）。
- 冷启动成本是主要开销：node ~74ms vs 编译型 ~22ms。payload 里没给的字段（skills/rules）脚本可以自己扫文件系统，本项目就是这么干的。

### stdin JSON 常用字段

`model{id,display_name,effort}`、`context_window{context_window_size,used_percentage,total_input/output_tokens,current_usage{cache_read,cache_creation}}`、`quota{<provider>-<窗口>: remaining_fraction,reset_in_seconds,disabled}`、`cost{total_usd}`、`workspace{project_dir}`、`agent_state`、`terminal_width`。

坑：`context_window_size` 首轮前是 0；`model`/`quota` 未就绪是 `null`/缺字段；`{provider}-weekly` 里满额零倒计时的桶是没启用的占位符。

### Windows 专属的坑

- **代理**：`agy.exe` 是 Go 程序，只认 `HTTP_PROXY`/`HTTPS_PROXY`，不读系统代理（WinINet）。直连症状 = 全链路 `i/o timeout` → `failed to construct executor: plan model not specified`。
- **粘贴**：`Ctrl+V` 被终端拦截，用 **`Alt+V`**（agy 专用键）；或走终端自身粘贴（`Ctrl+Shift+V` / 右键 / `Shift+Insert`），走 bracketed paste 会折叠成 `[Pasted text #N]`。
- settings.json 路径别写引号反斜杠踩坑：指 `.exe`/`.cmd` 全路径最稳。

### 内置命令速查

`/statusline`（开/关/删自定义栏）、`/usage` `/quota`（额度详情）、`/context`（上下文占用+压缩阈值）、`/model`（模型+Orchestrator 的 Planner/Executor 配置）、`agy changelog`（版本变更，排障先翻它）。

### customization 目录约定（skills/rules 那段按它扫的）

| 类型 | 项目内 | 全局 |
|---|---|---|
| skills | `.agents/skills/<名>/SKILL.md`（兼容 `.agent/`） | `~/.gemini/config/skills/`、CLI 独有 `~/.gemini/antigravity-cli/skills/`、`~/.gemini/skills/` |
| rules | `AGENTS.md`、`GEMINI.md`、`.agents/rules/*.md` | `~/.gemini/AGENTS.md` 等、`~/.gemini/config/rules/*.md` |
| agents | `.agents/agents/*.md` 或 `<名>/agent.md` | `~/.gemini/config/agents/` |
| plugins / hooks / mcp | `.agents/plugins/`、`hooks.json`、`mcp_config.json` | `~/.gemini/config/` 同构 |

## 备注

- Windows 下 `Ctrl+V` 常被终端拦截，agy 的粘贴键是 **`Alt+V`**（或终端自身的 `Ctrl+Shift+V` / 右键）。
- macOS/Linux 同理可用：`statusLine.command` 走 `sh -c`，`agyb` 函数原生就是 bash。
