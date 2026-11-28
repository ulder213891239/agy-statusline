// agy custom statusLine：读 stdin 会话 JSON，输出单行状态。
// 与 statusline.js 同逻辑；编译型替代 node 冷启动，供 settings.json statusLine.command 调用。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const gray = "\x1b[90m"
const reset = "\x1b[0m"

type payload struct {
	Cwd     string `json:"cwd"`
	Model   *struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		Effort      string `json:"effort"`
	} `json:"model"`
	Workspace *struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`
	ContextWindow *struct {
		TotalInputTokens  *float64 `json:"total_input_tokens"`
		TotalOutputTokens *float64 `json:"total_output_tokens"`
		Size              float64  `json:"context_window_size"`
		UsedPct           *float64 `json:"used_percentage"`
		CurrentUsage      *struct {
			CacheCreate *float64 `json:"cache_creation_input_tokens"`
			CacheRead   *float64 `json:"cache_read_input_tokens"`
		} `json:"current_usage"`
	} `json:"context_window"`
	Quota map[string]struct {
		RemainingFraction *float64 `json:"remaining_fraction"`
		ResetInSeconds    *float64 `json:"reset_in_seconds"`
		Disabled          bool     `json:"disabled"`
	} `json:"quota"`
	Cost *struct {
		TotalUSD *float64 `json:"total_usd"`
	} `json:"cost"`
}

func fmtTok(n float64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", n/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", n/1_000)
	default:
		return fmt.Sprintf("%d", int(n))
	}
}

// countSkills 统计 dir 下含 SKILL.md 的子目录数，去重经 seen。
func countSkills(dir string, seen map[string]bool, names *[]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || seen[e.Name()] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); err == nil {
			seen[e.Name()] = true
			*names = append(*names, e.Name())
		}
	}
}

// countMd 统计 dir 直属 *.md 文件数（agy 不递归）。
func countMd(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			n++
		}
	}
	return n
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func main() {
	raw, _ := io.ReadAll(os.Stdin)
	var s payload
	if json.Unmarshal(raw, &s) != nil {
		return // 解析失败输出空串 = 本帧不画
	}

	var parts []string

	if s.Model != nil {
		name := s.Model.DisplayName
		if name == "" {
			name = s.Model.ID
		}
		if name != "" {
			if s.Model.Effort != "" && !strings.Contains(strings.ToLower(name), s.Model.Effort) {
				name += " [" + s.Model.Effort + "]"
			}
			parts = append(parts, name)
		}
	}

	if cw := s.ContextWindow; cw != nil && cw.Size > 0 {
		used := 0.0
		pct := ""
		if cw.UsedPct != nil {
			used = cw.Size * (*cw.UsedPct) / 100
			pct = fmt.Sprintf(" %.1f%%", *cw.UsedPct)
		}
		parts = append(parts, fmt.Sprintf("ctx %s/%s%s", fmtTok(used), fmtTok(cw.Size), pct))
		if cw.TotalInputTokens != nil || cw.TotalOutputTokens != nil {
			var in, out float64
			if cw.TotalInputTokens != nil {
				in = *cw.TotalInputTokens
			}
			if cw.TotalOutputTokens != nil {
				out = *cw.TotalOutputTokens
			}
			parts = append(parts, fmt.Sprintf("in %s out %s", fmtTok(in), fmtTok(out)))
		}
	} else if cw := s.ContextWindow; cw != nil && (cw.TotalInputTokens != nil || cw.TotalOutputTokens != nil) {
		var in, out float64
		if cw.TotalInputTokens != nil {
			in = *cw.TotalInputTokens
		}
		if cw.TotalOutputTokens != nil {
			out = *cw.TotalOutputTokens
		}
		parts = append(parts, fmt.Sprintf("in %s out %s", fmtTok(in), fmtTok(out)))
	}

	// 最近一次调用的缓存命中：r=cache_read（命中读取），w=cache_creation（写创建）
	if cw := s.ContextWindow; cw != nil && cw.CurrentUsage != nil {
		var cr, cc float64
		if cw.CurrentUsage.CacheRead != nil {
			cr = *cw.CurrentUsage.CacheRead
		}
		if cw.CurrentUsage.CacheCreate != nil {
			cc = *cw.CurrentUsage.CacheCreate
		}
		if cr > 0 || cc > 0 {
			parts = append(parts, fmt.Sprintf("cache r%s w%s", fmtTok(cr), fmtTok(cc)))
		}
	}

	if s.Cost != nil && s.Cost.TotalUSD != nil {
		usd := *s.Cost.TotalUSD
		if usd < 0.01 {
			parts = append(parts, fmt.Sprintf("$%.4f", usd))
		} else {
			parts = append(parts, fmt.Sprintf("$%.2f", usd))
		}
	}

	// quota：{provider}-weekly；过滤「满额+零倒计时」占位桶；多存活加 provider 前缀
	type wk struct {
		id   string
		frac float64
		sec  float64
	}
	var weekly []wk
	for id, q := range s.Quota {
		if q.Disabled || q.RemainingFraction == nil ||
			!strings.Contains(strings.ToLower(id), "week") {
			continue
		}
		sec := 0.0
		if q.ResetInSeconds != nil {
			sec = *q.ResetInSeconds
		}
		if *q.RemainingFraction >= 0.999 && sec <= 0 {
			continue
		}
		weekly = append(weekly, wk{id, *q.RemainingFraction, sec})
	}
	for _, w := range weekly {
		tag := "wk"
		if len(weekly) > 1 {
			tag = "wk·" + strings.SplitN(w.id, "-", 2)[0]
		}
		cd := ""
		if w.sec >= 86400 {
			cd = fmt.Sprintf(" %dd%dh", int(w.sec)/86400, int(w.sec)%86400/3600)
		} else if w.sec > 0 {
			cd = fmt.Sprintf(" %dh%dm", int(w.sec)/3600, int(w.sec)%3600/60)
		}
		parts = append(parts, fmt.Sprintf("%s %d%%%s", tag, int(math.Round(w.frac*100)), cd))
	}

	// skills/rules/agents/plugins/hooks/mcp：按 agy customization 约定扫盘
	home, _ := os.UserHomeDir()
	proj := s.Cwd
	if s.Workspace != nil {
		if s.Workspace.ProjectDir != "" {
			proj = s.Workspace.ProjectDir
		} else if s.Workspace.CurrentDir != "" {
			proj = s.Workspace.CurrentDir
		}
	}

	var skillNames []string
	seen := map[string]bool{}
	for _, base := range []string{
		filepath.Join(proj, ".agents", "skills"),
		filepath.Join(proj, ".agent", "skills"),
		filepath.Join(home, ".gemini", "config", "skills"),
		filepath.Join(home, ".gemini", "antigravity-cli", "skills"),
		filepath.Join(home, ".gemini", "skills"),
	} {
		countSkills(base, seen, &skillNames)
	}

	ruleCount := 0
	for _, rel := range []string{"AGENTS.md", "GEMINI.md",
		filepath.Join(".agents", "AGENTS.md"), filepath.Join(".agents", "GEMINI.md"),
		filepath.Join(".agent", "AGENTS.md")} {
		if exists(filepath.Join(proj, rel)) {
			ruleCount++
		}
	}
	for _, dir := range []string{
		filepath.Join(proj, ".agents", "rules"),
		filepath.Join(proj, ".agent", "rules"),
		filepath.Join(home, ".gemini", "config", "rules"),
	} {
		ruleCount += countMd(dir)
	}
	for _, rel := range []string{"AGENTS.md", "GEMINI.md",
		filepath.Join("config", "AGENTS.md"), filepath.Join("config", "GEMINI.md")} {
		if exists(filepath.Join(home, ".gemini", rel)) {
			ruleCount++
		}
	}
	if len(skillNames) > 0 || ruleCount > 0 {
		parts = append(parts, fmt.Sprintf("skills %d rules %d", len(skillNames), ruleCount))
	}

	var extra []string
	agentCount, pluginCount, hookCount, mcpCount := 0, 0, 0, 0
	for _, scope := range []string{
		filepath.Join(proj, ".agents"),
		filepath.Join(proj, ".agent"),
		filepath.Join(home, ".gemini", "config"),
	} {
		if entries, err := os.ReadDir(filepath.Join(scope, "agents")); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					if exists(filepath.Join(scope, "agents", e.Name(), "agent.md")) {
						agentCount++
					}
				} else if strings.HasSuffix(e.Name(), ".md") {
					agentCount++
				}
			}
		}
		if entries, err := os.ReadDir(filepath.Join(scope, "plugins")); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					pluginCount++
				}
			}
		}
		if exists(filepath.Join(scope, "hooks.json")) {
			hookCount++
		}
		if data, err := os.ReadFile(filepath.Join(scope, "mcp_config.json")); err == nil {
			var cfg struct {
				McpServers map[string]json.RawMessage `json:"mcpServers"`
			}
			if json.Unmarshal(data, &cfg) == nil {
				mcpCount += len(cfg.McpServers)
			}
		}
	}
	if agentCount > 0 {
		extra = append(extra, fmt.Sprintf("agents %d", agentCount))
	}
	if pluginCount > 0 {
		extra = append(extra, fmt.Sprintf("plugins %d", pluginCount))
	}
	if hookCount > 0 {
		extra = append(extra, fmt.Sprintf("hooks %d", hookCount))
	}
	if mcpCount > 0 {
		extra = append(extra, fmt.Sprintf("mcp %d", mcpCount))
	}
	if len(extra) > 0 {
		parts = append(parts, strings.Join(extra, " "))
	}

	if len(parts) > 0 {
		fmt.Print(strings.Join(parts, gray+" │ "+reset))
	}
}
