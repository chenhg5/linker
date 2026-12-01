import {HOST, TRACE_URL, DEFAULT_POLICY, makeSite, parseTrace, assertBinding, assertProxy, assertExit, assertFresh} from './core.js';

let busy = false;
let initial;
let startupRestore = Promise.resolve();
async function config() {
  if (!initial) initial = (async () => {
    const saved = (await chrome.storage.local.get('config')).config;
    if (!saved) {
      await chrome.storage.local.set({config: {identity: `dia_${crypto.randomUUID().replaceAll('-', '')}`, label: '当前 Profile', enabled: false, node: '', proxy: null,
        policy: {...DEFAULT_POLICY}, sites: [
          makeSite({name: 'ChatGPT', url: 'https://chatgpt.com/'}),
          makeSite({name: 'Claude', url: 'https://claude.ai/'}),
          makeSite({name: 'Gemini', url: 'https://gemini.google.com/'}),
        ], generation: 0}});
    }
  })();
  await initial;
  return (await chrome.storage.local.get('config')).config;
}

function native(request) {
  return new Promise((resolve, reject) => {
    const port = chrome.runtime.connectNative(HOST);
    let settled = false;
    const timer = setTimeout(() => finish(new Error('本机检查超时，已拦截启动')), 90000);
    function finish(error, data) {
      if (settled) return;
      settled = true; clearTimeout(timer); port.disconnect();
      if (error) reject(error); else resolve(data);
    }
    port.onMessage.addListener(reply => {
      if (reply?.ok === true && reply.data) finish(null, reply.data);
      else finish(new Error(reply?.error || '本机检查器返回了无效结果'));
    });
    port.onDisconnect.addListener(() => {
      const error = chrome.runtime.lastError;
      if (!settled) finish(new Error(error?.message ? '本机连接组件不可用，请先运行安装包中的“安装本机组件.command”' : '本机连接中断，已拦截启动'));
    });
    try { port.postMessage(request); } catch { finish(new Error('无法发送本机检查请求')); }
  });
}

async function save(cfg) {
  cfg.generation = (cfg.generation || 0) + 1;
  await chrome.storage.local.set({config: cfg});
}

async function clearOwnedSettings() {
  const setting = await chrome.proxy.settings.get({incognito: false});
  if (setting.levelOfControl === 'controlled_by_this_extension') await chrome.proxy.settings.clear({scope: 'regular'});
  for (const setting of [chrome.privacy.network.webRTCIPHandlingPolicy, chrome.privacy.network.networkPredictionEnabled]) {
    if ((await setting.get({})).levelOfControl === 'controlled_by_this_extension') await setting.clear({scope: 'regular'});
  }
}

async function verifyBrowser(cfg) {
  assertProxy(await chrome.proxy.settings.get({incognito: false}), cfg.proxy);
  const rtc = await chrome.privacy.network.webRTCIPHandlingPolicy.get({});
  const prediction = await chrome.privacy.network.networkPredictionEnabled.get({});
  if (rtc.value !== 'disable_non_proxied_udp' || prediction.value !== false) throw new Error('Profile 的 WebRTC / 预连接保护未生效，已拦截启动');
}

async function applyBrowserSettings(cfg) {
  const current = await chrome.proxy.settings.get({incognito: false});
  if (!['controllable_by_this_extension', 'controlled_by_this_extension'].includes(current.levelOfControl)) {
    throw new Error('其他扩展或浏览器策略正在控制代理，请先解除冲突');
  }
  await chrome.proxy.settings.set({scope: 'regular', value: {mode: 'fixed_servers', rules: {singleProxy: {scheme: 'http', host: cfg.proxy.host, port: cfg.proxy.port}, bypassList: ['<-loopback>']}}});
  await chrome.privacy.network.webRTCIPHandlingPolicy.set({scope: 'regular', value: 'disable_non_proxied_udp'});
  await chrome.privacy.network.networkPredictionEnabled.set({scope: 'regular', value: false});
  await verifyBrowser(cfg);
}

function restoreAtBrowserStartup() {
  startupRestore = (async () => {
    const cfg = await config();
    if (cfg.enabled && cfg.proxy) await applyBrowserSettings(cfg);
  })().catch(() => {}); // The gate and launcher state report any effective-setting conflict.
}
chrome.runtime.onStartup.addListener(restoreAtBrowserStartup);
chrome.runtime.onInstalled.addListener(restoreAtBrowserStartup);

async function activate(message) {
  const cfg = await config();
  const result = await native({op: 'configure', identity: cfg.identity, node: message.node});
  cfg.node = message.node; cfg.proxy = result.proxy; cfg.enabled = false; cfg.authReady = true;
  cfg.label = String(message.label || '当前 Profile').trim().slice(0, 40) || '当前 Profile';
  // Persist the endpoint before setting the proxy: auth callbacks can arrive immediately.
  await save(cfg);
  try {
    await applyBrowserSettings(cfg);
    cfg.enabled = true; cfg.authReady = false;
    cfg.sites = cfg.sites.map(site => site.node ? site : {...site, node: cfg.node});
    await save(cfg);
    await chrome.action.setBadgeText({text: 'ON'});
    await chrome.action.setBadgeBackgroundColor({color: '#467a9b'});
    return {message: 'Profile 线路已启用；网站仍需检查通过后才能启动'};
  } catch (error) {
    await clearOwnedSettings();
    cfg.authReady = false; await save(cfg);
    throw error;
  }
}

