// Local fixtures only: no real nodes, user browser profile, or system proxy.
const fs=require('node:fs');
const path=require('node:path');
const os=require('node:os');
const http=require('node:http');
const https=require('node:https');
const net=require('node:net');
const crypto=require('node:crypto');
const assert=require('node:assert/strict');
const {execFileSync}=require('node:child_process');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE || 'playwright-core');

(async()=>{
  const root=fs.mkdtempSync(path.join(os.tmpdir(),'linker-launcher-e2e-'));
  const extension=path.resolve(__dirname,'../extension');
  const manifest=JSON.parse(fs.readFileSync(path.join(extension,'manifest.json')));
  const id=[...crypto.createHash('sha256').update(Buffer.from(manifest.key,'base64')).digest('hex').slice(0,32)].map(c=>String.fromCharCode(97+parseInt(c,16))).join('');
  const origin=`chrome-extension://${id}/`;
  const fixturePath=path.join(root,'state.json');
  let fixture={revision:1,rules:[],port:0,mode:'stable'};
  const update=patch=>{fixture={...JSON.parse(fs.readFileSync(fixturePath)),...patch};fs.writeFileSync(fixturePath,JSON.stringify(fixture));};
  const state=()=>JSON.parse(fs.readFileSync(fixturePath));
  const tunnelNodes=new Map();
  const sockets=new Set();
  const navigation=[];
  const resources=[];
  let heads=0;
  const decode=req=>{
    const auth=req.headers['proxy-authorization'];
    const user=auth ? Buffer.from(auth.slice(6),'base64').toString().split(':')[0] : '';
    return {user,node:state().rules.find(r=>r.value===user)?.policy};
  };
  fs.writeFileSync(path.join(root,'tls.cnf'),'[req]\nprompt=no\ndistinguished_name=dn\nx509_extensions=ext\n[dn]\nCN=www.cloudflare.com\n[ext]\nsubjectAltName=DNS:www.cloudflare.com,DNS:api.shared.test\n');
  execFileSync('openssl',['req','-x509','-newkey','rsa:2048','-nodes','-keyout',path.join(root,'key.pem'),'-out',path.join(root,'cert.pem'),'-days','1','-config',path.join(root,'tls.cnf')],{stdio:'ignore'});
  const tls=https.createServer({key:fs.readFileSync(path.join(root,'key.pem')),cert:fs.readFileSync(path.join(root,'cert.pem'))},(req,res)=>{
    const node=tunnelNodes.get(req.socket.remotePort);
    if(req.headers.host==='www.cloudflare.com'){
      const country=state().mode==='country' ? 'JP' : node==='TW' ? 'TW' : 'US';
      const ip=state().mode==='browserExit' && !req.headers['user-agent']?.startsWith('curl') ? '203.0.113.99' : node==='TW' ? '203.0.113.20' : '203.0.113.10';
      res.writeHead(200,{'Content-Type':'text/plain','Cache-Control':'no-store'});res.end(`ip=${ip}\nloc=${country}\n`);return;
    }
    resources.push({kind:req.url,node});
    res.writeHead(200,{'Content-Type':req.url==='/frame'?'text/html':'application/json','Access-Control-Allow-Origin':'*','Cache-Control':'no-store'});
    if(req.url==='/frame')res.end(`<script>parent.postMessage({frame:${JSON.stringify(node)}},'*')</script>`);
    else res.end(JSON.stringify({node}));
  });
  tls.on('connection',s=>{sockets.add(s);s.on('close',()=>sockets.delete(s));});
  tls.on('upgrade',(req,socket)=>{
    const node=tunnelNodes.get(req.socket.remotePort);resources.push({kind:'websocket',node});
    const accept=crypto.createHash('sha1').update(req.headers['sec-websocket-key']+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');
    socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`);
    const text=Buffer.from(node || 'unknown');socket.write(Buffer.concat([Buffer.from([0x81,text.length]),text]));
    socket.on('error',()=>{});
  });
  await new Promise(r=>tls.listen(0,'127.0.0.1',r));
  const proxy=http.createServer((req,res)=>{
    const {node}=decode(req);
    if(!node){res.writeHead(407,{'Proxy-Authenticate':'Basic realm="launcher-fixture"','Connection':'close'});res.end();return;}
    let url;try{url=new URL(req.url);}catch{res.writeHead(400);res.end();return;}
    if(!url.hostname.endsWith('.test')){res.writeHead(503);res.end();return;}
    if(req.method==='HEAD'){
      heads++;
      if(state().mode==='offline'){req.socket.destroy();return;}
      const delay=state().mode==='unstable' && heads%3===2 ? 1200 : 20;
      setTimeout(()=>{res.writeHead(state().mode==='httpError'?503:200,{'Cache-Control':'no-store'});res.end();},delay);return;
    }
    res.writeHead(200,{'Content-Type':url.pathname==='/worker.js'?'application/javascript':'text/html','Cache-Control':'no-store'});
    if(url.pathname==='/worker.js'){res.end("fetch('https://api.shared.test/worker').then(r=>r.json()).then(r=>postMessage(r.node))");return;}
    navigation.push({url:req.url,node});
    res.end(`<title>Fixture Launch</title><h1>Local fixture ${node}</h1><script>
      const iframe=new Promise(r=>addEventListener('message',e=>e.data.frame&&r(e.data.frame)));
      const worker=new Promise(r=>{const w=new Worker('/worker.js');w.onmessage=e=>{w.terminate();r(e.data)}});
      const ws=new Promise(r=>{const w=new WebSocket('wss://api.shared.test/socket');w.onmessage=e=>{r(e.data);w.close()}});
      window.routes=Promise.all([fetch('https://api.shared.test/api').then(r=>r.json()).then(r=>r.node),iframe,worker,ws]);
      </script><iframe src="https://api.shared.test/frame"></iframe>`);
  });
  proxy.on('connection',s=>{sockets.add(s);s.on('close',()=>sockets.delete(s));});
  proxy.on('connect',(req,socket,head)=>{
    socket.on('error',()=>{});
    const {node}=decode(req);
    if(!node){socket.end('HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic realm="launcher-fixture"\r\nContent-Length: 0\r\nConnection: close\r\n\r\n');return;}
    if(!['www.cloudflare.com:443','api.shared.test:443'].includes(req.url)){socket.end('HTTP/1.1 503 Unavailable\r\n\r\n');return;}
    const upstream=net.connect(tls.address().port,'127.0.0.1',()=>{
      tunnelNodes.set(upstream.localPort,node);socket.write('HTTP/1.1 200 Connection Established\r\n\r\n');
      if(head.length)upstream.write(head);socket.pipe(upstream);upstream.pipe(socket);
    });
    upstream.on('error',()=>socket.destroy());socket.on('close',()=>upstream.destroy());
  });
  await new Promise(r=>proxy.listen(0,'127.0.0.1',r));fixture.port=proxy.address().port;fs.writeFileSync(fixturePath,JSON.stringify(fixture));
  const python=execFileSync('python3',['-c','import sys;print(sys.executable)']).toString().trim();
  const nativeDir=path.join(root,'native');fs.mkdirSync(nativeDir);
  fs.copyFileSync(path.join(__dirname,'../native/host.py'),path.join(nativeDir,'host.py'));
  const cli=path.join(root,'fixture-cli');fs.writeFileSync(cli,`#!${python}\n`+fs.readFileSync(path.join(__dirname,'fixture_cli.py'),'utf8').split('\n').slice(1).join('\n'));fs.chmodSync(cli,0o700);
  fs.writeFileSync(path.join(nativeDir,'config.json'),JSON.stringify({origin,linker:cli}));
  const wrapper=path.join(nativeDir,'host');fs.writeFileSync(wrapper,`#!${python}\nimport runpy\nrunpy.run_path(${JSON.stringify(path.join(nativeDir,'host.py'))},run_name='__main__')\n`);fs.chmodSync(wrapper,0o700);
  const contexts=[];const checks=[];
  async function launchBrowser(name){
    const dir=path.join(root,name);fs.mkdirSync(path.join(dir,'NativeMessagingHosts'),{recursive:true});
    fs.writeFileSync(path.join(dir,'NativeMessagingHosts/dev.linker.launcher.json'),JSON.stringify({name:'dev.linker.launcher',description:'Test fixture',path:wrapper,type:'stdio',allowed_origins:[origin]}));
    const context=await chromium.launchPersistentContext(dir,{executablePath:process.env.CHROMIUM_EXECUTABLE,headless:true,viewport:{width:1360,height:1060},ignoreHTTPSErrors:true,
      env:{...process.env,LINKER_FIXTURE_STATE:fixturePath,CURL_CA_BUNDLE:path.join(root,'cert.pem')},
      args:[`--disable-extensions-except=${extension}`,`--load-extension=${extension}`,'--ignore-certificate-errors','--disable-background-networking']});
    contexts.push(context);
    context.on('page',p=>{p.on('pageerror',e=>console.error('PAGE ERROR:',e.message));p.on('console',m=>{if(m.type()==='error')console.error('BROWSER:',m.text());});});
    const page=await context.newPage();await page.goto(origin+'launcher.html');
    await page.waitForFunction(()=>document.querySelector('#routeNode').options.length===3);
    const send=(op,data={})=>page.evaluate(async ({op,data})=>chrome.runtime.sendMessage({op,...data}),{op,data});
    return {context,page,send};
  }
  async function profile(name,node){
    const {context,page,send}=await launchBrowser(name);
    await page.locator('#profileLabel').fill(name);await page.locator('#routeNode').selectOption(node);await page.locator('#activate').click();
    await page.waitForFunction(()=>document.querySelector('#status').textContent==='Profile 线路已启用');
    const sw=context.serviceWorkers()[0] || await context.waitForEvent('serviceworker');
    await send('saveSite',{site:{name:'本地测试网站',url:'http://launch.test/',node,country:node}});
    await page.reload();await page.waitForFunction(()=>document.querySelectorAll('.site-card').length===4);
    const cfg=(await send('state')).data.config;
    const site=cfg.sites.find(s=>s.name==='本地测试网站');
    return {context,page,sw,send,site,cfg};
  }
  async function blocked(p,label,patch={},prepare){
    update({mode:'stable',...patch});heads=0;
    if(prepare)await prepare();
    const before=p.context.pages().length;
    const result=await p.send('launch',{id:p.site.id});
    assert.equal(result.ok,false,JSON.stringify(result));assert.equal(p.context.pages().length,before,label+' opened a tab');
    checks.push({name:label,status:'passed',message:result.error});
    console.error('PASS:',label);
  }
  try{
    const us=await profile('测试 Profile · US','US');
    const usNewPage=us.context.waitForEvent('page');
    const good=await us.send('launch',{id:us.site.id});assert.equal(good.ok,true,JSON.stringify(good));
    const launched=await usNewPage;await launched.waitForURL('http://launch.test/');await launched.waitForLoadState();
    const routes=await launched.evaluate(()=>Promise.race([window.routes,new Promise((_,reject)=>setTimeout(()=>reject(new Error('resource probe timeout')),8000))]));assert.deepEqual(routes,['US','US','US','US']);
    checks.push({name:'US profile: page, cross-domain API, iframe, worker, WebSocket',status:'passed'});await launched.close();
    await blocked(us,'offline blocks launch',{mode:'offline'});
    await blocked(us,'HTTP 503 blocks launch',{mode:'httpError'});
    await blocked(us,'unstable latency blocks launch',{mode:'unstable'});
    await blocked(us,'wrong exit country blocks launch',{mode:'country'});
    await blocked(us,'browser/native exit mismatch blocks launch',{mode:'browserExit'});
    await blocked(us,'wrong Linker mode blocks launch',{coreMode:'direct'});
    update({coreMode:'rule'});
    await blocked(us,'stopped Linker core blocks launch',{running:false});
    update({running:true});
    const nativeConfig=path.join(nativeDir,'config.json');
    const originalNativeConfig=fs.readFileSync(nativeConfig);
    await blocked(us,'missing local CLI blocks launch',{},()=>fs.writeFileSync(nativeConfig,JSON.stringify({origin,linker:path.join(root,'missing-cli')})));
    fs.writeFileSync(nativeConfig,originalNativeConfig);
    await blocked(us,'browser proxy override blocks launch',{},()=>us.sw.evaluate(()=>chrome.proxy.settings.set({scope:'regular',value:{mode:'direct'}})));
    await us.send('activate',{node:'US',label:'测试 Profile · US'});
    await us.send('saveSite',{site:{...us.site,node:'TW'}});
    await blocked(us,'wrong bound node blocks launch');
    await us.send('saveSite',{site:us.site});
    update({mode:'stable'});
    const tw=await profile('测试 Profile · TW','TW');
    const twNewPage=tw.context.waitForEvent('page');
    const goodTW=await tw.send('launch',{id:tw.site.id});assert.equal(goodTW.ok,true,JSON.stringify(goodTW));
    const twPage=await twNewPage;await twPage.waitForURL('http://launch.test/');await twPage.waitForLoadState();assert.deepEqual(await twPage.evaluate(()=>Promise.race([window.routes,new Promise((_,reject)=>setTimeout(()=>reject(new Error('resource probe timeout')),8000))])),['TW','TW','TW','TW']);
    const usAgainPage=us.context.waitForEvent('page');
    const againUS=await us.send('launch',{id:us.site.id});assert.equal(againUS.ok,true,JSON.stringify(againUS));
    const usPage=await usAgainPage;await usPage.waitForURL('http://launch.test/');await usPage.waitForLoadState();assert.deepEqual(await usPage.evaluate(()=>Promise.race([window.routes,new Promise((_,reject)=>setTimeout(()=>reject(new Error('resource probe timeout')),8000))])),['US','US','US','US']);
    checks.push({name:'two independent profiles keep US/TW page and subresource routes isolated',status:'passed'});
    await twPage.close();await usPage.close();
    const artifacts=path.join(__dirname,'artifacts');fs.mkdirSync(artifacts,{recursive:true});
    await us.page.reload();await us.page.waitForFunction(()=>document.querySelector('#status').textContent==='Profile 线路已启用');
    await us.page.screenshot({path:path.join(artifacts,'launcher.png'),fullPage:true});
    update({mode:'offline'});
    const tabsBefore=us.context.pages().length;
    await us.page.locator('.site-card').last().locator('.launch').click();
    await us.page.waitForFunction(()=>document.querySelector('#notice').classList.contains('failure'));
    await us.page.waitForFunction(()=>!document.querySelector('.site-card:last-child .launch').disabled);
    assert.equal(us.context.pages().length,tabsBefore);
    await us.page.screenshot({path:path.join(artifacts,'blocked.png'),fullPage:true});
    checks.push({name:'actual launcher button displays blocked result without creating a tab',status:'passed'});
    update({mode:'stable'});
    await us.context.close();
    const restarted=await launchBrowser('测试 Profile · US');
    const restored=(await restarted.send('state')).data.config;
    assert.equal(restored.identity,us.cfg.identity);assert.equal(restored.node,'US');assert.equal(restored.enabled,true);
    const restoredPage=restarted.context.waitForEvent('page');
    restoredPage.catch(()=>{});
    const restoreLaunch=await restarted.send('launch',{id:us.site.id});assert.equal(restoreLaunch.ok,true,JSON.stringify(restoreLaunch));
    const openedAfterRestart=await restoredPage;await openedAfterRestart.waitForURL('http://launch.test/');await openedAfterRestart.waitForLoadState();
    assert.deepEqual(await openedAfterRestart.evaluate(()=>Promise.race([window.routes,new Promise((_,reject)=>setTimeout(()=>reject(new Error('resource probe timeout')),8000))])),['US','US','US','US']);
    checks.push({name:'restart preserves identity, proxy, saved website and successful route',status:'passed'});
    const report={browser:us.context.browser().version(),fixture:'isolated Chromium profiles; local proxy/websites; synthetic Linker CLI; no real user profile',passed:checks.length,failed:0,checks,navigation,resources};
    fs.writeFileSync(path.join(artifacts,'e2e-results.json'),JSON.stringify(report,null,2));console.log(JSON.stringify(report,null,2));
  }catch(error){console.error(JSON.stringify({checks,navigation,resources},null,2));throw error;}finally{
    for(const context of contexts)await context.close();
    for(const socket of sockets)socket.destroy();
    proxy.closeAllConnections();tls.closeAllConnections();
    await new Promise(r=>proxy.close(r));await new Promise(r=>tls.close(r));
    fs.rmSync(root,{recursive:true,force:true});
  }
})().catch(error=>{console.error(error);process.exitCode=1});
