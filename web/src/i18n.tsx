import { createContext, useCallback, useContext, useState, type ReactNode } from "react";

// UI strings. Chinese is shown when the system language is Chinese; the
// sidebar switch overrides it (remembered on this device).
const en = {
  "nav.overview": "Overview",
  "nav.policies": "Policies",
  "nav.requests": "Requests",
  "nav.rules": "Rules",
  "nav.subscriptions": "Subscriptions",
  "nav.agents": "Agents",
  "nav.profile": "Profile",
  "state.running": "Running",
  "state.stopped": "Stopped",
  "state.offline": "Daemon offline",
  "offline.title": "Can't reach the Linker daemon",
  "offline.body": "Start it with {cmd}. This page reconnects by itself.",

  "ov.title": "Overview",
  "ov.listening": "Proxy listening on {addr}",
  "ov.stopped": "The proxy core is stopped",
  "ov.on": "Linker is on",
  "ov.off": "Linker is off",
  "ov.summary": "{nodes} nodes · {groups} policy groups",
  "ov.startHint": "Start to route traffic through your rules",
  "ov.start": "Start",
  "ov.stop": "Stop",
  "ov.mode": "Mode",
  "ov.mode.rule": "Rule",
  "ov.mode.global": "Global",
  "ov.mode.direct": "Direct",
  "ov.mode.rule.hint": "Each site follows your rules",
  "ov.mode.global.hint": "Everything goes through the proxy",
  "ov.mode.direct.hint": "Nothing goes through the proxy",
  "ov.sysproxy": "System proxy",
  "ov.sysproxy.hint": "Apps that follow system settings use Linker",
  "ov.upload": "Upload",
  "ov.download": "Download",
  "ov.connections": "Connections",
  "ov.groups": "Policy groups",
  "ov.testAll": "Test all",
  "ov.where": "Where does it go?",
  "ov.whereHint": "Check which rule and node a site or app would use. Agents ask the same with {cmd}.",
  "ov.app": "App (optional)",
  "ov.check": "Check",
  "ov.matched": "matched {rule}",
  "ov.modeOnly": "{mode} mode",
  "ov.uncertain": "{n} earlier rule(s) (GEOIP / GEOSITE / RULE-SET) are only checked live",

  "start.title": "Get started",
  "start.body": "Linker needs at least one node (a proxy server) before it can route traffic.",
  "start.step1": "Add nodes",
  "start.step1.body": "Paste share links (vless, vmess, ss, trojan, hy2, tuic) or Clash YAML.",
  "start.step2": "Or add a subscription",
  "start.step2.body": "Your provider's link. Nodes stay up to date by themselves.",
  "start.step3": "Turn Linker on",
  "start.step3.body": "Press the power button. Linker sets the system proxy for you.",
  "start.paste": "Paste links",
  "start.sub": "Add subscription",

  "pol.title": "Policies",
  "pol.subtitle": "Pick a node per group, or let auto groups pick the fastest",
  "pol.import": "Import nodes",
  "pol.test": "Test",
  "pol.members": "{n} members",
  "pol.empty": "No policy groups yet",
  "pol.emptyBody": "Import nodes or add a subscription to get started.",
  "pol.allNodes": "All nodes",
  "pol.builtin": "built-in",
  "pol.group": "group",
  "pol.needStart": "Turn Linker on to test latency",
  "pol.search": "Search nodes",
  "pol.sort": "Fastest first",
  "group.select": "manual",
  "group.url-test": "auto",

  "imp.title": "Import nodes",
  "imp.body": "Paste share links (vless, vmess, ss, trojan, hy2, tuic), a base64 list or Clash YAML.",
  "imp.preview": "Preview",
  "imp.import": "Import",
  "imp.found": "{n} node(s) ({format})",
  "imp.skipped": "skipped {item}: {reason}",

  "req.title": "Requests",
  "req.subtitle": "Live connections: which app, which rule, which node",
  "req.filter": "Filter by host, app or node",
  "req.closeAll": "Close all",
  "req.empty": "No open connections",
  "req.emptyOff": "Turn Linker on to see live connections.",
  "req.emptyOn": "Browse something — connections show up here as they happen.",
  "req.host": "Host",
  "req.app": "App",
  "req.rule": "Rule",
  "req.route": "Route",
  "req.traffic": "Traffic",
  "req.age": "Age",
  "req.close": "Close connection",

  "rules.title": "Rules",
  "rules.subtitle": "Checked top to bottom; the first match wins",
  "rules.add": "Add to top",
  "rules.type": "Type",
  "rules.value": "Value",
  "rules.policy": "Policy",
  "rules.remove": "Remove rule",

  "sub.title": "Subscriptions",
  "sub.subtitle": "Node lists from your providers, refreshed automatically",
  "sub.add": "Add",
  "sub.updateAll": "Update all",
  "sub.empty": "No subscriptions",
  "sub.emptyBody": "Add your provider's subscription link. Clash, base64 and plain link lists all work.",
  "sub.line": "{nodes} nodes · updated {ago}",
  "sub.every": "every {interval}",
  "sub.never": "never",
  "sub.justNow": "just now",
  "sub.min": "{n} min ago",
  "sub.hour": "{n} h ago",
  "sub.day": "{n} d ago",
  "sub.addTitle": "Add subscription",
  "sub.name": "Name",
  "sub.url": "URL",
  "sub.group": "Add nodes to group",
  "sub.addUpdate": "Add and update",
  "sub.nodesResult": "{name}: {n} nodes",

  "ag.title": "Agents",
  "ag.subtitle": "Claude Code, Codex and scripts drive Linker through the CLI, MCP and local API",
  "ag.built": "Built for agents",
  "ag.try": "Try it",
  "ag.mcp": "Connect Claude Code",
  "ag.mcpBody": "Add Linker as an MCP server; your agent gets tools to check status, test and switch nodes, explain routes and edit rules.",

  "prof.title": "Profile",
  "prof.revert": "Revert",
  "prof.check": "Check",
  "prof.save": "Save",
  "prof.valid": "Profile is valid",
  "prof.reloaded": "core reloaded",

  "lang": "中文",
};