async function launch(id) {
  const cfg = await config();
  const site = cfg.sites.find(s => s.id === id);
  if (!site) throw new Error('这个网站已被移除');
  assertBinding(cfg, site);
  await verifyBrowser(cfg);
  const request = {identity: cfg.identity, node: site.node, proxy: cfg.proxy, url: site.url, healthUrl: site.healthUrl, country: site.country, policy: cfg.policy};
  const check = await native({...request, op: 'preflight'});
  // This fetch uses this browser profile's real proxy and authentication cache.
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 7000);
  let observed;
  try {
    const response = await fetch(`${TRACE_URL}?linker_check=${crypto.randomUUID()}`, {cache: 'no-store', credentials: 'omit', signal: controller.signal, redirect: 'error'});
    if (!response.ok) throw new Error(`出口检查返回 HTTP ${response.status}`);
    observed = parseTrace(await response.text());
  } catch (error) {
    throw new Error(error.name === 'AbortError' ? '浏览器出口检查超时，已拦截启动' : `浏览器出口检查失败：${error.message}`);
  } finally {clearTimeout(timer);}
  assertExit(check.exit, observed, site.country);
  const latest = await config();
  if (latest.generation !== cfg.generation) throw new Error('检查期间 Profile 设置发生变化，请重试');
  assertFresh(check);
  await native({...request, op: 'validate', revision: check.revision});
  await verifyBrowser(cfg);
  assertFresh(check);
  // The only website-opening operation is after every check and final revalidation.
  await chrome.tabs.create({url: site.url});
  return {...check, opened: true, site: site.name};
}

async function handle(message) {
  await startupRestore;
  if (message.op === 'state') {
    const cfg = await config();
    let snapshot, error;
    try {snapshot = await native({op: 'snapshot'});} catch (e) {error = e.message;}
    if (!error && cfg.enabled) {
      try {
        await verifyBrowser(cfg);
        if (snapshot.mode !== 'rule') throw new Error('Linker 当前不是规则模式，启动检查未就绪');
      } catch (e) {error = e.message;}
    }
    return {config: cfg, snapshot, error};
  }
  if (busy) throw new Error('正在检查或切换线路，请稍候');
  busy = true;
  try {
    if (message.op === 'activate') return await activate(message);
    if (message.op === 'launch') return await launch(message.id);
    const cfg = await config();
    if (message.op === 'deactivate') {
      await clearOwnedSettings(); cfg.enabled = false; cfg.authReady = false; await save(cfg);
      await chrome.action.setBadgeText({text: ''});
      return {message: '已恢复这个 Profile 原来的代理设置'};
    }
    if (message.op === 'saveSite') {
      const old = cfg.sites.find(s => s.id === message.site.id);
      if (!old && cfg.sites.length >= 50) throw new Error('最多保存 50 个网站');
      const site = makeSite(message.site, old?.id || crypto.randomUUID());
      cfg.sites = old ? cfg.sites.map(s => s.id === old.id ? site : s) : [...cfg.sites, site];
      await save(cfg); return {message: '网站已保存'};
    }
    if (message.op === 'removeSite') {
      cfg.sites = cfg.sites.filter(s => s.id !== message.id); await save(cfg); return {};
    }
    if (message.op === 'savePolicy') {
      const p = message.policy;
      for (const [key, min, max] of [['samples',3,5],['timeout',2,10],['maxMs',100,10000],['maxJitter',50,5000]]) {
        if (!Number.isInteger(p[key]) || p[key] < min || p[key] > max) throw new Error('检测阈值超出允许范围');
      }
      cfg.policy = {samples:p.samples,timeout:p.timeout,maxMs:p.maxMs,maxJitter:p.maxJitter}; await save(cfg); return {message: '检查标准已保存'};
    }
    throw new Error('不支持的操作');
  } finally {busy = false;}
}

const authAttempts = new Map();
chrome.webRequest.onCompleted.addListener(d => authAttempts.delete(d.requestId), {urls: ['<all_urls>']});
chrome.webRequest.onErrorOccurred.addListener(d => authAttempts.delete(d.requestId), {urls: ['<all_urls>']});
chrome.webRequest.onAuthRequired.addListener((details, callback) => {
  config().then(cfg => {
    const challenger = details.challenger;
    const host = challenger?.host?.replace(/^\[|\]$/g, '');
    if (details.isProxy && (cfg.enabled || cfg.authReady) && cfg.proxy && host === cfg.proxy.host && challenger.port === cfg.proxy.port) {
      const attempts = (authAttempts.get(details.requestId) || 0) + 1;
      authAttempts.set(details.requestId, attempts);
      if (attempts > 2) {callback({cancel: true}); return;}
      callback({authCredentials: {username: cfg.identity, password: cfg.identity}});
    } else callback({});
  }).catch(() => callback({cancel: true}));
}, {urls: ['<all_urls>']}, ['asyncBlocking']);

chrome.action.onClicked.addListener(async () => {
  const url = chrome.runtime.getURL('launcher.html');
  const tabs = await chrome.tabs.query({url});
  if (tabs[0]) {await chrome.tabs.update(tabs[0].id, {active: true}); await chrome.windows.update(tabs[0].windowId, {focused: true});}
  else await chrome.tabs.create({url});
});

chrome.runtime.onMessage.addListener((message, sender, reply) => {
  if (sender.id !== chrome.runtime.id || sender.url !== chrome.runtime.getURL('launcher.html')) return false;
  handle(message).then(data => reply({ok: true, data})).catch(error => reply({ok: false, error: error.message}));
  return true;
});
