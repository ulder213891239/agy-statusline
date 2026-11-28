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

## Windows 代理：`agyp.cmd`

`agy.exe` 是 Go 程序，**不读 Windows 系统代理（WinINet）**，只认 `HTTP_PROXY`/`HTTPS_PROXY`——裸跑直连 Google 会超时（`loadCodeAssist ... i/o timeout` → `plan model not specified`）。

`agyp.cmd` 在进程内注入代理变量再拉起 `agy.exe`（已设置的不覆盖）。改脚本里的 `7890` 为你的代理端口：

```cmd
agyp            # = agy + 代理
agyp acp        # 参数透传
```

Git Bash 用户可在 `~/.bashrc` 里包函数，例：

```bash
agyb() {
  export HTTP_PROXY="${HTTP_PROXY:-http://127.0.0.1:7890}" \
         HTTPS_PROXY="${HTTPS_PROXY:-http://127.0.0.1:7890}" \
         NO_PROXY="${NO_PROXY:-localhost,127.0.0.1,::1}"
  command agy "$@" --dangerously-skip-permissions
}
```

注意 `export` 会留在当前 shell——跑一次 `agyb` 后同窗口裸 `agy` 也通。

## 备注

- Windows 下 `Ctrl+V` 常被终端拦截，agy 的粘贴键是 **`Alt+V`**（或终端自身的 `Ctrl+Shift+V` / 右键）。
- macOS/Linux 同理可用：`statusLine.command` 走 `sh -c`，`agyb` 函数原生就是 bash。
