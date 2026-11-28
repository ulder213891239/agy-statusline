# agyb：agy + 代理 + 免确认。source 进 ~/.bashrc（Git Bash / macOS / Linux 通用）
# 用法：agyb            = agy --dangerously-skip-permissions
#       agyb acp        = agy acp --dangerously-skip-permissions
# 代理端口按实际改（默认 127.0.0.1:7890）；已设过的环境变量不覆盖。
# 注意：export 会留在当前 shell，跑一次后同窗口裸 agy 也走代理。
agyb() {
  export HTTP_PROXY="${HTTP_PROXY:-http://127.0.0.1:7890}" \
         HTTPS_PROXY="${HTTPS_PROXY:-http://127.0.0.1:7890}" \
         NO_PROXY="${NO_PROXY:-localhost,127.0.0.1,::1}"
  echo "bypass已挂，实际执行：agy $* --dangerously-skip-permissions"
  command agy "$@" --dangerously-skip-permissions
}
