import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { createServer as createHTTPServer } from 'node:http';
import { createServer } from 'node:net';
import { DatabaseSync } from 'node:sqlite';

const chrome = process.env.CHROME_BIN ?? [
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser',
].find(existsSync);
assert.ok(chrome, 'Set CHROME_BIN to a Chrome or Chromium executable');
const dir = mkdtempSync(join(tmpdir(), 'nihongo-acceptance-'));
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(fn, message, tries = 100) {
  for (let i = 0; i < tries; i++) { if (await fn()) return; await sleep(80); }
  throw new Error(message);
}
const socket = createServer();
await new Promise(resolve => socket.listen(0, '127.0.0.1', resolve));
const port = socket.address().port;
await new Promise(resolve => socket.close(resolve));
const origin = `http://127.0.0.1:${port}`;
let person = { sub: '1', email: 'learner@example.com' };
const nonces = new Map();
const provider = createHTTPServer(async (request, response) => {
  const url = new URL(request.url, `http://${request.headers.host}`);
  const json = body => response.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify(body));
  if (url.pathname === '/.well-known/openid-configuration') {
    json({ issuer: url.origin, authorization_endpoint: `${url.origin}/authorize`, token_endpoint: `${url.origin}/token` });
  } else if (url.pathname === '/authorize') {
    const code = `code-${nonces.size}`;
    nonces.set(code, url.searchParams.get('nonce'));
    const back = new URL(url.searchParams.get('redirect_uri'));
    back.search = new URLSearchParams({ code, state: url.searchParams.get('state') });
    response.writeHead(302, { Location: back.href }).end();
  } else {
    let form = '';
    for await (const chunk of request) form += chunk;
    const claims = { iss: url.origin, aud: 'acceptance', ...person, nonce: nonces.get(new URLSearchParams(form).get('code')), exp: Math.floor(Date.now() / 1000) + 60 };
    json({ id_token: `e30.${Buffer.from(JSON.stringify(claims)).toString('base64url')}.sig` });
  }
});
await new Promise(resolve => provider.listen(0, '127.0.0.1', resolve));
const fakeRecorder = `window.MediaRecorder = class {
  start() { this.state = 'recording'; }
  stop() {
    this.state = 'inactive';
    this.ondataavailable({ data: new Blob(['test'], { type: 'audio/webm' }) });
    this.onstop();
  }
}`;
const fakeSpeech = `void Object.defineProperty(window, 'speechSynthesis', { configurable: true, value: {
  getVoices: () => [], cancel() {},
  speak(line) { window.spokenWord = line.text; setTimeout(() => { line.onstart?.(); line.onend?.(); }, 0); },
} })`;
let server, joinServer, englishServer, browser, ws;
const errors = [];
let describePage = async () => 'the browser was not up yet';
try {
  server = spawn(resolve('build/web'), ['--dev-mode', '--local-user-id=777', '--mcp-enabled', '--gemini-daily-role-play=0', '--gemini-api-key=acceptance-fake-key', `--public-url=${origin}`, `--oidc-issuer=http://127.0.0.1:${provider.address().port}`, '--oidc-client-id=acceptance', '--oidc-client-secret=acceptance', '--oidc-name=Example', `--ui-listen=127.0.0.1:${port}`, `--db-path=${join(dir, 'test.db')}`], { stdio: 'ignore' });
  await until(async () => { try { return (await fetch(`${origin}/ui/health`)).ok; } catch { return false; } }, 'dev server did not start');
  browser = spawn(chrome, ['--headless=new', '--lang=zh-TW', '--remote-debugging-port=0', '--remote-debugging-address=127.0.0.1', `--user-data-dir=${dir}/chrome`, '--no-first-run', '--no-default-browser-check', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
  let chromeLog = '';
  browser.stderr.on('data', chunk => { chromeLog = (chromeLog + chunk).slice(-4000); });
  const activePort = join(dir, 'chrome', 'DevToolsActivePort');
  let debugPort;
  await until(() => browser.exitCode === null && existsSync(activePort) && (debugPort = readFileSync(activePort, 'utf8').match(/^(\d+)\n/)?.[1]), 'Chrome did not start', 400)
    .catch(error => { throw new Error(`${error.message} (exit ${browser.exitCode}):\n${chromeLog}`); });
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
    const timer = setTimeout(() => { pending.delete(requestID); reject(new Error(`CDP timeout: ${method}`)); }, 10000);
    pending.set(requestID, { resolve, reject, timer });
    ws.send(JSON.stringify({ id: requestID, method, params }));
  });
  const evaluate = async expression => {
    const result = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description ?? result.exceptionDetails.text);
    return result.result.value;
  };
  const reload = async () => {
    const before = await evaluate('performance.timeOrigin');
    await send('Page.reload');
    await until(() => evaluate(`performance.timeOrigin !== ${before} && document.readyState === "complete"`).catch(() => false), 'reload did not complete');
  };
  const text = () => evaluate('document.body?.innerText ?? ""');
  describePage = () => evaluate('`${location.href}\\n${document.readyState}\\n${document.body?.innerText ?? ""}`');
  const waitText = value => until(async () => (await text()).includes(value), `missing UI text: ${value}`);
  const passLearnCard = () => evaluate(`(() => { const b = document.querySelector('.learn .btn.primary'); if (b && !b.disabled) b.click(); return true; })()`);
  const waitQuestion = value => until(async () => { await passLearnCard(); return (await text()).includes(value); }, `missing question: ${value}`);
  const click = async selector => {
    assert.ok(await evaluate(`(() => { const e = document.querySelector(${JSON.stringify(selector)}); if (!e) return false; e.click(); return true; })()`), `missing ${selector}`);
  };
  const clickText = async value => {
    await until(() => evaluate(`!document.querySelector('main[aria-busy="true"]')`), 'UI remained busy');
    await until(() => evaluate(`(() => { const e = [...document.querySelectorAll('button')].find(e => !e.disabled && e.textContent.includes(${JSON.stringify(value)})); if (!e) return false; e.click(); return true; })()`), `missing button: ${value}`);
  };
  const checkHomeNavigation = async () => {
    assert.ok(await evaluate(`(() => {
      const tiles = [...document.querySelectorAll('.tiles button')];
      const actions = [...document.querySelectorAll('.activity, .drill-main, .drill-gear')];
      return tiles.length === 4 && tiles.every(b => b.querySelector('svg[aria-hidden=true]')) &&
        actions.length > 1 && [...tiles, ...actions].every(b => {
          const rect = b.getBoundingClientRect();
          return rect.width >= 44 && rect.height >= 44 && b.scrollWidth <= b.clientWidth;
        });
    })()`), 'home actions must fit and have 44px touch targets');
    assert.ok(await evaluate(`!document.querySelector('.more').open &&
      document.querySelector('.activity').getBoundingClientRect().bottom <= document.querySelector('.drills').getBoundingClientRect().top`),
      'reading should be directly accessible before drills');
  };
  const goto = async path => { await send('Page.navigate', { url: origin + path }); await until(() => evaluate('document.readyState === "complete"'), 'page did not load'); };
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await send('Page.addScriptToEvaluateOnNewDocument', { source: `
    Object.defineProperty(navigator, 'languages', { configurable: true, get: () => ['zh-TW', 'zh'] });
    Object.defineProperty(navigator, 'language', { configurable: true, get: () => 'zh-TW' });
    const originalFetch = window.fetch.bind(window);
    window.liveTrack = { enabled: true, stopped: false, stop() { this.stopped = true; } };
    Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: {
      getUserMedia: async () => ({ getTracks: () => [window.liveTrack], getAudioTracks: () => [window.liveTrack] })
    } });
    window.AudioContext = class {
      audioWorklet = { addModule: async () => {} };
      resume() { return Promise.resolve(); }
      close() { return Promise.resolve(); }
      createMediaStreamSource() { return { connect() {} }; }
    };
    window.AudioWorkletNode = class { port = {}; };
    const NativeSocket = window.WebSocket;
    window.WebSocket = class extends NativeSocket {
      constructor(url, ...rest) {
        if (!String(url).includes('generativelanguage.googleapis.com')) { super(url, ...rest); return; }
        const socket = { readyState: 1, send() {
          queueMicrotask(() => socket.onmessage?.({data: JSON.stringify({setupComplete: {}})}));
          queueMicrotask(() => socket.onmessage?.({data: JSON.stringify({serverContent: {outputTranscription: {text: window.liveReply ?? 'こんにちは。一緒に練習しましょう。'}}})}));
        }, close() {} };
        queueMicrotask(() => socket.onopen?.());
        return socket;
      }
    };
    window.fetch = async (...args) => {
      if (sessionStorage.noConversation && String(args[0]).endsWith('/api/home')) {
        const home = await (await originalFetch(...args)).json();
        home.data.LiveAvailable = home.data.RolePlayAvailable = false;
        home.data.Day = null;
        return new Response(JSON.stringify(home));
      }
      if (String(args[0]).endsWith('/api/bootstrap')) {
        const payload = await (await originalFetch(...args)).json();
        payload.data.LocalSignIn = !!sessionStorage.localAccount;
        if (!sessionStorage.testTelegram) return new Response(JSON.stringify(payload));
        payload.data.DevMode = false;
        const events = new EventTarget();
        window.Telegram = { WebApp: {
          ready() {}, expand() {}, initData: 'fixture', colorScheme: 'dark', isVersionAtLeast: () => true,
          onEvent: (name, fn) => events.addEventListener(name, fn),
          offEvent: (name, fn) => events.removeEventListener(name, fn),
          emit: name => events.dispatchEvent(new Event(name)),
          BackButton: {
            show() { this.visible = true; }, hide() { this.visible = false; },
            onClick(fn) { this.press = fn; }, offClick() { delete this.press; }
          }
        } };
        document.documentElement.style.setProperty('--tg-safe-area-inset-top', '24px');
        document.documentElement.style.setProperty('--tg-content-safe-area-inset-top', '16px');
        return new Response(JSON.stringify(payload));
      }
      if (String(args[0]).includes('/api/live-token') && window.limitNextLive) {
        window.limitNextLive = false;
        return new Response('{}', {status: 429, headers: {'Retry-After': '2'}});
      }
      if (String(args[0]).includes('/api/live-token')) return new Response(JSON.stringify({token: 'fake', model: 'fake', system_instruction: '', expires_at: new Date(Date.now() + 900000).toISOString()}));
      if (String(args[0]).endsWith('/api/live')) return new Response(JSON.stringify({view: 'live', data: { Selected: '', Missions: [{ ID: 'cafe', Pattern: '〜をください', Targets: [] }] }}));
      if (window.failPreferences && String(args[0]).includes('/api/preferences') && args[1]?.method === 'POST') return new Response('{}', {status: window.failPreferences});
      // No AI answers here: the first request fails, and the next one waits for finishStory and is kept as a pasted text.
      if (String(args[0]).endsWith('/api/reading/own/story')) {
        window.storyRequests = (window.storyRequests ?? 0) + 1;
        if (window.storyRequests === 1) return new Response(JSON.stringify({error: 'AI 暫時無法回答，請稍後重試。'}), {status: 503});
        await new Promise(resolve => { window.finishStory = resolve; });
        return originalFetch('/ui/api/reading/own', {method: 'POST', body: new URLSearchParams({title: '公園の猫', text: '公園に猫がいます。猫は水を飲みます。'})});
      }
      // The learner's own texts come from the server; the other sources are fixtures.
      if (/\\/api\\/reading(\\/own|.*source=own)/.test(String(args[0])) || args[1]?.body?.get?.('source') === 'own') return originalFetch(...args);
      if (String(args[0]).includes('/api/reading/shadow')) {
        (window.shadowAttempts ??= []).push(Object.fromEntries(args[1].body));
        return new Response('{}', {status: window.shadowAttempts.length === 1 ? 503 : 409});
      }
      if (sessionStorage.getItem('serverReading') && String(args[0]).includes('/api/reading')) return originalFetch(...args);
      if (String(args[0]).includes('/api/reading/ask')) {
        window.lastReadingQuestion = Object.fromEntries(args[1].body);
        if (window.readingRevision === 'second' && window.lastReadingQuestion.revision !== 'second') {
          return new Response(JSON.stringify({error: '文章已更新，請重新載入後再選句。'}), {status: 409});
        }
        return new Response(JSON.stringify(window.failReadingQuestion ? {error: 'AI 暫時無法回答，請稍後重試。'} : {view: 'reading_answer', data: {Answer: '這裡的「は」用來提示主題。'}}), {status: window.failReadingQuestion ? 503 : 200});
      }
      // The fixture's words are not in the built-in list, so look up a sentence whose words are.
      if (String(args[0]).includes('/api/reading/words')) return originalFetch('/ui/api/reading/words?text=' + encodeURIComponent('病院へ行きます。'));
      const known = {Words: 20, Known: 5, Pct: 25, Readable: false};
      if (String(args[0]).includes('/api/reading/learn-next')) {
        const next = args[1].body.get('mark') === 'next';
        return new Response(JSON.stringify({view: 'reading_vocabulary', data: {...known, New: next ? 0 : 2, Next: next ? ['病院\tびょういん', '紅葉\tこうよう'] : null}}));
      }
      if (String(args[0]).includes('/api/reading')) {
        const params = new URL(String(args[0]), location.origin).searchParams;
        const sources = [
          {ID: 'n5', Name: 'N5 分級短文', URL: '', License: 'nihon-go-fsrs 原創短文', Notice: '分級短文閱讀', AutoRuby: false, Graded: true},
          {ID: 'globalvoices', Name: 'Global Voices 日本語', URL: 'https://jp.globalvoices.org/', License: 'CC BY 3.0', Notice: '讀音自動產生', AutoRuby: true, Graded: false},
        ];
        const source = sources.find(s => s.ID === params.get('source')) ?? sources[0];
        const revision = source.ID === 'n5' ? window.readingRevision ?? 'first' : 'first';
        const article = {ID: 'reading-fixture', Revision: revision, Title: revision === 'second' ? '日本の秋（更新版）' : '日本の秋', URL: source.URL + 'test', Published: '2026-11-17T00:00:00Z', Authors: ['作者與譯者'], Categories: ['生活'], Minutes: 1,
          Sentences: [[{Text: '日本', Reading: 'にほん'}, {Text: 'は秋です。', Reading: ''}], [{Text: '紅葉', Reading: 'こうよう'}, {Text: 'がきれいです。', Reading: ''}]]};
        return new Response(JSON.stringify({view: 'reading', data: {ShadowEnabled: true, Sources: sources, Feed: {Source: source, Articles: [{...article, Sentences: null}], FetchedAt: '2026-11-17T00:00:00Z', Stale: false, Warning: ''}, Known: {[article.ID]: {...known, New: 2, Next: null}}, Article: params.has('id') ? article : null, AIAllowed: true}}));
      }
      const response = await originalFetch(...args);
      if (String(args[0]).includes('/api/quiz')) response.clone().json().then(e => { window.lastQuestion = e.data; }).catch(() => {});
      return response;
    };
  ` });
  await goto('/ui/about');
  await until(async () => (await text()).includes('這台伺服器的內容'), 'the first page did not show', 400);
  await clickText('登入');
  await waitText('以訪客開始');
  assert.equal(await evaluate('location.pathname'), '/ui/', 'direct About did not return to sign-in');

  await click('.login a[href="/ui/about"]');
  await waitText('這台伺服器的內容');
  assert.equal(await evaluate('location.pathname'), '/ui/about');
  await evaluate('history.back()');
  await waitText('以訪客開始');
  await evaluate('history.forward()');
  await waitText('這台伺服器的內容');
  await clickText('登入');
  await waitText('以訪客開始');
  assert.equal(await evaluate('location.pathname'), '/ui/', 'About back did not return to sign-in');
  await evaluate('history.forward()');
  await waitText('這台伺服器的內容');

  await goto('/ui/stats');
  await waitText('以訪客開始');
  assert.equal(await evaluate('location.pathname'), '/ui/stats', 'protected deep link bypassed sign-in');
  await click('.login a[href="/ui/about"]');
  await waitText('這台伺服器的內容');
  await clickText('登入');
  await waitText('以訪客開始');
  assert.equal(await evaluate('location.pathname'), '/ui/stats', 'About back lost the sign-in page location');
  console.log('PASS public About and protected deep-link navigation');

  assert.deepEqual(await evaluate(`performance.getEntriesByType('resource').map(e => e.name).filter(name => !name.startsWith(location.origin))`), [], 'a browser start should contact no other host');
  console.log('PASS browser start without the Telegram script');

  await goto('/ui/');
  await waitText('以訪客開始');
  await clickText('以訪客開始');
  await waitText('訓練主題');
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true, 'mobile horizontal overflow');
  await waitText('今日學習計畫');
  for (const width of [320, 375, 430, 390]) {
    await send('Emulation.setDeviceMetricsOverride', { width, height: 680, deviceScaleFactor: 1, mobile: true });
    await checkHomeNavigation();
    assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'home overflow at ' + width);
    assert.ok(await evaluate('document.querySelector(".day .primary").getBoundingClientRect().bottom < innerHeight'), 'daily action below fold at ' + width);
  }
  assert.equal(await evaluate('document.querySelectorAll(".day [aria-current=step]").length'), 1, 'expected one next step');
  await waitText('開始短練習');
  assert.ok(await evaluate('[...document.querySelectorAll(".day .duration button")].every(b => b.offsetWidth >= 44 && b.offsetHeight >= 44)'), 'duration touch targets are too small');
  for (const [index, questions] of [[1, 6], [2, 16], [3, 20]]) {
    await click(`.day .duration button:nth-of-type(${index})`);
    await waitText(`開始短練習 · ${questions} 題`);
    assert.equal(await evaluate('document.querySelectorAll(".day .duration button[aria-pressed=true]").length'), 1);
  }
  await click('.day .duration button:last-child');
  await waitText('開始短練習 · 5 題');
  await click('.day .duration button:first-of-type');
  await waitText('開始短練習 · 6 題');
  await click('.day .primary');
  await waitQuestion('我不知道');
  assert.match(await evaluate('document.querySelector(".session-step").textContent'), /第 1\/\d+ 步：基礎練習/, 'a short session should name its step');
  assert.match(await evaluate('document.querySelector(".roundbar .count").textContent'), /0\s*\/\s*6/);
  await evaluate(`(() => { const option = [...document.querySelectorAll('.opt')].find(e => e.textContent.trim().endsWith(window.lastQuestion.Answer)); if (!option) throw new Error('answer option missing'); option.click(); })()`);
  await waitText('答對了');
  await reload();
  await waitQuestion('我不知道');
  assert.match(await evaluate('document.querySelector(".roundbar .count").textContent'), /1\s*\/\s*6/, 'the resumed session must keep its planned length');
  await click('[aria-label="結束本回合"]');
  await waitText('短練習完成');
  await waitText('首次作答答對 1 題，答錯 0 題。');
  assert.ok(await evaluate('document.querySelectorAll(".summary .session-steps li").length >= 1'), 'a short session summary should list its steps');
  await until(() => evaluate('!!document.querySelector(".summary .day .primary")'), 'a plan round summary should lead to the plan\'s next step');
  assert.equal(await evaluate('document.querySelectorAll(".summary .primary").length'), 1, 'summary should keep one main button');
  await clickText('回首頁');
  await waitText('今日學習計畫');
  console.log('PASS mobile home widths, short session entry and its summary');
  const saveLimit = limit => evaluate(`(async () => {
    const home = await (await fetch('/ui/api/home')).json();
    const body = new URLSearchParams({ new_limit: '${limit}', timezone: home.data.Plan.Timezone });
    return (await fetch('/ui/api/daily-plan', { method: 'POST', body })).status;
  })()`);
  assert.equal(await saveLimit(1), 200, 'could not lower the daily new-item limit');
  await goto('/ui/home');
  await waitText('今天再多學 5 個');
  await goto('/ui/quiz?kind=adjective');
  await waitText('今日新項目已達上限');
  await clickText('今天再多學 5 個');
  await waitQuestion('我不知道');
  assert.equal(await evaluate('location.pathname + location.search'), '/ui/quiz?kind=adjective', 'learning more left the drill');
  await goto('/ui/home');
  await waitText('訓練主題');
  assert.ok(!(await text()).includes('今天再多學 5 個'), 'home offered more while today still had room');
  console.log('PASS learning more once the daily limit is reached');
  assert.equal(await saveLimit(30), 200, 'could not raise the daily new-item limit');

  await clickText('日文閱讀');
  await waitText('N5 分級短文');
  await clickText('日本の秋');
  await waitText('目前選擇第 1 / 2 句');
  assert.ok(await evaluate('document.querySelectorAll(".reading-text ruby rt").length > 0'), 'reading ruby missing');
  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
  await evaluate(fakeRecorder);
  await clickText('開始連續跟讀');
  await clickText('開始錄音');
  await waitText('停止錄音');
  assert.ok(await evaluate(`(() => {
    const [listen, slow, stop] = [...document.querySelectorAll('.shadow .controls button')].map(b => b.getBoundingClientRect());
    return listen.top === slow.top && stop.top >= listen.bottom && stop.left === listen.left && stop.right === slow.right;
  })()`), 'recording control should span both playback controls');
  await clickText('停止錄音');
  await waitText('這次跟讀得如何');
  assert.ok(await evaluate(`(() => {
    const grades = [...document.querySelectorAll('.shadow .ratings button')].map(b => b.getBoundingClientRect());
    return grades.length === 3 && grades.every(b => b.top === grades[0].top && b.height >= 44) &&
      document.documentElement.scrollWidth <= innerWidth;
  })()`), 'rating controls should fit in one row at 320');
  await click('.shadow .ratings button');
  await waitText('重試儲存');
  await clickText('重試儲存');
  await waitText('文章已更新，這次自評未儲存');
  const attempts = await evaluate('window.shadowAttempts');
  assert.equal(attempts.length, 2);
  assert.ok(attempts[0].attempt);
  assert.deepEqual(attempts[0], attempts[1]);
  assert.ok(!(await text()).includes('重試儲存'));
  await evaluate('window.readingRevision = "second"');
  await clickText('重新載入文章');
  await waitText('日本の秋（更新版）');
  await clickText('開始連續跟讀');
  await waitText('開始錄音');
  await clickText('結束這輪');
  await reload();
  await waitText('目前選擇第 1 / 2 句');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 680, deviceScaleFactor: 1, mobile: true });
  console.log('PASS narrow shadowing controls and self-rating layout');
  await click('.ruby-toggle input');
  assert.equal(await evaluate('document.querySelectorAll(".reading-text ruby rt").length'), 0, 'ruby toggle failed');
  await clickText('下一句');
  await waitText('目前選擇第 2 / 2 句');
  await reload();
  await waitText('目前選擇第 2 / 2 句');
  assert.equal(await evaluate('document.querySelectorAll(".reading-text ruby rt").length'), 0, 'ruby preference lost after reload');
  await clickText('上一句');
  await evaluate('window.failReadingQuestion = true');
  await clickText('解釋這一句');
  await waitText('AI 暫時無法回答');
  await evaluate('window.failReadingQuestion = false');
  await clickText('重試這個問題');
  await waitText('用來提示主題');
  await clickText('斷句與助詞');
  await until(() => evaluate('document.querySelectorAll(".tutor-answer").length === 2'), 'reading answer history lost');
  await clickText('下一句');
  assert.equal(await evaluate('document.querySelectorAll(".tutor-answer").length'), 0, 'answer crossed sentences');
  await clickText('上一句');
  assert.equal(await evaluate('document.querySelectorAll(".tutor-answer").length'), 2, 'answer history lost when returning');
  assert.equal((await evaluate('window.lastReadingQuestion')).sentence, '0', 'AI asked about wrong sentence');
  await clickText('查第 1 句的單字');
  const lookedUp = `[...document.querySelectorAll('.lookup-word')].find(e => e.textContent.includes('病院'))`;
  await until(() => evaluate(`!!${lookedUp}?.querySelector('[aria-pressed="false"]')`), 'a word not met yet offers no way to learn it next');
  await evaluate(`${lookedUp}.querySelector('[aria-pressed]').click()`);
  await until(() => evaluate(`${lookedUp}.querySelector('[aria-pressed]').textContent.includes('已排入')`), 'learning a word next did not stick');
  assert.equal(await evaluate(`fetch('/ui/api/browse/item?key=' + encodeURIComponent('病院\\tびょういん')).then(r => r.json()).then(e => e.data.Mark)`), 'next', 'the server did not keep the word to learn next');
  await evaluate(`${lookedUp}.querySelector('[aria-pressed]').click()`);
  await until(() => evaluate(`!!${lookedUp}.querySelector('[aria-pressed="false"]')`), 'taking a word off the front did not stick');
  await clickText('把這 2 個字都排進先學');
  await waitText('這篇有 2 個字排在其他新字前面');
  assert.equal(await evaluate(`${lookedUp}.querySelector('[aria-pressed]').getAttribute('aria-pressed')`), 'true', 'a looked-up word should show it was queued with the text');
  await clickText('取消排入');
  await waitText('把這 2 個字都排進先學');
  assert.equal(await evaluate(`${lookedUp}.querySelector('[aria-pressed]').getAttribute('aria-pressed')`), 'false', 'a looked-up word should show it was taken back with the text');
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true, 'reading mobile overflow');
  assert.equal((await evaluate('window.lastReadingQuestion')).revision, 'first', 'question omitted the displayed article revision');
  await evaluate('window.readingRevision = "second"');
  await clickText('解釋這一句');
  await waitText('文章已更新');
  await clickText('下一句');
  await waitText('目前選擇第 2 / 2 句');
  assert.ok(await evaluate('[...document.querySelectorAll(".tutor button")].find(button => button.textContent.includes("解釋這一句")).disabled'), 'selecting another sentence allowed asking on stale content');
  await evaluate('window.readingRevision = "first"');
  await clickText('重新載入文章');
  await until(() => evaluate('[...document.querySelectorAll(".tutor button")].some(button => !button.disabled && button.textContent.includes("解釋這一句"))'), 'reloading the original revision left questions disabled');
  await evaluate('window.readingRevision = "second"');
  await clickText('解釋這一句');
  await waitText('文章已更新');
  await clickText('重新載入文章');
  await waitText('日本の秋（更新版）');
  await clickText('上一句');
  assert.equal(await evaluate('document.querySelectorAll(".tutor-answer").length'), 0, 'old answers carried over to a new article revision');
  await clickText('解釋這一句');
  await waitText('用來提示主題');
  assert.equal((await evaluate('window.lastReadingQuestion')).revision, 'second', 'asking after reload still used the old revision');
  await evaluate('document.querySelector(".tutor textarea").focus()');
  await send('Input.insertText', { text: '𠮷'.repeat(500) });
  await waitText('500 / 500 字');
  await clickText('送出問題');
  assert.equal((await evaluate('window.lastReadingQuestion')).question, '𠮷'.repeat(500), 'question was truncated by the browser');
  await clickText('文章列表');
  await clickText('Global Voices 日本語');
  await clickText('日本の秋');
  await waitText('由字典自動產生');
  assert.ok(await evaluate('document.querySelectorAll(".reading-text ruby rt").length > 0'), 'progress crossed source boundary');
  assert.ok((await text()).includes('CC BY 3.0'), 'license credit missing');
  await clickText('文章列表');
  await clickText('首頁');
  await waitText('訓練主題');
  console.log('PASS reading source switch, ruby, saved position, AI retry, article revision recovery and attribution');

  await goto('/ui/live');
  await waitText('AI 日文對話');
  await clickText('開始語音對話');
  await waitText('こんにちは。一緒に練習しましょう。');
  await waitText('本次剩餘');
  await clickText('靜音麥克風');
  assert.equal(await evaluate('window.liveTrack.enabled'), false, 'mute kept microphone active');
  await clickText('開啟麥克風');
  assert.equal(await evaluate('window.liveTrack.enabled'), true, 'unmute did not restore microphone');
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true, 'Live mobile overflow');
  await clickText('結束對話');
  await waitText('對話已結束');
  assert.equal(await evaluate('window.liveTrack.stopped'), true, 'ending kept microphone open');
  assert.ok((await text()).includes('こんにちは。一緒に練習しましょう。'), 'ending lost transcript');
  await evaluate('window.limitNextLive = true');
  await clickText('開始新對話');
  await waitText('目前已有對話或已達用量上限');
  assert.ok((await text()).includes('こんにちは。一緒に練習しましょう。'), 'a rejected restart erased the existing transcript');
  await waitText('後重試');
  assert.ok(await evaluate('[...document.querySelectorAll(".voice-panel button")].find(button => button.textContent.includes("重新嘗試")).disabled'), 'retry was allowed during the cooldown');
  await until(() => evaluate('[...document.querySelectorAll(".voice-panel button")].some(button => !button.disabled && button.textContent.includes("重新嘗試"))'), 'retry did not become available after the cooldown');
  await evaluate('window.liveReply = "新しい会話を始めましょう。"');
  await clickText('重新嘗試');
  await waitText('新しい会話を始めましょう。');
  assert.ok(!(await text()).includes('こんにちは。一緒に練習しましょう。'), 'a successful restart kept the previous transcript');
  await evaluate('window.liveTrack.stopped = false; window.dispatchEvent(new Event("pagehide"))');
  await waitText('對話已結束');
  assert.equal(await evaluate('window.liveTrack.stopped'), true, 'background left the microphone active');
  await clickText('首頁');
  console.log('PASS Live countdown, mute, rejected restart, transcript replacement and microphone cleanup (fake upstream)');

  await clickText('設定');
  await waitText('自動播放語音');
  await evaluate('window.failPreferences = 500');
  await click('input[type=checkbox]');
  await waitText('尚未同步');
  await reload();
  await waitText('設定已儲存至帳號');
  assert.equal(await evaluate('document.querySelector("input[type=checkbox]").checked'), false, 'pending settings lost on reload');
  await evaluate('window.failPreferences = 401');
  await click('input[type=checkbox]');
  await waitText('尚未同步');
  await evaluate('window.failPreferences = 0');
  await clickText('重試同步');
  await waitText('設定已儲存至帳號');
  await evaluate('window.failPreferences = 500');
  await click('input[type=checkbox]');
  await waitText('尚未同步');
  await evaluate('window.failPreferences = 0; window.dispatchEvent(new Event("online"))');
  await waitText('設定已儲存至帳號');
  await send('Network.enable');
  await send('Network.emulateNetworkConditions', { offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0 });
  await click('input[type=checkbox]');
  await waitText('尚未同步');
  await send('Network.emulateNetworkConditions', { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
  await waitText('設定已儲存至帳號');
  assert.equal(await evaluate('(async () => { const b = await (await fetch("/ui/api/bootstrap")).json(); return b.data.Preferences.Prefs.autoAudio; })()'), true, 'server did not store recovered preferences');
  await click('input[type=checkbox]');
  await waitText('設定已儲存至帳號');
  console.log('PASS failed settings, reload, HTTP 401, offline, explicit and online retries');

  await goto('/ui/browse?set=n5&q=&page=2');
  await waitText('下一頁');
  await evaluate('window.scrollTo(0, 450)');
  const listURL = await evaluate('location.pathname + location.search');
  const scroll = await evaluate('window.scrollY');
  await click('.word-row');
  await until(() => evaluate('document.querySelector("button.back")?.textContent.trim() === "詞庫"'), 'missing dictionary back action');
  await click('button.back');
  await waitText('下一頁');
  assert.equal(await evaluate('location.pathname + location.search'), listURL);
  assert.ok(Math.abs(await evaluate('window.scrollY') - scroll) < 5, 'on-screen return lost scroll');
  await click('.word-row');
  await until(() => evaluate('document.querySelector("button.back")?.textContent.trim() === "詞庫"'), 'missing dictionary back action');
  await evaluate('history.back()');
  await waitText('下一頁');
  assert.equal(await evaluate('location.pathname + location.search'), listURL);
  assert.ok(Math.abs(await evaluate('window.scrollY') - scroll) < 5, 'browser return lost scroll');
  console.log('PASS filtered paginated browse return and scroll');

  await goto('/ui/home');
  await waitText('訓練主題');
  await click('.more > summary');
  await waitText('關於與資料來源');
  await click('.more > summary');
  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
  await goto('/ui/review');
  await waitText('去練習');
  assert.equal(await evaluate('document.querySelectorAll("section.card").length'), 1, 'expected one compact empty review card');
  assert.equal(await evaluate('!!document.querySelector(".review-none") && !document.querySelector(".review-empty")'), true);
  await click('.review-none .primary');
  await waitText('訓練主題');
  await clickText('五十音');
  await waitQuestion('我不知道');
  assert.equal(await evaluate('document.querySelector(".round-auto input").checked'), false, 'new account must default to manual advancement');
  await clickText('我不知道');
  await waitText('先記起來');
  assert.ok(await evaluate(`(() => {
    const skip = document.querySelector('.compare .skipped .skip-tag');
    const ours = document.querySelector('.compare .ours');
    const verdict = document.querySelector('.verdict.skipped');
    const dock = document.querySelector('.dock .next');
    if (!skip || !ours || !verdict || !dock || document.querySelector('.verdict.bad')) return false;
    const oursBox = ours.getBoundingClientRect();
    const verdictBox = verdict.getBoundingClientRect();
    const dockBox = dock.getBoundingClientRect();
    return skip.textContent.trim() === '未作答' &&
      getComputedStyle(skip).textDecorationLine === 'none' &&
      getComputedStyle(verdict).borderTopStyle === 'dashed' &&
      verdict.textContent.includes('已加入錯題重試') &&
      oursBox.top >= 0 && verdictBox.bottom <= dockBox.top && dockBox.bottom <= innerHeight;
  })()`), 'skipped state should be neutral and visible with retry info above the fold');
  await evaluate('document.documentElement.classList.add("dark")');
  assert.ok(await evaluate(`(() => {
    const style = getComputedStyle(document.querySelector('.verdict.skipped'));
    return style.borderTopStyle === 'dashed' && style.color !== style.backgroundColor && style.borderTopColor !== style.backgroundColor;
  })()`), 'dark theme skipped verdict lost distinction');
  await evaluate('document.documentElement.classList.remove("dark")');
  await evaluate('document.querySelector(".kana-card .audio-buttons").scrollIntoView({ block: "center" })');
  assert.ok(await evaluate(`(() => {
    const play = document.querySelector('.kana-card .audio:not(.slow)').getBoundingClientRect();
    const slowBtn = document.querySelector('.kana-card .audio.slow');
    const slow = slowBtn.getBoundingClientRect();
    return slowBtn.textContent.trim() === '慢' &&
      play.width >= 44 && play.height >= 44 && slow.width >= 44 && slow.height >= 44 &&
      slow.left - play.right >= 6 && document.documentElement.scrollWidth <= innerWidth;
  })()`), 'zh-TW audio touch targets must reach 44x44 without overflow');
  await clickText('下一題');
  await waitQuestion('我不知道');
  await evaluate(`(() => { const option = [...document.querySelectorAll('.opt')].find(e => !e.textContent.trim().endsWith(window.lastQuestion.Answer)); if (!option) throw new Error('wrong option missing'); option.click(); })()`);
  await waitText('答錯了');
  assert.ok(await evaluate(`(() => {
    const theirs = document.querySelector('.compare .theirs .value');
    const verdict = document.querySelector('.verdict.bad');
    return !!theirs && !!verdict && getComputedStyle(theirs).textDecorationLine === 'line-through' &&
      getComputedStyle(verdict).borderTopStyle === 'solid' && verdict.textContent.includes('×');
  })()`), 'wrong state should show strikethrough and solid bad verdict');
  await clickText('下一題');
  await waitQuestion('我不知道');
  await click('.round-auto input');
  await send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
  await evaluate(`(() => { const option = [...document.querySelectorAll('.opt')].find(e => e.textContent.trim().endsWith(window.lastQuestion.Answer)); if (!option) throw new Error('answer option missing'); option.click(); })()`);
  await waitText('答對了');
  assert.ok(await evaluate(`(() => {
    const verdict = document.querySelector('.verdict.good');
    return !!verdict && getComputedStyle(verdict).borderTopStyle === 'solid' && verdict.textContent.includes('✓');
  })()`), 'correct state should show solid good verdict');
  await waitText('正確答案');
  await waitQuestion('我不知道');
  await click('[aria-label="結束本回合"]');
  await waitText('本回合結算');
  await waitText('再練習一次');
  assert.ok(await evaluate(`document.querySelector('.summary .score-ring').getAttribute('aria-label').includes('%')`), 'score should include an accessible percentage');
  assert.ok(await evaluate(`document.querySelector('.summary .dock').compareDocumentPosition(document.querySelector('.summary .list')) & Node.DOCUMENT_POSITION_FOLLOWING`), 'next actions should precede retries');
  await click('.list .row-btn');
  await waitQuestion('我不知道');
  await clickText('我不知道');
  await waitText('先記起來');
  await click('[aria-label="結束本回合"]');
  await waitText('本回合結算');
  await clickText('回首頁');
  await waitText('今日學習計畫');
  await goto('/ui/review');
  await waitText('錯誤本');
  await until(() => evaluate('!!document.querySelector(".row-btn")'), 'expected missed kana entry in review');
  assert.equal(await evaluate('document.querySelectorAll("section.card").length'), 1, 'expected only one active review category');
  assert.ok(await evaluate('document.querySelector("section.card h3").textContent.includes("五十音")'), 'expected missed kana category first');
  assert.equal(await evaluate('!!document.querySelector("details.review-empty") && !document.querySelector("details.review-empty").open'), true, 'empty categories should start collapsed');
  assert.ok(await evaluate('document.documentElement.scrollHeight < 750'), 'review page with one miss should stay compact');
  await click('details.review-empty summary');
  assert.ok(await evaluate('document.querySelector("details.review-empty").open && document.querySelectorAll(".review-empty-list li").length >= 5'), 'collapsed disclosure did not list empty categories');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 680, deviceScaleFactor: 1, mobile: true });
  await goto('/ui/home');
  await waitText('今日學習計畫');
  console.log('PASS wrong answer, skipped comparison, compact mistakes notebook, reduced-motion auto-next, summary, retry, home guidance');

  await goto('/ui/stats');
  await waitText('目前預估記憶率');
  await waitText('累計正確率');
  await waitText('沒有選項可挑時');
  await waitText('記住的比例（近 30 天）');
  await goto('/ui/role-play');
  await waitText('情境對話需要');
  assert.ok(!(await text()).includes('無法載入應用程式'));
  await clickText('回首頁');
  await waitText('今日學習計畫');
  await goto('/ui/quiz?mode=hiragana&direction=forward&set=seion&input=type');
  await until(() => evaluate('document.activeElement.matches(".typed input")'), 'typing input lacks focus');
  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 360, deviceScaleFactor: 1, mobile: true });
  await send('Input.insertText', { text: 'a' });
  await until(() => evaluate(`['.prompt', '.typed input', '.preview', '.typed .primary'].every(selector => {
    const box = document.querySelector(selector).getBoundingClientRect();
    return box.top >= document.querySelector('.roundbar').getBoundingClientRect().bottom && box.bottom <= visualViewport.height;
  })`), 'short viewport hides prompt or answer controls');
  await click('.typed .primary');
  await waitText('正確答案');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 680, deviceScaleFactor: 1, mobile: true });
  console.log('PASS stats labels, restricted role-play recovery and short typing viewport');

  await goto('/ui/courses');
  await waitText('我的課本');
  assert.equal((await text()).includes('找不到頁面'), false, '/ui/courses hit 404');

  await goto('/ui/quiz?kind=kanji&direction=pick&set=n5');
  await until(() => evaluate('!!document.querySelector(".opt") && !!window.lastQuestion?.Kanji?.Char && window.lastQuestion?.Direction === "pick"'), 'kanji quiz did not load');
  assert.equal(await evaluate('(() => { const h = document.querySelector(".prompt .hint")?.textContent ?? ""; return h.includes(window.lastQuestion.Kanji.Char); })()'), false, 'kanji meaning hint leaked the answer char');

  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 1, mobile: true });
  await goto('/ui/quiz?kind=onyomi');
  await waitText('先憑感覺猜');
  assert.equal(await evaluate('document.querySelector(".prompt").textContent.includes(window.lastQuestion.Onyomi.Zhuyin)'), true, 'the on\'yomi question should show the Mandarin sound');
  assert.equal((await text()).includes('這題背後的規則'), false, 'the rule should wait for the first guess');
  await click('.opt');
  await waitText('這題背後的規則');
  await waitText('看規則之前猜對');
  assert.ok(await evaluate('document.querySelector(".onyomi-rule").getBoundingClientRect().bottom < document.querySelector(".dock").getBoundingClientRect().top'), 'the rule should show above the Next button without scrolling');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 680, deviceScaleFactor: 1, mobile: true });
  await goto('/ui/onyomi');
  await waitText('音讀規則');
  assert.equal(await evaluate('document.querySelectorAll(".rule").length'), 10);
  assert.equal(await evaluate('[...document.querySelectorAll(".rule .sound")].filter(rule => rule.textContent.includes("→")).length'), 1, 'only the rule already met should be shown');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'on\'yomi rules overflow');

  await goto('/ui/home');
  await waitText('今日學習計畫');
  await click('.more > summary');
  await clickText('JLPT 模擬考');
  await waitText('JLPT N5 模擬考');
  await clickText('開始作答');
  await until(() => evaluate('document.querySelector(".roundbar .count")?.textContent?.trim().startsWith("1/")'), 'mock Q1 missing');
  await click('.opt');
  await until(() => evaluate('document.querySelector(".roundbar .count")?.textContent?.trim().startsWith("2/")'), 'mock Q2 missing');
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: '2', text: '2' });
  for (let i = 0; i < 3; i++) {
    await send('Input.dispatchKeyEvent', { type: 'keyDown', key: '2', text: '2', autoRepeat: true });
  }
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: '2', text: '2' });
  await until(() => evaluate('document.querySelector(".roundbar .count")?.textContent?.trim().startsWith("3/")'), 'mock Q3 missing');
  await evaluate('window.exits = []; window.confirm = message => { exits.push(message); return false; }');
  await click('button.back');
  await until(() => evaluate('exits.length === 1'), 'header Back discarded an active test');
  await evaluate('history.back()');
  await until(() => evaluate('exits.length === 2 && location.pathname === "/ui/mock"'), 'browser Back did not restore the exam URL');
  assert.ok(await evaluate('document.querySelector(".roundbar .count").textContent.trim().startsWith("3/")'), 'cancel lost the current question');
  await clickText('上一題');
  assert.ok(await evaluate('document.querySelectorAll(".opt")[1].getAttribute("aria-pressed") === "true"'), 'cancel lost a prior choice');
  await evaluate('window.confirm = () => true');
  await clickText('交卷');
  await waitText('模擬考成績');

  await goto('/ui/preferences');
  await waitText('介面語言');
  await click('input[type="radio"][value="en"]');
  await waitText('Auto-play audio');
  await reload();
  await waitText('Auto-play audio');
  await goto('/ui/home');
  await waitText('Today’s plan');
  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
  await checkHomeNavigation();
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English home overflow at 320');
  await evaluate('sessionStorage.noConversation = "1"');
  await reload();
  await waitText('Japanese Reading');
  assert.deepEqual(await evaluate('[...document.querySelectorAll(".activity")].map(b => b.innerText.trim())'), ['Japanese Reading']);
  assert.equal(await evaluate('document.querySelector(".day") === null'), true, 'unexpected daily plan');
  await checkHomeNavigation();
  await evaluate('sessionStorage.removeItem("noConversation")');
  await goto('/ui/quiz?mode=hiragana&direction=forward&set=seion');
  await waitQuestion("I don't know");
  await clickText("I don't know");
  await waitText('Save to remember');
  await evaluate('document.querySelector(".kana-card .audio-buttons").scrollIntoView({ block: "center" })');
  assert.ok(await evaluate(`(() => {
    const play = document.querySelector('.kana-card .audio:not(.slow)').getBoundingClientRect();
    const slowBtn = document.querySelector('.kana-card .audio.slow');
    const slow = slowBtn.getBoundingClientRect();
    return slowBtn.textContent.trim() === '0.7×' &&
      play.width >= 44 && play.height >= 44 && slow.width >= 44 && slow.height >= 44 &&
      slow.left - play.right >= 6 && document.documentElement.scrollWidth <= innerWidth;
  })()`), 'English audio touch targets must reach 44x44 without overflow');
  await goto('/ui/preferences');
  await waitText('Auto-play audio');
  await click('input[type="radio"][value="zh-TW"]');
  await waitText('自動播放語音');
  await waitText('設定已儲存至帳號');
  console.log('PASS direct SPA routes, kanji leak check, on\'yomi rules, mock keyboard flow, and i18n switch');

  await evaluate('sessionStorage.testTelegram = "yes"');
  await goto('/ui/live');
  await waitText('AI 日文對話');
  assert.ok(await evaluate('Telegram.WebApp.BackButton.visible && !document.querySelector("button.back")'), 'duplicated native navigation');
  assert.ok(await evaluate('document.documentElement.classList.contains("dark")'), 'Telegram dark mode missing');
  assert.ok(await evaluate('parseFloat(getComputedStyle(document.querySelector("main")).paddingTop) >= 40'), 'Telegram top insets missing');
  assert.ok(await evaluate(`document.querySelector('.privacy').getBoundingClientRect().bottom <= document.querySelector('.voice-panel .primary').getBoundingClientRect().top`), 'free chat disclosure follows the start action');
  await clickText('今日推薦');
  await waitText('點一杯飲料');
  assert.ok(await evaluate(`document.querySelector('.voice-panel .primary').getBoundingClientRect().bottom <= innerHeight && document.documentElement.scrollWidth <= innerWidth`), 'mission start must fit on a 320px Telegram screen');
  await evaluate('Telegram.WebApp.colorScheme = "light"; Telegram.WebApp.emit("themeChanged")');
  assert.equal(await evaluate('document.documentElement.classList.contains("dark")'), false, 'Telegram theme did not change');
  await evaluate('window.originalMic = navigator.mediaDevices.getUserMedia; navigator.mediaDevices.getUserMedia = async () => { throw new DOMException("Denied", "NotAllowedError"); }');
  await clickText('開始語音對話');
  await waitText('無法取得麥克風');
  await evaluate('navigator.mediaDevices.getUserMedia = window.originalMic');
  await clickText('重新嘗試');
  await waitText('こんにちは。一緒に練習しましょう。');
  await evaluate('Telegram.WebApp.emit("deactivated")');
  await waitText('對話已結束');
  assert.ok(await evaluate('window.liveTrack.stopped'), 'minimizing Telegram did not stop the mic');
  await evaluate('Telegram.WebApp.BackButton.press()');
  await waitText('今日學習計畫');
  assert.equal(await evaluate('Telegram.WebApp.BackButton.visible'), false, 'native back still visible on home');
  console.log('PASS simulated Telegram safe area, theme, back, microphone denial, retry and minimize');

  await click('.more > summary');
  await clickText('JLPT 模擬考');
  await waitText('開始作答');
  await clickText('開始作答');
  await click('.opt');
  await evaluate('Telegram.WebApp.showConfirm = (message, done) => { window.exitMessage = message; done(false); }; Telegram.WebApp.BackButton.press()');
  assert.ok(await evaluate('!!window.exitMessage && document.querySelector(".roundbar .count").textContent.trim().startsWith("2/")'), 'Telegram cancel lost the test');
  await evaluate('Telegram.WebApp.showConfirm = (_, done) => done(true); Telegram.WebApp.BackButton.press()');
  await waitText('今日學習計畫');
  console.log('PASS simulated Telegram exam exit and cancellation');

  await evaluate('sessionStorage.removeItem("testTelegram"); sessionStorage.localAccount = "1"');
  await send('Network.clearBrowserCookies');
  await goto('/ui/');
  await waitText('開始學習');
  await click('.login .primary');
  await waitText('今日學習計畫');
  assert.ok(await evaluate('document.querySelector(".textbook-entry").getBoundingClientRect().bottom <= innerHeight'), 'textbook entry below fold');
  const selectedTrack = () => evaluate('document.querySelector(".track-picker [aria-pressed=true]")?.textContent.trim()');
  const previousTrack = await selectedTrack();
  const pasteCourse = async expression => {
    await evaluate(`(() => {
      const field = document.querySelector('textarea[name=data]');
      field.value = ${expression};
      field.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
    await click('form .primary');
  };
  await click('.textbook-entry');
  await waitText('匯入課本');
  await pasteCourse('"{bad"');
  await waitText('第 1 行');
  assert.equal(await evaluate('document.querySelectorAll("[role=alert]").length'), 1);
  assert.equal(await evaluate('document.querySelector("textarea").value'), '{bad');
  assert.ok(!(await text()).includes('invalid character'));
  for (const i of [0, 1, 2]) {
    if (i) {
      await click('.textbook-entry');
      await waitText('匯入課本');
    }
    await click('details summary');
    await pasteCourse(`document.querySelectorAll("pre.code")[${i}].textContent`);
    await until(() => evaluate('!!document.querySelector(".current + p + button:enabled")'), 'example cannot start a drill');
    if (i === 0) {
      assert.ok(await evaluate(`(() => {
        const play = document.querySelector('.entry-audio .audio:not(.slow)').getBoundingClientRect();
        const slow = document.querySelector('.entry-audio .audio.slow').getBoundingClientRect();
        return play.width >= 44 && play.height >= 44 && slow.width >= 44 && slow.height >= 44 &&
          slow.left - play.right >= 6 && document.documentElement.scrollWidth <= innerWidth;
      })()`), 'course table audio touch targets must reach 44x44 without overflow');
      await click('.current + p + button');
      await waitText('記住了，考考我');
      assert.ok(await evaluate('!!document.querySelector(".learn .word-detail") && !document.querySelector(".opts")'), 'a new textbook word should be shown before its question');
      await waitQuestion('我不知道');
      await click('[aria-label="結束本回合"]');
    } else {
      await click(i === 1 ? '.keep-track' : '.use-course');
    }
    await until(() => evaluate('!!document.querySelector(".track-picker")'), 'home track missing');
    if (i < 2) assert.equal(await selectedTrack(), previousTrack);
  }
  const lessonSession = () => evaluate('document.querySelector(".day .primary")?.textContent.includes("開始短練習") && document.querySelector(".day .step[aria-current] strong")?.textContent === "本課新單字"');
  await until(lessonSession, 'the lesson plan should start a short session with its words');
  await reload();
  await until(lessonSession, 'the lesson plan should start a short session with its words after a reload');
  assert.notEqual(await selectedTrack(), previousTrack);
  console.log('PASS inline import validation, JSON/CSV/TSV examples, textbook drill and daily focus');

  await goto('/ui/params?kind=sentence');
  await waitText('看翻譯，也練聽力');
  await evaluate(`(() => {
    const spoken = 'これは机の上にある新しい本です。';
    const choices = ['這是桌上的新書。', '這是桌下的舊書。', '那是桌上的新書。', '這是椅子上的新書。'];
    const answer = { Direction: 'listening', Answer: choices[0], Speech: spoken, Audio: '', NextHref: '/ui/quiz?kind=sentence&direction=mixed' };
    window.spokenSentences = [];
    Object.defineProperty(window, 'speechSynthesis', { configurable: true, value: {
      getVoices: () => [], cancel() {},
      speak(line) { window.spokenSentences.push(line.text); setTimeout(() => { line.onstart?.(); line.onend?.(); }, 0); },
    } });
    const before = window.fetch;
    window.fetch = async (...args) => {
      if (String(args[0]).includes('/api/quiz?kind=sentence')) {
        window.sentenceRequest = String(args[0]);
        return new Response(JSON.stringify({ view: 'sentence_quiz', data: { ...answer, Prompt: spoken, Options: choices, ItemKey: spoken, Lesson: 1, PromptAudio: true } }));
      }
      if (String(args[0]).endsWith('/api/answer')) {
        window.sentenceAnswer = Object.fromEntries(args[1].body);
        return new Response(JSON.stringify({ view: 'sentence_result', data: { ...answer, Correct: false, Picked: choices[1], Prompt: spoken, AnswerRuby: [{ Text: 'これは', Reading: '' }, { Text: '机', Reading: 'つくえ' }, { Text: 'の上にある新しい本です。', Reading: '' }] } }));
      }
      return before(...args);
    };
  })()`);
  await click('.btn.primary.start');
  await waitText('聽句子，選出意思');
  assert.match(await evaluate('window.sentenceRequest'), /direction=mixed/);
  assert.ok(!(await text()).includes('新しい本'), 'a listening question must not show its sentence');
  await until(() => evaluate('!!document.querySelector(".opt:enabled")'), 'a played sentence should unlock its options');
  assert.deepEqual(await evaluate('window.spokenSentences'), ['これは机の上にある新しい本です。']);
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'listening question overflow');
  await click('.opt:nth-child(2)');
  await waitText('答錯了');
  assert.equal(await evaluate('window.sentenceAnswer.direction'), 'listening');
  assert.equal(await evaluate('document.querySelector(".prompt ruby rt")?.textContent'), 'つくえ', 'the answer should show the sentence that was played');
  assert.match(await evaluate('document.querySelector(".compare .ours").textContent'), /這是桌上的新書。/);
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'listening result overflow');
  console.log('PASS textbook sentence listening question and result');

  const courseID = await evaluate(`fetch('/ui/api/courses/import', { method: 'POST', body: new URLSearchParams({ data: JSON.stringify({ book: 'Acceptance', lessons: [1, 2, 3].map(lesson => ({ lesson, title: 'Part ' + lesson, words: [{ ja: '水', kana: 'みず', zh: '水' }], examples: [] })) }) }) }).then(r => r.json()).then(r => r.data.ID)`);
  await goto('/ui/courses');
  const cells = `[...[...document.querySelectorAll('.book')].find(book => book.textContent.includes('Acceptance'))?.querySelectorAll('.map .cell') ?? []]`;
  await until(() => evaluate(`${cells}.length === 3`), 'the textbook has no map');
  assert.ok(await evaluate(`${cells}.every(cell => { const box = cell.getBoundingClientRect(); return box.width >= 44 && box.height >= 44; })`), 'map cells need 44px touch targets');
  await evaluate(`${cells}[2].click()`);
  await until(() => evaluate(`location.search === '?id=${courseID}&lesson=3'`), 'a map cell did not open its lesson');
  assert.deepEqual(await evaluate(`[...document.querySelectorAll('.lesson[open] > summary strong')].map(e => e.textContent)`), ['Part 3'], 'the page should open on the lesson of the cell');
  assert.ok(await evaluate(`document.activeElement === document.querySelector('.lesson[open] > summary')`), 'the opened lesson should take the focus');
  assert.equal(await evaluate(`document.querySelector('select[name="lesson"]').value`), '1', 'looking at a lesson must not change the current one');
  assert.ok(await evaluate(`fetch('/ui/api/course/delete', { method: 'POST', body: new URLSearchParams({ id: ${courseID} }) }).then(r => r.ok)`), 'the textbook was not removed');
  console.log('PASS textbook map opens a lesson');
  await goto('/ui/');
  await until(() => evaluate('!!document.querySelector(".track-picker")'), 'home track missing');

  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 360, deviceScaleFactor: 1, mobile: true });
  await click('.more summary');
  await clickText('AI 助理');
  await waitText('建立權杖');
  for (const name of ['first', 'second']) {
    await evaluate(`document.querySelector('input[name=name]').value = '${name}'; window.scrollTo(0, document.body.scrollHeight)`);
    assert.ok(await evaluate('scrollY > 0'), 'token form should start below the fold');
    await clickText('建立權杖');
    await waitText(name);
    await waitText('複製權杖');
    assert.ok(await evaluate(`(() => {
      const card = document.querySelector('input[aria-label="你的新權杖"]').closest('section');
      const rect = card.getBoundingClientRect();
      return rect.top >= 0 && rect.bottom <= innerHeight;
    })()`), 'new token and copy button must be visible after creation');
  }
  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
  console.log('PASS one-time token visibility after consecutive creations');

  await goto('/ui/quiz?kind=vocab&direction=meaning_to_reading&set=n5');
  for (let tries = 0; ; tries++) {
    assert.ok(tries < 10, 'no kanji headword in ten meaning-to-word questions');
    await waitQuestion('我不知道');
    const answer = await evaluate('window.lastQuestion?.Answer ?? ""');
    const hasKanji = /\p{Script=Han}/u.test(answer);
    await clickText('我不知道');
    await waitText('先記起來');
    if (hasKanji) {
      assert.ok(await evaluate(`(() => {
        const ours = document.querySelector('.compare .ours .value');
        const rt = ours?.querySelector('ruby rt');
        if (!rt || rt.getBoundingClientRect().height === 0) return false;
        const base = ours.cloneNode(true);
        base.querySelectorAll('rt').forEach(e => e.remove());
        return base.textContent.trim() === window.lastQuestion.Answer;
      })()`), 'kanji correction should carry furigana over the whole answer');
      break;
    }
    await clickText('下一題');
  }
  console.log('PASS furigana on a kanji correction');

  await goto('/ui/quiz?kind=kana&mode=hiragana&direction=forward&set=seion&input=choice');
  await waitQuestion('我不知道');
  await clickText('我不知道');
  await waitText('先記起來');
  await reload();
  await waitQuestion('我不知道');
  assert.match(await evaluate('document.querySelector(".roundbar .count").textContent'), /^1\s*\/\s*10$/, 'reloading mid-round should continue the round');
  await goto('/ui/home');
  await waitText('接著上次的練習');
  assert.equal(await evaluate('[...document.querySelectorAll("main .primary")].filter(e => e.checkVisibility()).length'), 1, 'an unfinished round should hold the only main button');
  assert.ok(await evaluate('document.querySelector(".resume .primary") !== null && document.querySelector(".day .primary") === null'), 'the plan should give way to the unfinished round');
  await click('.resume .primary');
  await waitQuestion('我不知道');
  assert.match(await evaluate('document.querySelector(".roundbar .count").textContent'), /^1\s*\/\s*10$/, 'resumed round lost its tally');
  await click('[aria-label="結束本回合"]');
  await waitText('本回合結算');
  assert.match(await evaluate('document.querySelector(".score-ring").textContent'), /0\s*\/\s*1/, 'summary of a resumed round lost its first answer');
  await clickText('回首頁');
  await until(() => evaluate('!!document.querySelector(".day")'), 'home did not show today\'s plan');
  assert.equal(await evaluate('document.querySelector(".resume")'), null, 'a finished round should not be offered again');
  console.log('PASS resume an interrupted round after a reload and from home');

  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
  await send('Page.setFontSizes', { fontSizes: { standard: 32, fixed: 26 } });
  await goto('/ui/home');
  await until(() => evaluate('!!document.querySelector(".day .step strong")'), 'home did not show today\'s plan at 200% text');
  assert.ok(await evaluate(`[...document.querySelectorAll('.day .step')].every(step => step.querySelector('.label').getBoundingClientRect().width >= step.getBoundingClientRect().width / 2) &&
    document.documentElement.scrollWidth <= innerWidth`), 'plan step names must keep the width of the step at 200% text');
  await goto('/ui/review');
  await until(() => evaluate('!!document.querySelector(".row-btn")'), 'weak spots missing at 200% text');
  assert.ok(await evaluate(`[...document.querySelectorAll('.row-main')].every(main => {
    const label = main.querySelector('span');
    const lines = Math.round(label.getBoundingClientRect().height / parseFloat(getComputedStyle(label).lineHeight));
    return lines === 1 || label.getBoundingClientRect().width >= main.getBoundingClientRect().width - 1;
  }) && document.documentElement.scrollWidth <= innerWidth`), 'weak-spot labels must not be squeezed beside their counts at 200% text');
  await goto('/ui/reading?source=n5&id=n5-01');
  await until(() => evaluate('!!document.querySelector(".reading-text ruby rt")'), 'reading ruby missing at 200% text');
  assert.ok(await evaluate(`parseFloat(getComputedStyle(document.querySelector('.reading-text rt')).fontSize) >= 18 &&
    document.documentElement.scrollWidth <= innerWidth`), 'furigana must grow with the text size without overflow');
  await send('Page.setFontSizes', { fontSizes: { standard: 16, fixed: 13 } });
  console.log('PASS 200% text on home, weak spots and furigana at 320px');

  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 680, deviceScaleFactor: 1, mobile: true });
  await evaluate(`Promise.all([1, 2, 3].map(() => fetch('/ui/api/auth?local=true', { method: 'POST', credentials: 'omit' }))).then(() => true)`);
  await goto('/ui/preferences');
  await waitText('自動播放語音');
  await clickText('已登入的裝置');
  await waitText('這台裝置');
  const deviceCount = () => evaluate('document.querySelectorAll(".devices li").length');
  assert.equal(await deviceCount(), 4, 'every signed-in device should be listed');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'devices page overflow at 320');
  await click('.devices form button');
  await until(async () => await deviceCount() === 3, 'signing one device out did not remove it');
  await evaluate('window.confirm = () => true');
  await clickText('登出其他所有裝置');
  await until(async () => await deviceCount() === 1, 'signing the others out did not leave one device');
  await clickText('產生登入碼');
  await until(() => evaluate('!!document.querySelector(".new-code")'), 'no sign-in code was shown');
  const signInCode = await evaluate('document.querySelector(".new-code").textContent');
  assert.match(signInCode, /^[0-9A-Z]{4}-[0-9A-Z]{4}$/);
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'sign-in code overflow at 320');
  await clickText('登出這台裝置');
  await waitText('開始學習');
  const enterCode = async code => {
    await evaluate(`(() => { const input = document.querySelector('.login .code'); input.value = ${JSON.stringify(code)}; input.dispatchEvent(new Event('input', { bubbles: true })); input.form.requestSubmit(); })()`);
  };
  await enterCode(signInCode.toLowerCase().replace('-', ' '));
  await waitText('訓練主題');
  await goto('/ui/devices');
  await waitText('登出這台裝置');
  await clickText('登出這台裝置');
  await waitText('開始學習');
  await goto('/ui/home');
  await waitText('開始學習');
  await click('.login .primary');
  await waitText('訓練主題');
  console.log('PASS signed-in devices, signing others out, a code for a new device and signing out');

  await goto('/ui/devices');
  await clickText('登出這台裝置');
  await clickText('使用 Example 登入');
  await waitText('還沒有連結到這裡的學習者');
  await click('.login .primary');
  await waitText('訓練主題');
  await goto('/ui/devices');
  await clickText('連結 Example');
  await waitText('已連結 Example');
  await waitText('learner@example.com');
  await clickText('登出這台裝置');
  await clickText('使用 Example 登入');
  await waitText('訓練主題');
  await goto('/ui/devices');
  await clickText('解除連結');
  await until(() => evaluate('!document.body.textContent.includes("learner@example.com")'), 'the linked account was not removed');
  console.log('PASS linking an outside account and signing in with it');

  await goto('/ui/reading?source=own');
  await waitText('選字幕檔');
  const pickFile = (name, content) => evaluate(`(() => {
    const files = new DataTransfer();
    files.items.add(new File([${JSON.stringify(content)}], ${JSON.stringify(name)}));
    const input = document.querySelector('form input[type=file]');
    input.files = files.files;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await pickFile('notes.srt', '今日は学校へ行きます。');
  await waitText('讀不出這個檔案的台詞');
  const clock = seconds => `00:${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;
  const cues = Array.from({ length: 80 }, (_, i) => `${i + 1}\n${clock(i * 3)},000 --> ${clock(i * 3 + 2)},000\n（花子）${i % 2 ? '学校で本を読む。' : '<i>明日は休む。</i>'}\n`);
  await pickFile('朝の駅 01 [1080p].ja.srt', cues.join('\n'));
  await waitText('取出 80 句台詞');
  assert.equal(await evaluate('document.querySelector("form input[name=title]").value'), '朝の駅 01', 'the file did not name the text');
  assert.equal(await evaluate('document.querySelector("form textarea").value.split("\\n")[1]'), '学校で本を読む。', 'subtitle marks were kept');
  await clickText('存起來開始讀');
  await waitText('先學常出現的字');
  await clickText('個字排進先學');
  await waitText('都排在其他新字前面了');
  assert.ok(await evaluate('[...document.querySelectorAll(".frequent .lookup-word .btn")].every(button => button.getAttribute("aria-pressed") === "true")'), 'a frequent word was not queued');
  assert.equal(await evaluate('document.querySelectorAll(".reading-text .sentence").length'), 20, 'a long text is not cut into pages');
  await clickText('下一頁');
  await waitText('第 2 / 4 頁');
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true, 'imported text mobile overflow');
  await clickText('取消排入');
  await waitText('個字排進先學');
  await evaluate('window.confirm = () => true');
  await clickText('刪除這篇文章');
  await waitText('還沒有文章。');
  console.log('PASS subtitle import, the words to learn first and the pages of a long text');

  const fill = (selector, value) => evaluate(`(() => { const field = document.querySelector(${JSON.stringify(selector)}); field.value = ${JSON.stringify(value)}; field.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  const emptyForm = () => evaluate(`document.querySelector('form textarea').value === '' && document.querySelector('form input[name=title]').value === '' && document.querySelector('form .btn.primary').disabled`);
  assert.ok(await emptyForm(), 'the form still holds the text that was just saved');
  await fill('form textarea', 'No Japanese here.');
  await clickText('存起來開始讀');
  await waitText('這段文字裡沒有假名');
  assert.equal(await evaluate('document.querySelector("form textarea").value'), 'No Japanese here.', 'a rejected text was thrown away');
  await fill('form textarea', '朝、駅で友だちに会いました。\nパンを買って、公園で食べました。');
  await clickText('存起來開始讀');
  await waitText('目前選擇第 1 / 2 句');
  assert.equal(await evaluate('document.querySelector(".article-head h2").textContent'), '朝、駅で友だちに会いました。', 'a text without a title is named after its first sentence');
  assert.match(await evaluate('location.search'), /^\?source=own&id=own-\d+$/);
  await reload();
  await waitText('目前選擇第 1 / 2 句');
  await click('.back');
  await waitText('選字幕檔');
  assert.equal(await evaluate('document.querySelectorAll(".article-link").length'), 1, 'the saved text is not in the list');
  await clickText('朝、駅で友だちに会いました。');
  await waitText('目前選擇第 1 / 2 句');
  await evaluate('window.confirm = () => false');
  await clickText('刪除這篇文章');
  assert.ok((await text()).includes('目前選擇第 1 / 2 句'), 'a text was deleted without a yes');
  await evaluate('window.confirm = () => true');
  await clickText('刪除這篇文章');
  await waitText('還沒有文章。');
  console.log('PASS a pasted text, from a rejected one to reading it again and deleting it');

  await waitText('先練熟 30 個字');
  const markWords = mark => evaluate(`(async () => {
    const keys = [];
    for (let href = '/ui/browse?set=n5'; keys.length < 30;) {
      const { data } = await (await fetch(href.replace('/ui/', '/ui/api/'))).json();
      keys.push(...data.Rows.map(row => row.Kanji + '\\t' + row.Kana));
      href = data.NextHref;
    }
    for (const key of keys) await fetch('/ui/api/browse/item/mark', { method: 'POST', body: new URLSearchParams({ key, mark: ${JSON.stringify(mark)} }) });
  })()`);
  await markWords('known');
  await goto('/ui/reading?source=own');
  await clickText('用我會的字寫一篇');
  await waitText('AI 暫時無法回答');
  await clickText('用我會的字寫一篇');
  await waitText('正在寫，可能要半分鐘');
  assert.ok(await evaluate('[...document.querySelectorAll("section.card .btn")].find(button => button.textContent.includes("正在寫")).disabled'), 'a second text can be asked for while one is being written');
  assert.ok(!(await text()).includes('AI 暫時無法回答'), 'the old failure is still shown');
  await until(() => evaluate('!!window.finishStory'), 'the second request for a text was not sent');
  await evaluate('window.finishStory()');
  await waitText('目前選擇第 1 / 2 句');
  assert.equal(await evaluate('document.querySelector(".article-head h2").textContent'), '公園の猫', 'the text the AI wrote did not open');
  assert.equal(await evaluate('window.storyRequests'), 2);
  await evaluate('window.confirm = () => true');
  await clickText('刪除這篇文章');
  await waitText('還沒有文章。');
  await markWords('unmark');
  console.log('PASS a text from the AI, once enough words are known, after a failure (fake AI)');

  const missed = '病院\tびょういん';
  assert.equal(await evaluate(`fetch('/ui/api/answer', { method: 'POST', body: new URLSearchParams({ kind: 'vocab', key: ${JSON.stringify(missed)}, direction: 'kanji_to_reading', picked: '', input: 'choice', set: 'n5' }) }).then(r => r.status)`), 200);
  const restedUntil = `${new Date(Date.now() + 14 * 86400_000).toISOString().slice(0, 19)}Z`;
  const db = new DatabaseSync(join(dir, 'test.db'), { timeout: 5000 });
  try {
    db.prepare(`INSERT OR REPLACE INTO card_rests (user_id, item_kind, item_key, direction, rested_until)
      SELECT user_id, item_kind, item_key, direction, ? FROM progress WHERE item_kind = 'vocab' AND item_key = ? AND direction = 'kanji_to_reading'`).run(restedUntil, missed);
    db.prepare(`UPDATE progress SET due_at = ? WHERE item_kind = 'vocab' AND item_key = ? AND direction = 'kanji_to_reading'`).run(restedUntil, missed);
  } finally { db.close(); }
  const restingCards = () => evaluate(`fetch('/ui/api/home').then(r => r.json()).then(e => e.data.Resting ?? 0)`);
  assert.equal(await restingCards(), 1);
  await goto('/ui/review');
  await waitText('休息中的卡');
  assert.ok((await text()).includes('病院（びょういん）'), 'the resting card is not named');
  assert.match(await text(), /回來，累計錯 \d+ 次/);
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true, 'resting cards mobile overflow');
  await clickText('今天就複習');
  await waitText('已排進今天的複習。');
  assert.ok(!(await text()).includes('休息中的卡'), 'a card called back is still shown as resting');
  assert.equal(await restingCards(), 0);
  await reload();
  await waitText('錯誤本');
  assert.ok(!(await text()).includes('休息中的卡'), 'a card called back rests again after a reload');
  console.log('PASS a resting card, called back to today');

  assert.deepEqual((await send('Page.getInstallabilityErrors')).installabilityErrors, [], 'Chrome should offer to install the app');
  await evaluate('navigator.serviceWorker.ready.then(() => true)');
  await reload();
  await until(() => evaluate('!!navigator.serviceWorker.controller'), 'the service worker should control the page');
  assert.ok(await evaluate(`(async () => {
    const urls = [];
    for (const key of await caches.keys()) for (const request of await (await caches.open(key)).keys()) urls.push(new URL(request.url).pathname);
    return urls.length > 1 && urls.every(path => path === '/ui/' || path.startsWith('/ui/_app/immutable/'));
  })()`), 'only the app\'s own files may be stored on the device');
  await send('Browser.grantPermissions', { origin, permissions: ['notifications'] });
  const registrations = [];
  ws.addEventListener('message', ({ data }) => {
    const { method, params } = JSON.parse(data);
    if (method === 'ServiceWorker.workerRegistrationUpdated') registrations.push(...params.registrations);
  });
  await send('ServiceWorker.enable');
  await until(() => registrations.length > 0, 'Chrome did not report the service worker');
  await send('ServiceWorker.deliverPushMessage', { origin, registrationId: registrations[0].registrationId, data: JSON.stringify({ title: '今天有 3 題複習', body: '本週目前 2/7 天。' }) });
  await until(() => evaluate(`navigator.serviceWorker.ready.then(r => r.getNotifications()).then(list => list.some(n => n.title === '今天有 3 題複習' && n.body === '本週目前 2/7 天。'))`), 'a pushed reminder did not become a notification');
  console.log('PASS a pushed reminder shows as a notification');
  const stopped = new Promise(resolve => server.once('exit', resolve));
  server.kill();
  await stopped;
  await goto('/ui/stats');
  await waitText('無法載入應用程式');
  assert.ok(await evaluate(`[...document.querySelectorAll('button')].some(b => b.textContent.includes('重試'))`), 'an unreachable server should offer a retry');
  console.log('PASS installable app and its own screen when the server is unreachable');

  const joinSocket = createServer();
  await new Promise(resolve => joinSocket.listen(0, '127.0.0.1', resolve));
  const joinPort = joinSocket.address().port;
  await new Promise(resolve => joinSocket.close(resolve));
  const joinOrigin = `http://localhost:${joinPort}`;
  const joinDB = join(dir, 'join.db');
  const env = {
    ...process.env, DB_PATH: joinDB, UI_LISTEN: `127.0.0.1:${joinPort}`, PUBLIC_URL: joinOrigin, ALLOWED_USER_IDS: '1', ADMIN_USER_ID: '1', JOIN_REQUESTS_ENABLED: 'true',
    OIDC_ISSUER: `http://127.0.0.1:${provider.address().port}`, OIDC_CLIENT_ID: 'acceptance', OIDC_CLIENT_SECRET: 'acceptance', OIDC_NAME: 'Example',
  };
  joinServer = spawn(resolve('build/bot'), { env, stdio: 'ignore' });
  await until(async () => { try { return (await fetch(`${joinOrigin}/ui/health`)).ok; } catch { return false; } }, 'the server that takes requests did not start');
  const gotoJoin = async (path, shows) => {
    await send('Page.navigate', { url: joinOrigin + path });
    await until(() => evaluate(`location.pathname === ${JSON.stringify(path)}`), 'page did not open');
    await waitText(shows);
  };
  const signInAsAdmin = async () => {
    const [code] = execFileSync(resolve('build/bot'), ['sign-in-code'], { env, encoding: 'utf8' }).match(/[0-9A-Z]{4}-[0-9A-Z]{4}/);
    await enterCode(code);
    await waitText('訓練主題');
  };
  const signOut = async () => {
    await gotoJoin('/ui/devices', '登出這台裝置');
    await clickText('登出這台裝置');
    await waitText('用 Example 申請加入');
  };
  const checkWidths = async page => {
    for (const width of [320, 390]) {
      await send('Emulation.setDeviceMetricsOverride', { width, height: 844, deviceScaleFactor: 1, mobile: true });
      assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), `${page} overflows at ${width}`);
    }
  };
  ws.addEventListener('message', ({ data }) => {
    if (JSON.parse(data).method === 'Page.javascriptDialogOpening') void send('Page.handleJavaScriptDialog', { accept: true });
  });

  person = { sub: '2', email: 'a.rather.long.address.of.someone.new@mail.example.com' };
  await gotoJoin('/ui/', '使用 Example 登入');
  await clickText('使用 Example 登入');
  await waitText('可以在下面申請加入');
  await clickText('用 Example 申請加入');
  await waitText('申請已送出');
  await checkWidths('the sign-in page');
  await clickText('使用 Example 登入');
  await waitText('你的申請還在等候處理');
  assert.equal(await evaluate(`fetch('/ui/api/home').then(r => r.status)`), 401, 'a pending visitor got in');

  await signInAsAdmin();
  await gotoJoin('/ui/admin', '申請加入');
  await waitText('a.rather.long.address');
  await waitText('沒有驗證過這個地址');
  await checkWidths('the admin page');
  await clickText('核准');
  await waitText('由你核准');
  await waitText('目前沒有人在等候');
  assert.deepEqual(await evaluate(`[...document.querySelectorAll('.toggle input')].map(input => input.checked)`), [false, false], 'a new account should have neither AI nor audio');
  await click('.toggle input');
  await until(() => evaluate(`document.querySelector('.toggle input').checked`), 'turning AI on did not stick');
  await checkWidths('the admin page with an account');
  await signOut();

  await clickText('使用 Example 登入');
  await waitText('訓練主題');
  await signOut();
  await signInAsAdmin();
  await gotoJoin('/ui/admin', '申請加入');
  await clickText('停用');
  await waitText('已停用');
  await signOut();
  await clickText('使用 Example 登入');
  await waitText('這個帳號不能再使用這台伺服器');
  console.log('PASS asking to join, approval, account rights and suspension');

  const englishSocket = createServer();
  await new Promise(resolve => englishSocket.listen(0, '127.0.0.1', resolve));
  const englishPort = englishSocket.address().port;
  await new Promise(resolve => englishSocket.close(resolve));
  const englishOrigin = `http://127.0.0.1:${englishPort}`;
  englishServer = spawn(resolve('build/english-web'), ['--local-user-id=1', '--mcp-enabled', '--gemini-api-key=acceptance-fake-key', `--ui-listen=127.0.0.1:${englishPort}`, `--db-path=${join(dir, 'english.db')}`], { stdio: 'ignore' });
  await until(async () => { try { return (await fetch(`${englishOrigin}/ui/health`)).ok; } catch { return false; } }, 'the English app did not start');
  await send('Page.navigate', { url: `${englishOrigin}/ui/` });
  await until(() => evaluate(`location.origin === ${JSON.stringify(englishOrigin)}`), 'the English app did not open');
  await evaluate('sessionStorage.localAccount = "1"');
  await reload();
  await clickText('開始學習');
  const ownDrill = `[...document.querySelectorAll('.drill')].find(e => e.textContent.includes('不規則動詞過去式'))`;
  await until(() => evaluate(`!!${ownDrill}`), 'home did not list the drill the app brought');
  assert.equal(await evaluate(`${ownDrill}.querySelector('.badge').textContent`), '過');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English home overflow');
  await evaluate(`${ownDrill}.querySelector('.drill-gear').click()`);
  await waitText('選出這個動詞的過去式。');
  await click('.btn.primary.start');
  await waitText('新題目');
  await clickText('記住了，考考我');
  await waitText('我不知道');
  assert.equal(await evaluate('document.querySelectorAll(".opt").length'), 4);
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'app drill question overflow');
  await click('.opt');
  await until(() => evaluate('!!document.querySelector(".compare .reading")'), 'the answer should show its pronunciation');
  console.log('PASS a drill the English app brings itself, from home to an answer');

  await send('Page.navigate', { url: `${englishOrigin}/ui/course?id=1` });
  await waitText('可練習的 20 個字裡已熟練 0 個');
  await waitText('做這一課的小測');
  await evaluate(fakeSpeech);
  await click('.entry-audio .audio');
  assert.equal(await evaluate('window.spokenWord'), await evaluate('document.querySelector(".entry-word").textContent.trim()'), 'the audio button should say the word, not its IPA');
  await clickText('複習到這一課');
  await waitQuestion('選出意思相同的單字');
  assert.equal(await evaluate('new URLSearchParams(location.search).get("kind")'), 'lesson_word');
  assert.equal(await evaluate('document.querySelectorAll(".opt").length'), 4);
  console.log('PASS a lesson of the English course counts, says and drills its words');

  await send('Page.navigate', { url: `${englishOrigin}/ui/course?id=1` });
  await clickText('排到這一課的例句語序（11 句）');
  await until(() => evaluate('!!document.querySelector(".learn-example")'), 'a new sentence should be shown first');
  const sentence = await evaluate('document.querySelector(".learn-example").firstChild.textContent.trim()');
  await clickText('記住了，考考我');
  await waitText('排成這句英文');
  for (let rest = sentence; rest !== '';) {
    const piece = await evaluate(`(() => {
      const b = [...document.querySelectorAll('.order-bank .chunk')].find(b => \`\${${JSON.stringify(rest)}} \`.startsWith(\`\${b.textContent} \`));
      b?.click();
      return b?.textContent ?? '';
    })()`);
    assert.ok(piece, `no piece starts "${rest}"`);
    rest = rest.slice(piece.length).trimStart();
    await sleep(50);
  }
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English word order overflow');
  await clickText('送出');
  await waitText('答對了');
  assert.ok((await evaluate('document.querySelector(".order-card .chunks").textContent')).includes(' / '), 'the pieces of an English sentence need space around the slash');
  console.log('PASS putting a sentence of the English course in order');

  await send('Page.navigate', { url: `${englishOrigin}/ui/course?id=1` });
  await clickText('單字填空到這一課（20 個）');
  await until(() => evaluate('!!document.querySelector(".learn-word .learn-text") && !!document.querySelector(".learn-word .learn-example")'), 'a new word should be shown first, with a sentence that uses it');
  const filled = await evaluate('document.querySelector(".learn-example").firstChild.textContent.trim()');
  await clickText('記住了，考考我');
  await until(() => evaluate('document.querySelectorAll(".opt").length === 4 && !!document.querySelector(".prompt .translation")'), 'the blank should come with its translation and four words');
  const blanked = await evaluate('document.querySelector(".prompt.sentence p").textContent.trim()');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English fill-in overflow');
  const [before, after] = blanked.split('　');
  const missing = filled.slice(before.length, filled.length - after.length);
  assert.equal(`${before}${missing}${after}`, filled, 'the blank should stand in the sentence just shown');
  await evaluate(`[...document.querySelectorAll('.opt')].find(b => b.querySelector('span').textContent === ${JSON.stringify(missing)}).click()`);
  await waitText('答對了');
  assert.ok((await evaluate('document.querySelector(".prompt.sentence p").textContent')).includes(filled), 'the result should show the whole sentence');
  console.log('PASS filling a word into a sentence of the English course');

  await send('Page.navigate', { url: `${englishOrigin}/ui/course?id=1` });
  await clickText('練習到這一課的文法（2 個）');
  await until(() => evaluate('!!document.querySelector(".learn-grammar .pattern") && !!document.querySelector(".learn-grammar .learn-example")'), 'a new grammar point should be explained first, with another sentence that uses it');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English grammar overflow');
  await clickText('記住了，考考我');
  await until(() => evaluate('document.querySelectorAll(".opt").length === 4 && !!document.querySelector(".prompt .translation")'), 'the blank should come with its translation and four forms');
  const pointed = await evaluate(`(async () => {
    const [before, after] = document.querySelector('.prompt.sentence p').textContent.trim().split('　');
    const { data } = await (await fetch('/ui/api/course?id=1')).json();
    const sentence = data.Lessons[0].Examples.find((e) => e.JA.startsWith(before) && e.JA.endsWith(after)).JA;
    const form = sentence.slice(before.length, sentence.length - after.length);
    [...document.querySelectorAll('.opt')].find((b) => b.querySelector('span').textContent === form).click();
    return sentence;
  })()`);
  await waitText('答對了');
  assert.ok((await evaluate('document.querySelector(".prompt.sentence p").textContent')).includes(pointed), 'the result should show the whole sentence');
  assert.ok(await evaluate('!!document.querySelector(".grammar-card .pattern")'), 'the result should explain the point');
  console.log('PASS filling a grammar point into a sentence of the English course');

  await send('Page.navigate', { url: `${englishOrigin}/ui/home` });
  await evaluate('sessionStorage.setItem("serverReading", "1")');
  await clickText('英文閱讀');
  await waitText('還沒有文章');
  assert.ok(await evaluate('!document.querySelector("input[type=file]") && !document.body.innerText.includes("ふりがな")'), 'English reading should offer nothing made for Japanese');
  await evaluate(`(() => {
    const field = document.querySelector('textarea[name=text]');
    field.value = 'We postponed the launch. She carried out the plan.';
    field.dispatchEvent(new Event('input', { bubbles: true }));
  })()`);
  await clickText('存起來開始讀');
  await until(() => evaluate('document.querySelectorAll(".sentence").length === 2'), 'the text should open, cut into sentences');
  await evaluate('document.querySelectorAll(".sentence")[1].click()');
  await clickText('查第 2 句的單字');
  await until(() => evaluate('[...document.querySelectorAll(".lookup strong")].map((e) => e.textContent).join() === "carry out,plan"'), 'the words of the sentence should be looked up');
  assert.ok(await evaluate('!!document.querySelector(".lookup .gloss") && document.documentElement.scrollWidth <= innerWidth'), 'words should carry a meaning and fit the screen');
  await waitText('拆解句子結構');
  console.log('PASS reading an own English text and looking up its words');

  await click('[aria-label="把「plan」加入練習"]');
  await until(() => evaluate('document.querySelector(".study-word input")?.value.length > 0'), 'the form should start with the meaning of the dictionary');
  await evaluate(`(() => {
    const field = document.querySelector('.study-word input');
    field.value = '計畫（上線用）';
    field.dispatchEvent(new Event('input', { bubbles: true }));
  })()`);
  await clickText('存起來練習');
  await waitText('已加入');
  await send('Page.navigate', { url: `${englishOrigin}/ui/reading` });
  await waitText('我的生字（1）');
  await send('Page.navigate', { url: `${englishOrigin}/ui/home` });
  await waitText('先學你加入的 1 個字');
  await send('Page.navigate', { url: `${englishOrigin}/ui/reading` });
  await waitText('我的生字（1）');
  await click('[aria-label="修改「plan」的意思，或移除"]');
  await clickText('移除');
  await until(() => evaluate('!document.querySelector(".study-word")'), 'a removed word should leave the list');
  console.log('PASS saving a word of an English text to study, finding it in the plan and removing it');

  await send('Page.navigate', { url: `${englishOrigin}/ui/home` });
  await waitText('逐句跟讀');
  await evaluate(fakeRecorder);
  await evaluate(fakeSpeech);
  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
  await clickText('逐句跟讀');
  await waitText('剩下 3 句');
  assert.equal(await evaluate('location.pathname'), '/ui/shadow');
  assert.equal((await fetch(`${englishOrigin}/ui/shadow`)).status, 200, 'the shadowing page should open from its address');
  for (const left of [3, 2, 1]) {
    await waitText(`剩下 ${left} 句`);
    await until(() => evaluate('window.spokenWord === document.querySelector(".shadow p").textContent'), 'the sentence should be read aloud');
    await clickText('開始錄音');
    await clickText('停止錄音');
    await waitText('這次跟讀得如何');
    assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English shadowing overflow at 320');
    await clickText(left === 1 ? '再練一次' : '順暢');
  }
  await waitText('本輪完成');
  await waitText('重練不熟的句子（1）');
  await clickText('今日學習計畫');
  await waitText('3 / 3');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 680, deviceScaleFactor: 1, mobile: true });
  console.log('PASS shadowing the sentences of the English course from home');

  await send('Page.navigate', { url: `${englishOrigin}/ui/live` });
  await waitText('AI 英文對話');
  await waitText("Hi! I'd like to practice my English.");
  assert.ok(!/[ぁ-んァ-ヶ]/.test(await text()), 'the English voice chat shows Japanese');
  await evaluate('window.liveReply = "Good morning! What did you work on yesterday?"');
  await clickText('開始語音對話');
  await waitText('Good morning! What did you work on yesterday?');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English voice chat overflow');
  await clickText('結束對話');
  await waitText('對話已結束');
  assert.equal(await evaluate('window.liveTrack.stopped'), true, 'ending the English chat kept the microphone open');
  console.log('PASS a voice chat in English (fake upstream)');

  await send('Page.navigate', { url: `${englishOrigin}/ui/role-play` });
  await waitText('每日站會');
  await waitText('說昨天做完什麼、今天要做什麼，還有一件卡住的事');
  await waitText('在咖啡店點飲料');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'English role-play overflow');
  console.log('PASS the scenes at work in the English role-play');

  await send('Emulation.setDeviceMetricsOverride', { width: 320, height: 680, deviceScaleFactor: 1, mobile: true });
  await send('Page.navigate', { url: `${englishOrigin}/ui/word?key=${encodeURIComponent('as soon as possible')}` });
  await waitText('第 6 課');
  await waitText('答對 0 次，答錯 0 次');
  assert.ok(!(await text()).includes('產生記憶法'), 'a word never missed offers a memory aid');
  assert.ok(await evaluate('document.documentElement.scrollWidth <= innerWidth'), 'course word overflow at 320');
  await clickText('錯誤本');
  await until(() => evaluate("location.pathname === '/ui/review'"), 'back from a word should open the mistakes notebook');
  await send('Emulation.setDeviceMetricsOverride', { width: 390, height: 680, deviceScaleFactor: 1, mobile: true });
  console.log('PASS the page of a course word');
  await send('Page.navigate', { url: `${englishOrigin}/ui/agents` });
  await waitText('例如修正你寫給它的英文');
  assert.ok(!(await text()).includes('日文'), 'the English assistants page names Japanese');
  console.log('PASS the AI assistants page in the English app');

  assert.deepEqual(errors, [], 'uncaught browser exceptions');
} catch (error) {
  const page = await describePage().catch(() => 'the page did not answer');
  console.error(`Page when the step failed: ${page}\nUncaught browser exceptions: ${JSON.stringify(errors)}`);
  throw error;
} finally {
  ws?.close();
  provider.close();
  for (const child of [browser, server, joinServer, englishServer]) {
    if (child && child.exitCode === null) {
      const stopped = new Promise(resolve => child.once('exit', resolve));
      child.kill();
      await Promise.race([stopped, sleep(3000)]);
      if (child.exitCode === null) child.kill('SIGKILL');
    }
  }
  rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
}