type Key = keyof typeof en;

const zh: Record<Key, string> = {
  "nav.overview": "概览",
  "nav.policies": "策略",
  "nav.requests": "请求",
  "nav.rules": "规则",
  "nav.subscriptions": "订阅",
  "nav.agents": "Agent",
  "nav.profile": "配置文件",
  "state.running": "运行中",
  "state.stopped": "已停止",
  "state.offline": "守护进程未连接",
  "offline.title": "连接不到 Linker 守护进程",
  "offline.body": "用 {cmd} 启动它，本页会自动重连。",

  "ov.title": "概览",
  "ov.listening": "代理地址 {addr}",
  "ov.stopped": "代理内核未启动",
  "ov.on": "Linker 已开启",
  "ov.off": "Linker 已关闭",
  "ov.summary": "{nodes} 个节点 · {groups} 个策略组",
  "ov.startHint": "开启后，流量按你的规则分流",
  "ov.start": "开启",
  "ov.stop": "关闭",
  "ov.mode": "模式",
  "ov.mode.rule": "规则",
  "ov.mode.global": "全局",
  "ov.mode.direct": "直连",
  "ov.mode.rule.hint": "每个网站按规则走",
  "ov.mode.global.hint": "所有流量都走代理",
  "ov.mode.direct.hint": "所有流量都不走代理",
  "ov.sysproxy": "系统代理",
  "ov.sysproxy.hint": "遵循系统设置的 App 会经过 Linker",
  "ov.upload": "上传",
  "ov.download": "下载",
  "ov.connections": "连接",
  "ov.groups": "策略组",
  "ov.testAll": "全部测速",
  "ov.where": "它会走哪条线？",
  "ov.whereHint": "输入网站或 App，看它会命中哪条规则、走哪个节点。Agent 用 {cmd} 问同样的问题。",
  "ov.app": "App（可选）",
  "ov.check": "查询",
  "ov.matched": "命中 {rule}",
  "ov.modeOnly": "{mode} 模式",
  "ov.uncertain": "前面有 {n} 条规则（GEOIP / GEOSITE / RULE-SET）只能在实际连接时判断",

  "start.title": "开始使用",
  "start.body": "Linker 至少需要一个节点（代理服务器）才能分流。",
  "start.step1": "添加节点",
  "start.step1.body": "粘贴分享链接（vless、vmess、ss、trojan、hy2、tuic）或 Clash 配置。",
  "start.step2": "或者添加订阅",
  "start.step2.body": "填入服务商给你的订阅链接，节点会自动更新。",
  "start.step3": "打开 Linker",
  "start.step3.body": "点电源按钮，Linker 会自动设置系统代理。",
  "start.paste": "粘贴链接",
  "start.sub": "添加订阅",

  "pol.title": "策略",
  "pol.subtitle": "为每个策略组挑节点，或让自动组挑最快的",
  "pol.import": "导入节点",
  "pol.test": "测速",
  "pol.members": "{n} 个成员",
  "pol.empty": "还没有策略组",
  "pol.emptyBody": "导入节点或添加订阅后就能开始。",
  "pol.allNodes": "全部节点",
  "pol.builtin": "内置",
  "pol.group": "策略组",
  "pol.needStart": "打开 Linker 后才能测速",
  "pol.search": "搜索节点",
  "pol.sort": "按延迟排序",
  "group.select": "手动",
  "group.url-test": "自动",

  "imp.title": "导入节点",
  "imp.body": "粘贴分享链接（vless、vmess、ss、trojan、hy2、tuic）、base64 列表或 Clash YAML。",
  "imp.preview": "预览",
  "imp.import": "导入",
  "imp.found": "{n} 个节点（{format}）",
  "imp.skipped": "跳过 {item}：{reason}",

  "req.title": "请求",
  "req.subtitle": "实时连接：哪个 App、命中哪条规则、走哪个节点",
  "req.filter": "按域名、App 或节点筛选",
  "req.closeAll": "全部断开",
  "req.empty": "没有活动连接",
  "req.emptyOff": "打开 Linker 后可以看到实时连接。",
  "req.emptyOn": "随便上个网，连接会实时出现在这里。",
  "req.host": "域名",
  "req.app": "App",
  "req.rule": "规则",
  "req.route": "线路",
  "req.traffic": "流量",
  "req.age": "时长",
  "req.close": "断开连接",

  "rules.title": "规则",
  "rules.subtitle": "从上往下匹配，第一条命中的生效",
  "rules.add": "添加到最前",
  "rules.type": "类型",
  "rules.value": "值",
  "rules.policy": "策略",
  "rules.remove": "删除规则",

  "sub.title": "订阅",
  "sub.subtitle": "服务商提供的节点列表，自动更新",
  "sub.add": "添加",
  "sub.updateAll": "全部更新",
  "sub.empty": "还没有订阅",
  "sub.emptyBody": "填入服务商的订阅链接。Clash、base64 和普通链接列表都支持。",
  "sub.line": "{nodes} 个节点 · {ago}更新",
  "sub.every": "每 {interval}",
  "sub.never": "从未",
  "sub.justNow": "刚刚",
  "sub.min": "{n} 分钟前",
  "sub.hour": "{n} 小时前",
  "sub.day": "{n} 天前",
  "sub.addTitle": "添加订阅",
  "sub.name": "名称",
  "sub.url": "订阅链接",
  "sub.group": "节点加入策略组",
  "sub.addUpdate": "添加并更新",
  "sub.nodesResult": "{name}：{n} 个节点",

  "ag.title": "Agent",
  "ag.subtitle": "Claude Code、Codex 和脚本通过 CLI、MCP 和本地 API 操作 Linker",
  "ag.built": "为 Agent 设计",
  "ag.try": "试试这些命令",
  "ag.mcp": "接入 Claude Code",
  "ag.mcpBody": "把 Linker 加为 MCP 服务器，agent 就能查看状态、测速切换节点、解释线路、修改规则。",

  "prof.title": "配置文件",
  "prof.revert": "还原",
  "prof.check": "检查",
  "prof.save": "保存",
  "prof.valid": "配置有效",
  "prof.reloaded": "内核已重载",

  "lang": "English",
};

