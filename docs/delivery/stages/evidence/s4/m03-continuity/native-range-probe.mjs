import assert from 'node:assert/strict';
import http from 'node:http';
import { createReadStream } from 'node:fs';
import { readFile, stat } from 'node:fs/promises';
import { createRequire } from 'node:module';
const {chromium} = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const worker = await readFile(process.argv[2]);
const movie = process.argv[3];
const size = (await stat(movie)).size;
const observations = [];
const srv = http.createServer((req, res) => {
  if (req.url === '/sw.js') {
    res.writeHead(200, {'Content-Type':'text/javascript'});
    return res.end(worker);
  }
  if (req.url === '/') {
    res.writeHead(200, {'Content-Type':'text/html'});
    return res.end('<script>navigator.serviceWorker.register("/sw.js")</script>');
  }
  if (req.url.startsWith('/files/proxy/')) {
    const match = /^bytes=(\d+)-(\d*)$/.exec(req.headers.range ?? '');
    const start = match ? Number(match[1]) : 0;
    const end = match?.[2] ? Math.min(size-1, Number(match[2])) : size - 1;
    const status = match ? 206 : 200;
    const contentRange = match ? { 'Content-Range': `bytes ${start}-${end}/${size}` } : {};
    observations.push({path: req.url, originRange: req.headers.range ?? null,
      fetchMode: req.headers['sec-fetch-mode'], status, hasSession: req.headers.cookie === 'probe=synthetic'});
    res.writeHead(status, {'Accept-Ranges':'bytes','Content-Type':'video/mp4','Content-Length':end-start+1, ...contentRange});
    const stream = createReadStream(movie, {start,end});
    res.once('close', () => stream.destroy());
    return stream.pipe(res);
  }
  res.writeHead(404).end();
});
await new Promise(resolve => srv.listen(0,'127.0.0.1',resolve));
const origin=`http://127.0.0.1:${srv.address().port}`;
const browser=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--disable-dev-shm-usage']});
try {
 for (const workerEnabled of [false,true]) {
  const ctx=await browser.newContext({ ...(workerEnabled ? {} : {serviceWorkers:'block'}) });
  await ctx.addCookies([{name:'probe',value:'synthetic',url:origin}]);
  const page=await ctx.newPage();
  const net=await ctx.newCDPSession(page);
  await net.send('Network.enable');
  const requests=new Map();
  net.on('Network.requestWillBeSent',e=>{ if (e.request.url.includes('/files/proxy/')) {
    requests.set(e.requestId,{path:new URL(e.request.url).pathname, clientRange:e.request.headers.Range});
  }});
  net.on('Network.responseReceived',e=>{if(requests.has(e.requestId)) Object.assign(requests.get(e.requestId),
    {status:e.response.status, viaWorker:e.response.fromServiceWorker, responseRange:e.response.headers['Content-Range']||e.response.headers['content-range']});});
  await page.goto(origin);
  if(workerEnabled) await page.waitForFunction(()=>Boolean(navigator.serviceWorker.controller));
  for(const useCredentials of [false,true]) {
    const path=`/files/proxy/${workerEnabled?'worker':'direct'}-${useCredentials?'credentialed':'default'}_480.mp4`;
    const outcome=await page.evaluate(async ({path,useCredentials})=>{
      const video=document.createElement('video');
      if(useCredentials) video.crossOrigin='use-credentials';
      video.preload='metadata';
      video.src=path;
      document.body.append(video);
      function event(name) {return new Promise((resolve,reject)=>{const timeout=setTimeout(()=>reject(new Error(name)),5000);video.addEventListener(name,()=>{clearTimeout(timeout);resolve();},{once:true});});}
      await event('loadedmetadata');
      video.currentTime=8.12;
      await event('seeked');
      const state={mediaTime:video.currentTime, controller:Boolean(navigator.serviceWorker.controller), ready:video.readyState};
      video.remove();
      return state;
    },{path,useCredentials});
    console.log(JSON.stringify({path,...outcome,browser:[...requests.values()].filter(r=>r.path===path),origin:observations.filter(r=>r.path===path)}));
  }
  await ctx.close();
 }
 assert.equal(observations.every(r=>r.hasSession),true);
} finally {await browser.close();srv.close();}
