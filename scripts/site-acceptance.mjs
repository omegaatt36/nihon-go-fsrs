// Opens the built website in headless Chrome and checks what a visitor needs:
// no sideways scrolling, no script errors, nothing loaded from another host,
// every animation ending with all content visible, the whole page shown at
// once with reduced motion, and documentation whose menu and Copy buttons work,
// and a trial round that can be played to its end. Saves screenshots for a person to look at. No npm
// dependencies.
//
//   node scripts/site-acceptance.mjs [site directory] [screenshot directory]
//   (default: tmp/site tmp/site-screenshots)
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { extname, join, resolve } from 'node:path';

const site = resolve(process.argv[2] ?? 'tmp/site');
const out = resolve(process.argv[3] ?? 'tmp/site-screenshots');
const chrome = process.env.CHROME_BIN ?? [
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser',
].find(existsSync);
assert.ok(chrome, 'Set CHROME_BIN to a Chrome or Chromium executable');
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.png': 'image/png' };
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(fn, message, tries = 250) {
  for (let i = 0; i < tries; i++) { if (await fn()) return; await sleep(80); }
  throw new Error(message);
}

const server = createServer((request, response) => {
  const path = new URL(request.url, 'http://localhost').pathname;
  const file = join(site, path.endsWith('/') ? `${path}index.html` : path);
  if (!existsSync(file)) { response.writeHead(404).end(); return; }
  response.writeHead(200, { 'Content-Type': types[extname(file)] ?? 'application/octet-stream' }).end(readFileSync(file));
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
const dir = mkdtempSync(join(tmpdir(), 'nihongo-site-'));
let browser, ws;
try {
  browser = spawn(chrome, ['--headless=new', '--hide-scrollbars', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1', `--user-data-dir=${dir}`, '--no-first-run', '--no-default-browser-check', 'about:blank'], { stdio: 'ignore' });
  const activePort = join(dir, 'DevToolsActivePort');
  // Chrome creates the file before it writes the port, so wait for a whole line.
  let debugPort;
  await until(() => browser.exitCode === null && existsSync(activePort) && (debugPort = readFileSync(activePort, 'utf8').match(/^(\d+)\n/)?.[1]), 'Chrome did not start', 400);
  const tab = await (await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, { method: 'PUT' })).json();
  ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
  let id = 0;
  const pending = new Map();
  const problems = [];
  ws.onmessage = event => {
    const { id: replyTo, error, result, method, params } = JSON.parse(event.data);
    if (replyTo) {
      const request = pending.get(replyTo);
      pending.delete(replyTo);
      error ? request.reject(new Error(JSON.stringify(error))) : request.resolve(result);
    } else if (method === 'Runtime.exceptionThrown') problems.push(params.exceptionDetails.exception?.description ?? params.exceptionDetails.text);
    else if (method === 'Network.requestWillBeSent' && !/^(data:|about:)/.test(params.request.url) && !params.request.url.startsWith(origin)) problems.push(`loaded ${params.request.url}`);
    else if (method === 'Network.responseReceived' && params.response.status >= 400) problems.push(`${params.response.status} for ${params.response.url}`);
  };
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    pending.set(++id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
  const evaluate = async expression => {
    const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text);
    return result.value;
  };
  const shoot = async name => {
    const { data } = await send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(join(out, `${name}.png`), Buffer.from(data, 'base64'));
  };
  const open = async (path, { width, height, scheme = 'light', motion = 'no-preference' }) => {
    await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: width < 600 });
    await send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: scheme }, { name: 'prefers-reduced-motion', value: motion }] });
    await send('Page.navigate', { url: origin + path });
    await until(() => evaluate(`location.href === ${JSON.stringify(origin + path)} && document.readyState === 'complete'`), `${path} did not load`);
  };
  const fits = async name => assert.deepEqual(await evaluate(`(() => {
    const wide = [...document.querySelectorAll('body *')].filter(e => !e.closest('.phones, .code pre, .file, svg, .skip') && (e.getBoundingClientRect().right > innerWidth + 1 || e.getBoundingClientRect().left < -1)).map(e => e.outerHTML.slice(0, 90));
    if (document.documentElement.scrollWidth > innerWidth) wide.push('page is ' + document.documentElement.scrollWidth + 'px wide');
    return wide;
  })()`), [], `${name} does not fit its width`);
  // Text a visitor should be able to read once everything has played.
  const hidden = () => evaluate(`[...document.querySelectorAll('main *')].filter(e => !e.children.length && e.textContent.trim() && !e.closest('[hidden]') && e.checkVisibility() && (() => { let o = 1; for (let p = e; p; p = p.parentElement) o *= getComputedStyle(p).opacity; return o < 0.99; })()).map(e => e.outerHTML.slice(0, 90))`);
  const clean = name => assert.deepEqual(problems, [], `${name} had problems`);

  mkdirSync(out, { recursive: true });
  for (const domain of ['Page', 'Runtime', 'Network']) await send(`${domain}.enable`);

  for (const [language, path] of [['en', '/'], ['zh-TW', '/zh-TW/']]) {
    for (const [size, screen] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1366, height: 860 }]]) {
      const name = `${language}-${size}`;
      await open(path, screen);
      for (let frame = 1; frame <= 3; frame++) { await shoot(`${name}-hero-${frame}`); await sleep(1200); }
      // Scroll the way a reader does, so every card gets its turn on screen.
      await evaluate(`document.documentElement.style.scrollBehavior = 'auto'`);
      const pages = await evaluate('Math.ceil(document.documentElement.scrollHeight / (innerHeight * 0.6))');
      for (let page = 1; page <= pages; page++) {
        await evaluate(`scrollTo(0, ${page} * innerHeight * 0.6)`);
        await sleep(400);
        await shoot(`${name}-scroll-${String(page).padStart(2, '0')}`);
      }
      await sleep(3500);
      await evaluate('scrollTo(0, 0)');
      await until(() => evaluate(`document.querySelector('[data-hero]').classList.contains('done')`), `${name}: the curve never finished`);
      assert.equal(await evaluate(`document.querySelector('[data-replay]').hidden`), false, `${name}: no replay button`);
      await sleep(200);
      await shoot(`${name}-hero-done`);
      assert.deepEqual(await hidden(), [], `${name}: text still hidden after scrolling through`);
      await fits(name);
      await evaluate(`document.querySelector('[data-replay]').click()`);
      assert.equal(await evaluate(`document.querySelector('[data-hero]').classList.contains('playing')`), true, `${name}: Play again did nothing`);
      clean(name);
    }
    for (const [size, screen] of [['narrow', { width: 320, height: 640 }], ['tablet', { width: 820, height: 1100 }], ['dark', { width: 1366, height: 860, scheme: 'dark' }]]) {
      const name = `${language}-${size}`;
      await open(path, { ...screen, motion: 'reduce' });
      assert.deepEqual(await hidden(), [], `${name}: text hidden with reduced motion`);
      assert.equal(await evaluate(`document.getAnimations().length`), 0, `${name}: something moves with reduced motion`);
      await fits(name);
      const sections = await evaluate(`document.querySelectorAll('main > section').length`);
      for (let section = 0; section < sections; section++) {
        await evaluate(`document.querySelectorAll('main > section')[${section}].scrollIntoView()`);
        await sleep(150);
        await shoot(`${name}-section-${section + 1}`);
      }
      clean(name);
    }
  }
  for (const [language, path] of [['en', '/'], ['zh-TW', '/zh-TW/']]) {
    const names = readdirSync(join(site, path, 'docs'), { withFileTypes: true }).filter(entry => entry.isDirectory()).map(entry => `${entry.name}/`);
    assert.ok(names.length, `${language}: no documentation`);
    for (const [size, screen] of [['phone', { width: 390, height: 844 }], ['narrow', { width: 320, height: 640 }], ['tablet', { width: 820, height: 1100, scheme: 'dark' }], ['desktop', { width: 1366, height: 860 }]]) {
      for (const page of ['', ...names]) {
        const name = `${language}-docs-${page.slice(0, -1) || 'index'}-${size}`;
        await open(`${path}docs/${page}`, screen);
        await fits(name);
        assert.deepEqual(await hidden(), [], `${name}: text hidden`);
        if (page) {
          assert.equal(await evaluate(`document.querySelector('.side details').open`), screen.width >= 960, `${name}: the menu should be open only beside the page`);
          assert.equal(await evaluate(`[...document.querySelectorAll('.copy')].every(button => !button.hidden)`), true, `${name}: a Copy button is missing`);
        }
        await shoot(name);
        clean(name);
      }
    }
  }
  // Always the first option, to see right and wrong answers alike.
  for (const [language, path] of [['en', '/try/'], ['zh-TW', '/zh-TW/try/']]) {
    for (const [size, screen] of [['phone', { width: 390, height: 844 }], ['narrow', { width: 320, height: 640, motion: 'reduce' }], ['desktop', { width: 1366, height: 860, scheme: 'dark' }]]) {
      const name = `${language}-try-${size}`;
      await open(path, screen);
      const look = async stage => {
        assert.equal(await evaluate(`document.querySelector('[data-stage]:not([hidden])')?.dataset.stage`), stage, `${name}: not at ${stage}`);
        await fits(`${name}-${stage}`);
        await sleep(300);
        await shoot(`${name}-${stage}`);
      };
      await look('ask');
      for (let question = 0; question < 4; question++) await evaluate(`document.querySelector('[data-options] button').click()`);
      await look('rules');
      await evaluate(`document.querySelector('[data-learned]').click()`);
      for (let question = 0; question < 6; question++) {
        assert.equal(await evaluate(`document.activeElement.matches('[data-kanji]')`), true, `${name}: the focus did not follow to the question`);
        await evaluate(`document.querySelector('[data-options] button').click()`);
        if (!question) await look('ask');
        await evaluate(`document.querySelector('[data-next]').click()`);
      }
      await look('done');
      assert.deepEqual(await hidden(), [], `${name}: text hidden`);
      clean(name);
    }
  }
  // A word from the page's language finds a section, and Enter opens it.
  for (const [path, word, heading] of [['/docs/', 'microphone', 'could-not-access-microphone'], ['/zh-TW/docs/drills/', '麥克風', 'could-not-access-microphone']]) {
    for (const [size, screen] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1366, height: 860, scheme: 'dark' }]]) {
      const name = `search${path.replaceAll('/', '-')}${size}`;
      await open(path, screen);
      await send('Input.dispatchKeyEvent', { type: 'keyDown', key: '/', text: '/' });
      assert.equal(await evaluate(`document.activeElement.matches('.find input')`), true, `${name}: / did not go to the search box`);
      await send('Input.insertText', { text: word });
      await until(() => evaluate(`document.querySelectorAll('.find.open li').length > 0`), `${name}: nothing found`);
      await fits(name);
      await shoot(name);
      await evaluate(`document.querySelector('.find').requestSubmit()`);
      await until(() => evaluate(`location.hash === '#${heading}'`), `${name}: Enter did not open ${heading}`);
      clean(name);
    }
  }
  console.log(`website checks passed; screenshots in ${out}`);
} finally {
  ws?.close();
  server.close();
  if (browser && browser.exitCode === null) {
    const stopped = new Promise(resolve => browser.once('exit', resolve));
    browser.kill();
    await Promise.race([stopped, sleep(3000)]);
    if (browser.exitCode === null) browser.kill('SIGKILL');
  }
  rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
}
