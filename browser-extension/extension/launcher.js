const $ = id => document.getElementById(id);
let state;
let working = false;
async function request(op, payload = {}) {
  const result = await chrome.runtime.sendMessage({op, ...payload});
  if (!result?.ok) throw new Error(result?.error || '扩展连接失败，请重新打开启动器');
  return result.data;
}
function notice(text, bad = false) {
  $('notice').hidden = false; $('notice').textContent = text; $('notice').className = bad ? 'failure' : '';
}
function nodeOptions(select, value = '') {
  select.replaceChildren();
  select.add(new Option('请选择线路', ''));
  const nodes = [...(state.snapshot?.nodes || [])];
  if (value && !nodes.some(n => n.name === value)) nodes.unshift({name: value, label: `${value}（不可用）`});
  for (const node of nodes) select.add(new Option(node.label, node.name));
  select.value = value;
}
function label(node) {return state.snapshot?.nodes.find(n => n.name === node)?.label || node;}
function siteDialog(site) {
  $('siteForm').reset(); $('formError').textContent = '';
  $('dialogTitle').textContent = site ? '编辑网站' : '添加网站';
  $('siteId').value = site?.id || ''; $('siteName').value = site?.name || '';
  $('siteUrl').value = site?.url || ''; $('healthUrl').value = site?.healthUrl || '';
  $('siteCountry').value = site?.country || '';
  nodeOptions($('siteNode'), site?.node || state.config.node);
  $('siteDialog').showModal();
}
function render() {
  const cfg = state.config;
  $('profileTitle').textContent = cfg.enabled ? `${cfg.label} · 已绑定线路` : '为这个 Profile 固定一条线路';
  $('profileLabel').value = cfg.label;
  const active = cfg.enabled && state.snapshot?.running && !state.error;
  $('status').textContent = active ? 'Profile 线路已启用' : state.error ? '启动检查未就绪' : cfg.enabled ? 'Linker 未运行' : '尚未启用 Profile 线路';
  $('status').className = active ? 'pill on' : 'pill';
  nodeOptions($('routeNode'), cfg.node);
  for (const key of ['samples','timeout','maxMs','maxJitter']) $(key).value = cfg.policy[key];
  renderGuard();
  $('sites').replaceChildren();
  for (const site of cfg.sites) {
    const card = document.createElement('article'); card.className = 'site-card';
    const icon = document.createElement('div'); icon.className = 'site-icon'; icon.textContent = site.name.slice(0,1).toUpperCase();
    const title = document.createElement('h3'); title.textContent = site.name;
    const domain = document.createElement('p'); domain.className = 'site-domain'; domain.textContent = new URL(site.url).host;
    const binding = document.createElement('div'); binding.className = 'binding' + (site.node && cfg.node !== site.node ? ' mismatch' : '');
    binding.textContent = `${site.node ? label(site.node) : '尚未绑定线路'}${site.country ? ` · 要求 ${site.country} 出口` : ''}${site.node && cfg.node !== site.node ? ' · 当前线路不符' : ''}`;
    const actions = document.createElement('div'); actions.className = 'card-actions';
    const start = document.createElement('button'); start.className = 'launch'; start.textContent = '检查并打开';
    start.addEventListener('click', () => perform(async () => {
      start.textContent = '检查中…'; notice(`正在检查 ${site.name}：核对线路 → 连续 ${cfg.policy.samples} 次连接 → 核实浏览器出口。请稍候。`);
      const result = await request('launch', {id: site.id});
      notice(`${site.name} 已打开 · ${result.exit.country} ${result.exit.ip} · 平均 ${result.avgMs} ms · 波动 ${result.jitterMs} ms · ${result.samples.length} 次连接全部成功`);
    }));
    const edit = document.createElement('button'); edit.className = 'secondary edit'; edit.textContent = '编辑'; edit.addEventListener('click', () => siteDialog(site));
    const remove = document.createElement('button'); remove.className = 'delete'; remove.textContent = '移除'; remove.addEventListener('click', () => perform(async () => {await request('removeSite', {id:site.id});}));
    actions.append(start,edit,remove); card.append(icon,title,domain,binding,actions); $('sites').append(card);
  }
  if (!cfg.sites.length) {const p = document.createElement('p');p.className='empty';p.textContent='添加第一个网站，给它绑定一条线路。';$('sites').append(p);}
  if (state.error) notice(state.error, true);
}
function renderGuard() {
  const g = state.guard || {};
  $('guardEnabled').checked = state.config.guardEnabled;
  $('guardCount').textContent = `${g.count || 0} 个标签页`;
  $('guardStatus').textContent = state.config.guardEnabled ? `从启动器打开的页面及其子标签会持续检查；异常时先阻断新请求，再关页。${g.lastCheck ? ` 最近复核：${new Date(g.lastCheck).toLocaleTimeString()}` : ''}` : '当前仅做启动前检查，打开后的页面不会自动关页。';
  $('guardIncident').hidden = !g.incident;
  if (g.incident) $('guardIncident').textContent = `${new Date(g.incident.time).toLocaleTimeString()} · ${g.incident.names.join('、')} · ${g.incident.reason} · 已关闭 ${g.incident.closed}/${g.incident.requested} 个标签页${g.incident.blocked ? '' : '（阻断规则未能安装，已直接请求关页）'}`;
}
async function refresh() {state = await request('state'); render();}
async function perform(fn) {
  if (working) return;
  working = true;
  document.querySelectorAll('button').forEach(b => b.disabled = true);
  try {await fn();} catch (error) {notice(error.message, true);}
  finally {
    try {await refresh();} catch (error) {notice(error.message, true);}
    working = false; document.querySelectorAll('button').forEach(b => b.disabled = false);
  }
}
$('routeForm').addEventListener('submit', event => {
  event.preventDefault(); perform(async () => {const result = await request('activate', {node:$('routeNode').value,label:$('profileLabel').value});notice(result.message);});
});
$('deactivate').addEventListener('click', () => perform(async () => {notice((await request('deactivate')).message);}));
$('guardEnabled').addEventListener('change', () => perform(async () => {notice((await request('setGuard', {enabled:$('guardEnabled').checked})).message);}));
$('addSite').addEventListener('click', () => siteDialog());
$('cancelSite').addEventListener('click', () => $('siteDialog').close());
$('siteForm').addEventListener('submit', async event => {
  event.preventDefault(); if (working) return;
  const site = {id:$('siteId').value,name:$('siteName').value,url:$('siteUrl').value,healthUrl:$('healthUrl').value,node:$('siteNode').value,country:$('siteCountry').value};
  try {await request('saveSite', {site});$('siteDialog').close();notice('网站已保存');await refresh();}
  catch (error) {$('formError').textContent = error.message;}
});
$('policyForm').addEventListener('submit', event => {
  event.preventDefault(); perform(async () => {const policy = Object.fromEntries(['samples','timeout','maxMs','maxJitter'].map(key => [key, Number($(key).value)]));notice((await request('savePolicy', {policy})).message);});
});
refresh().catch(error => notice(error.message, true));
setInterval(async () => {
  if (working || document.hidden || !state) return;
  try {const latest = await request('state'); state.guard = latest.guard; renderGuard();} catch {}
}, 5000);
