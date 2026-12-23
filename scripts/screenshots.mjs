// Walks a fresh install's first session and saves phone-sized
// screenshots of it. The server runs with no Data Pack, no Gemini key and no
// textbook, so every screen shows only built-in, original content; the
// pictures are safe to publish in the README. No npm dependencies.
//
//   node scripts/screenshots.mjs [output directory] [en|zh-TW]   (default: tmp/screenshots en)
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { createServer } from 'node:net';

const out = resolve(process.argv[2] ?? 'tmp/screenshots');
const languages = { en: ['en-US', 'en'], 'zh-TW': ['zh-TW', 'zh'] }[process.argv[3] ?? 'en'];
assert.ok(languages, 'The language must be en or zh-TW');
const chrome = process.env.CHROME_BIN ?? [
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser',
].find(existsSync);
assert.ok(chrome, 'Set CHROME_BIN to a Chrome or Chromium executable');
const dir = mkdtempSync(join(tmpdir(), 'nihongo-screenshots-'));
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(fn, message, tries = 150) {
  for (let i = 0; i < tries; i++) { if (await fn()) return; await sleep(80); }
  throw new Error(message);
}

const socket = createServer();
await new Promise(resolve => socket.listen(0, '127.0.0.1', resolve));
const port = socket.address().port;
await new Promise(resolve => socket.close(resolve));
const origin = `http://127.0.0.1:${port}`;
let server, browser, ws;
const errors = [];
const started = Date.now();
try {
  // Dev mode only drops the Secure cookie flag so plain http works; it shows nothing on these screens.
  server = spawn(resolve('build/web'), ['--dev-mode', '--local-user-id=1', `--ui-listen=127.0.0.1:${port}`, `--db-path=${join(dir, 'screenshots.db')}`], { stdio: 'ignore', env: { ...process.env, GEMINI_API_KEY: '', TZ: 'UTC' } });
  await until(async () => { try { return (await fetch(`${origin}/ui/health`)).ok; } catch { return false; } }, 'server did not start');
  browser = spawn(chrome, ['--headless=new', `--lang=${languages[0]}`, '--hide-scrollbars', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1', `--user-data-dir=${dir}/chrome`, '--no-first-run', '--no-default-browser-check', 'about:blank'], { stdio: 'ignore' });
  const activePort = join(dir, 'chrome', 'DevToolsActivePort');
  // Chrome creates the file before it writes the port, so wait for a whole line.
  let debugPort;
  await until(() => browser.exitCode === null && existsSync(activePort) && (debugPort = readFileSync(activePort, 'utf8').match(/^(\d+)\n/)?.[1]), 'Chrome did not start', 400);
  const tab = await (await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, { method: 'PUT' })).json();
  ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
  let id = 0;
  const pending = new Map();
  ws.onmessage = event => {
    const message = JSON.parse(event.data);
    if (message.id) {
      const request = pending.get(message.id);
      if (request) { clearTimeout(request.timer); pending.delete(message.id); message.error ? request.reject(new Error(JSON.stringify(message.error))) : request.resolve(message.result); }
    } else if (message.method === 'Runtime.exceptionThrown') errors.push(message.params.exceptionDetails.text);
  };
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const requestID = ++id;
    const timer = setTimeout(() => { pending.delete(requestID); reject(new Error(`CDP timeout: ${method}`)); }, 15000);
    pending.set(requestID, { resolve, reject, timer });
    ws.send(JSON.stringify({ id: requestID, method, params }));
  });
  const evaluate = async expression => {
    const result = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description ?? result.exceptionDetails.text);
    return result.result.value;
  };
  const idle = () => until(() => evaluate('document.readyState === "complete" && !document.querySelector(\'main[aria-busy="true"]\')'), 'UI remained busy');
  const has = selector => evaluate(`!!document.querySelector(${JSON.stringify(selector)})`);
  const waitFor = selector => until(() => has(selector), `missing ${selector}`);
  const click = async selector => {
    await idle();
    assert.ok(await evaluate(`(() => { const e = document.querySelector(${JSON.stringify(selector)}); if (!e || e.disabled) return false; e.click(); return true; })()`), `cannot click ${selector}`);
  };
  const goto = async path => { await send('Page.navigate', { url: origin + path }); await idle(); };
  // `part` keeps only the area from one element down to another, and `marks`
  // puts a numbered dot on each element, for the documentation.
  const shoot = async (name, part, marks = []) => {
    await idle();
    await evaluate('document.fonts.ready.then(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))))');
    await sleep(300);
    const clip = part && await evaluate(`(() => {
      const [top, bottom] = ${JSON.stringify(part)}.map(selector => document.querySelector(selector).getBoundingClientRect());
      let y = top.top + scrollY - 12;
      ${JSON.stringify(marks)}.forEach((selector, index) => {
        const target = document.querySelector(selector);
        const box = target.getBoundingClientRect();
        // On the corner of a bordered box, but above plain text, which a dot would cover.
        const dotTop = box.top + scrollY - (parseFloat(getComputedStyle(target).borderTopWidth) ? 12 : 24);
        const dot = document.createElement('b');
        dot.className = 'doc-mark';
        dot.textContent = index + 1;
        dot.style.cssText = 'position:absolute;z-index:99;box-sizing:border-box;width:28px;height:28px;border:2px solid #FFFCF0;border-radius:50%;background:#AF3029;color:#FFFCF0;font:700 15px/24px sans-serif;text-align:center;left:' + Math.max(2, box.left + scrollX - 12) + 'px;top:' + dotTop + 'px';
        document.body.append(dot);
        y = Math.min(y, dotTop - 2);
      });
      y = Math.max(0, Math.floor(y));
      return { x: 0, y, width: innerWidth, height: Math.ceil(bottom.bottom + scrollY + 12) - y, scale: 1 };
    })()`);
    const { data } = await send('Page.captureScreenshot', { format: 'png', ...clip && { clip, captureBeyondViewport: true } });
    await evaluate(`document.querySelectorAll('.doc-mark').forEach(dot => dot.remove())`);
    writeFileSync(join(out, `${name}.png`), Buffer.from(data, 'base64'));
    console.log(`saved ${name}.png`);
  };
  // Picks the right answer from the question the page just fetched, as a learner who knows it would.
  const answerRight = () => evaluate(`(() => {
    const answer = window.lastQuestion?.Answer;
    const option = [...document.querySelectorAll('.opt')].find(e => answer && e.textContent.trim().endsWith(answer));
    if (!option) throw new Error('answer option missing');
    option.click();
  })()`);

  mkdirSync(out, { recursive: true });
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  const colors = scheme => send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: scheme }, { name: 'prefers-reduced-motion', value: 'reduce' }] });
  await colors('light');
  await send('Page.addScriptToEvaluateOnNewDocument', { source: `
    Object.defineProperty(navigator, 'languages', { configurable: true, get: () => ${JSON.stringify(languages)} });
    Object.defineProperty(navigator, 'language', { configurable: true, get: () => ${JSON.stringify(languages[0])} });
    // Headless Chrome has no voices, so stand in for the Japanese one a phone has.
    speechSynthesis.getVoices = () => [{ lang: 'ja-JP', name: 'ja', default: false, localService: true, voiceURI: 'ja' }];
    speechSynthesis.speak = utterance => { utterance.onstart?.(); setTimeout(() => utterance.onend?.(), 50); };
    Object.defineProperty(SpeechSynthesisUtterance.prototype, 'voice', { configurable: true, set() {} });
    const originalFetch = window.fetch.bind(window);
    window.fetch = async (...args) => {
      const response = await originalFetch(...args);
      if (String(args[0]).includes('/api/quiz')) response.clone().json().then(e => { window.lastQuestion = e.data; }).catch(() => {});
      return response;
    };
  ` });

  await goto('/ui/');
  await waitFor('.login');
  assert.ok(await evaluate(`fetch('/ui/api/auth?local=true', { method: 'POST' }).then(r => r.ok)`), 'local sign-in failed');
  // Headless Chrome has no Japanese voice, so automatic playback would only
  // leave a playback error on the drill screenshot. Turn it off as Settings does.
  assert.equal(await evaluate(`(async () => {
    const { data } = await (await fetch('/ui/api/bootstrap')).json();
    const body = JSON.stringify({ settings: data.Preferences?.Settings ?? {}, prefs: { ...(data.Preferences?.Prefs ?? {}), autoAudio: false } });
    const headers = { 'Content-Type': 'application/json', 'X-Nihongo-Account': String(data.UserID) };
    return (await fetch('/ui/api/preferences', { method: 'POST', headers, body })).ok;
  })()`), true, 'could not turn off automatic audio');
  await goto('/ui/home');
  await waitFor('.day .primary');
  await shoot('home');
  await shoot('first-day-plan', ['.day', '.day']);
  await shoot('tour-home', ['.home-head', '.drills'], ['.day', '.textbook-entry', '.tiles', '.focus', '#activities-title', '#drills-title']);

  // Today's plan: five kana answers, one of them missed and retried.
  await click('.day .primary');
  for (let answered = 0; !(await has('.summary')); answered++) {
    assert.ok(answered < 12, 'the first plan round did not end');
    await waitFor('.opt, .summary');
    if (await has('.summary')) break;
    if (answered === 0) await shoot('first-day-question', ['.kicker', '.skip']);
    if (answered === 2) await click('.skip');
    else await answerRight();
    await waitFor('.verdict');
    await click('.dock .next');
    await until(async () => !(await has('.verdict')), 'result stayed on screen');
  }
  await waitFor('.summary .day .primary');
  await shoot('summary');
  await shoot('first-day-summary', ['.summary', '.summary .day']);

  await click('.summary .day .primary');
  await waitFor('.shadow .controls');
  await shoot('first-day-shadowing', ['.shadow', '.shadow']);

  // The plan round can use all five of today's new items, and the drill below
  // needs new words, so lift today's limit the way the home plan form does.
  assert.equal(await evaluate(`(async () => {
    const home = await (await fetch('/ui/api/home')).json();
    const body = new URLSearchParams({ new_limit: '30', timezone: home.data.Plan.Timezone });
    return (await fetch('/ui/api/daily-plan', { method: 'POST', body })).status;
  })()`), 200, 'could not raise the daily new-item limit');

  // A word met for the first time is shown before it is asked.
  await goto('/ui/home');
  await waitFor('.track .btn');
  await click('.track .btn');
  await waitFor('.learn .btn.primary');
  await shoot('first-day-word', ['.kicker', '.learn .btn.primary']);

  // The word on the website's forgetting curve, being asked.
  await goto('/ui/quiz?kind=vocab&direction=kanji_to_reading&set=n5&focus=' + encodeURIComponent('始まる\tはじまる'));
  await waitFor('.learn .btn.primary');
  await click('.learn .btn.primary');
  await waitFor('.opt');
  await shoot('ask');
  await colors('dark');
  await shoot('ask-dark');
  await colors('light');

  // A missed word whose answer is written in kanji shows its reading.
  await goto('/ui/quiz?kind=vocab&direction=meaning_to_reading&set=n5');
  for (let tries = 0; ; tries++) {
    assert.ok(tries < 15, 'no kanji headword in fifteen questions');
    // A word met for the first time opens on its learn card before the question.
    await waitFor('.opt, .learn');
    if (await has('.learn')) await click('.learn .btn.primary');
    await waitFor('.opt');
    const kanji = /\p{Script=Han}/u.test(await evaluate('window.lastQuestion?.Answer ?? ""'));
    if (kanji) await click('.skip');
    else await answerRight();
    await waitFor('.verdict');
    if (kanji) break;
    await click('.dock .next');
    await until(async () => !(await has('.verdict')), 'result stayed on screen');
  }
  await waitFor('.compare .ours ruby rt');
  await shoot('drill');
  await shoot('tour-result', ['.compare', '.dock'], ['.compare .ours', '.verdict', '.dock .next']);

  await goto('/ui/review');
  await waitFor('.row-btn');
  await shoot('tour-mistakes', ['main', '.review-empty'], ['main .btn.primary', '.row-btn', '.review-detail']);

  await goto('/ui/params?kind=vocab');
  await waitFor('.start');
  await shoot('tour-settings', ['.choice', '.start'], ['.choice', '.choice:nth-of-type(2)', '.choice:nth-of-type(3)']);

  await goto('/ui/reading?source=n5&id=n5-01');
  await waitFor('.reading-text ruby rt');
  await shoot('reading');

  // Its third sentence has a word from the built-in list to look up.
  await goto('/ui/reading?source=n5&id=n5-04');
  await waitFor('.sentence');
  await click('.sentence:nth-child(3)');
  await click('.ruby-toggle + .ruby-toggle input');
  await shoot('tour-passage', ['.article-head', '.reading-text'], ['.ruby-toggle', '.ruby-toggle + .ruby-toggle', '.sentence.current']);
  await click('.lookup .btn');
  await waitFor('.lookup .word-row');
  await shoot('tour-sentence', ['.reading-actions', '.lookup'], ['.reading-actions .btn', '.shadow', '.lookup']);

  assert.deepEqual(errors, [], 'uncaught browser exceptions');
  console.log(`first session finished in ${((Date.now() - started) / 1000).toFixed(1)}s of automation`);
} finally {
  ws?.close();
  for (const child of [browser, server]) {
    if (child && child.exitCode === null) {
      const stopped = new Promise(resolve => child.once('exit', resolve));
      child.kill();
      await Promise.race([stopped, sleep(3000)]);
      if (child.exitCode === null) child.kill('SIGKILL');
    }
  }
  rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
}