type Lang = "en" | "zh";
const dicts: Record<Lang, Record<Key, string>> = { en, zh };

function detect(): Lang {
  try {
    const saved = localStorage.getItem("linker.lang");
    if (saved === "en" || saved === "zh") return saved;
  } catch {
    // storage unavailable
  }
  return navigator.language.toLowerCase().startsWith("zh") ? "zh" : "en";
}

export type T = (key: Key, vars?: Record<string, string | number>) => string;

const Ctx = createContext<{ lang: Lang; t: T; toggle: () => void }>({ lang: "en", t: (k) => k, toggle: () => {} });

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLang] = useState<Lang>(detect);
  const t = useCallback<T>(
    (key, vars) => {
      let s = dicts[lang][key] ?? en[key] ?? key;
      if (vars) for (const [k, v] of Object.entries(vars)) s = s.split(`{${k}}`).join(String(v));
      return s;
    },
    [lang],
  );
  const toggle = useCallback(() => {
    setLang((l) => {
      const next = l === "zh" ? "en" : "zh";
      try {
        localStorage.setItem("linker.lang", next);
      } catch {
        // storage unavailable
      }
      return next;
    });
  }, []);
  return <Ctx.Provider value={{ lang, t, toggle }}>{children}</Ctx.Provider>;
}

export const useT = () => useContext(Ctx);
