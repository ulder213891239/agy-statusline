// agy custom statusLine：读 stdin 的会话 JSON，输出单行状态。
// 由 settings.json 的 statusLine.command 驱动；失败静默退出，避免刷屏重试。
let raw = '';
process.stdin.on('data', (c) => (raw += c));
process.stdin.on('end', () => {
  try {
    const s = JSON.parse(raw || '{}');
    const cw = s.context_window || {};
    const GRAY = '\x1b[90m';
    const R = '\x1b[0m';

    const fmt = (n) =>
      n == null
        ? '--'
        : n >= 1_000_000
          ? (n / 1_000_000).toFixed(1) + 'M'
          : n >= 1_000
            ? (n / 1_000).toFixed(1) + 'k'
            : String(n);

    const parts = [];

    const m = s.model;
    if (m && (m.display_name || m.id)) {
      const name = m.display_name || m.id;
      parts.push(m.effort && !name.toLowerCase().includes(m.effort) ? `${name} [${m.effort}]` : name);
    }

    // context_window_size 为 0 表示未知（首轮响应前），不硬显示 0/0
    if (cw.context_window_size) {
      const used = Math.round((cw.context_window_size * (cw.used_percentage ?? 0)) / 100);
      const pct = cw.used_percentage != null ? ` ${cw.used_percentage.toFixed(1)}%` : '';
      parts.push(`ctx ${fmt(used)}/${fmt(cw.context_window_size)}${pct}`);
    }

    if (cw.total_input_tokens != null || cw.total_output_tokens != null) {
      parts.push(`in ${fmt(cw.total_input_tokens)} out ${fmt(cw.total_output_tokens)}`);
    }

    const usd = s.cost && s.cost.total_usd;
    if (usd != null) parts.push(`$${usd.toFixed(usd < 0.01 ? 4 : 2)}`);

    // quota：bucket id 形如 `{provider}-weekly`。过滤「满额+零倒计时」的未用占位桶；
    // 存活桶 >1 个时加 provider 前缀防重叠（如 周·gemini / 周·3p）
    const quota = s.quota || {};
    const weekly = Object.entries(quota).filter(
      ([id, q]) =>
        /week/i.test(id) &&
        !q.disabled &&
        q.remaining_fraction != null &&
        (q.remaining_fraction < 0.999 || (q.reset_in_seconds ?? 0) > 0)
    );
    for (const [id, q] of weekly) {
      const tag = weekly.length > 1 ? `wk·${id.split('-')[0]}` : 'wk';
      const sec = q.reset_in_seconds;
      const cd =
        !sec || sec <= 0
          ? ''
          : sec >= 86400
            ? ` ${Math.floor(sec / 86400)}d${Math.floor((sec % 86400) / 3600)}h`
            : ` ${Math.floor(sec / 3600)}h${Math.floor((sec % 3600) / 60)}m`;
      parts.push(`${tag} ${(q.remaining_fraction * 100).toFixed(0)}%${cd}`);
    }

    // skills/rules：JSON 无此字段，按 agy 发现约定扫文件系统
    const fs = require('fs');
    const path = require('path');
    const home = process.env.USERPROFILE;
    const proj = (s.workspace && (s.workspace.project_dir || s.workspace.current_dir)) || s.cwd;
    const seen = new Set();
    const skillNames = [];
    for (const base of [
      proj && `${proj}/.agents/skills`,
      proj && `${proj}/.agent/skills`,
      `${home}/.gemini/config/skills`,
      `${home}/.gemini/antigravity-cli/skills`,
      `${home}/.gemini/skills`,
    ]) {
      if (!base) continue;
      try {
        for (const d of fs.readdirSync(base, { withFileTypes: true })) {
          if (!d.isDirectory() || seen.has(d.name)) continue;
          if (fs.existsSync(path.join(base, d.name, 'SKILL.md'))) {
            seen.add(d.name);
            skillNames.push(d.name);
          }
        }
      } catch {}
    }
    let ruleCount = 0;
    const ruleFiles = [
      'AGENTS.md',
      'GEMINI.md',
      '.agents/AGENTS.md',
      '.agents/GEMINI.md',
      '.agent/AGENTS.md',
    ];
    for (const rel of ruleFiles) {
      if (proj && fs.existsSync(path.join(proj, rel))) ruleCount++;
    }
    for (const dir of [
      proj && `${proj}/.agents/rules`,
      proj && `${proj}/.agent/rules`,
      `${home}/.gemini/config/rules`,
    ]) {
      if (!dir) continue;
      try {
        ruleCount += fs.readdirSync(dir).filter((f) => f.endsWith('.md')).length;
      } catch {}
    }
    for (const rel of ['AGENTS.md', 'GEMINI.md', 'config/AGENTS.md', 'config/GEMINI.md']) {
      if (fs.existsSync(path.join(home, '.gemini', rel))) ruleCount++;
    }
    if (skillNames.length || ruleCount) {
      parts.push(`skills ${skillNames.length} rules ${ruleCount}`);
    }

    // agents / plugins / hooks / mcp：同套 customization 约定，非零才显示
    const extra = [];
    let agentCount = 0;
    let pluginCount = 0;
    let hookCount = 0;
    let mcpCount = 0;
    for (const scope of [proj && `${proj}/.agents`, proj && `${proj}/.agent`, `${home}/.gemini/config`]) {
      if (!scope) continue;
      try {
        for (const d of fs.readdirSync(`${scope}/agents`, { withFileTypes: true })) {
          if (d.isDirectory() ? fs.existsSync(`${scope}/agents/${d.name}/agent.md`) : d.name.endsWith('.md')) agentCount++;
        }
      } catch {}
      try {
        pluginCount += fs.readdirSync(`${scope}/plugins`, { withFileTypes: true }).filter((d) => d.isDirectory()).length;
      } catch {}
      if (fs.existsSync(`${scope}/hooks.json`)) hookCount++;
      try {
        mcpCount += Object.keys(JSON.parse(fs.readFileSync(`${scope}/mcp_config.json`, 'utf8')).mcpServers || {}).length;
      } catch {}
    }
    if (agentCount) extra.push(`agents ${agentCount}`);
    if (pluginCount) extra.push(`plugins ${pluginCount}`);
    if (hookCount) extra.push(`hooks ${hookCount}`);
    if (mcpCount) extra.push(`mcp ${mcpCount}`);
    if (extra.length) parts.push(extra.join(' '));

    const line = parts.join(`${GRAY} │ ${R}`);
    if (line) process.stdout.write(line);
  } catch {
    // 输出空串 = 本帧不画，agy 继续重试；不抛错防止计入 30 连败停用
  }
});
