import { test } from 'node:test';
import assert from 'node:assert/strict';
import { api, APIError } from '../src/lib/api.ts';
import { Session } from '../src/lib/session.ts';
test('failed answer preserves tally and surfaces server status',async () => {
  const original=globalThis.fetch;
  globalThis.fetch=async () => new Response(JSON.stringify({error:'missing init_data'}),{status:403,headers:{'Content-Type':'application/json'}});
  const session=new Session();
  try {
    await assert.rejects(async () => {await api('/ui/answer',new URLSearchParams({picked:'あ'}));session.record(true,{kind:'kana',key:'あ',direction:'forward'});},e=>e instanceof APIError && e.status===403 && e.message==='missing init_data');
    assert.equal(session.total,0);
  } finally {globalThis.fetch=original;}
});
test('failed settings retains structured validation response',async () => {
  const original=globalThis.fetch;
  const envelope={view:'reminder',data:{Timezone:'bad',Error:'請輸入有效時區'}};
  globalThis.fetch=async () => new Response(JSON.stringify(envelope),{status:422});
  try {
    await assert.rejects(api('/ui/reminder',new URLSearchParams()),e=>e instanceof APIError && e.status===422 && e.envelope.data.Timezone==='bad' && e.message==='請輸入有效時區');
  } finally {globalThis.fetch=original;}
});
test('API maps only the page prefix and sends cookies with URLencoded fields',async () => {
  const original=globalThis.fetch;
  globalThis.fetch=async (url,init) => {
    assert.equal(url,'/ui/api/answer');assert.equal(init.method,'POST');assert.equal(init.credentials,'same-origin');assert.equal(init.body.get('picked'),'あ');
    return new Response(JSON.stringify({view:'result',data:{Correct:true}}));
  };
  try {assert.equal((await api('/ui/answer',new URLSearchParams({picked:'あ'}))).data.Correct,true);}finally{globalThis.fetch=original;}
});
test('server English errors are presented in Traditional Chinese', async () => {
  const { userMessage }=await import('../src/lib/api.ts');
  assert.equal(userMessage(new APIError(500,'Internal Server Error')),'伺服器發生錯誤，請稍後再試。');
  assert.equal(userMessage(new APIError(400,'invalid daily plan')),'資料格式有誤，請檢查後再試。');
  assert.equal(userMessage(new APIError(422,'請輸入有效時區')),'請輸入有效時區');
});

test('an unsaved answer explains that the learner can retry', async () => {
  const { userMessage } = await import('../src/lib/api.ts');
  assert.equal(userMessage(new APIError(500, 'failed to save answer')), '答案尚未儲存，請重試送出。');
  assert.equal(userMessage(new APIError(500, 'failed to save answer'), 'en'), 'Your answer could not be saved. Please try submitting again.');
});

test('English locale errors and setAPILocale header work cleanly', async () => {
  const { setAPILocale, userMessage } = await import('../src/lib/api.ts');
  assert.equal(userMessage(new APIError(500, 'Internal Server Error'), 'en'), 'Server error. Please try again later.');
  assert.equal(userMessage(new APIError(403, 'Custom forbidden', undefined, true), 'en'), 'Custom forbidden');
  const original = globalThis.fetch;
  setAPILocale('en');
  try {
    globalThis.fetch = async (url, init) => {
      assert.equal(new Headers(init.headers).get('X-Nihongo-Locale'), 'en');
      return new Response(JSON.stringify({ view: 'home', data: {} }));
    };
    await api('/ui/home');
  } finally {
    setAPILocale('');
    globalThis.fetch = original;
  }
});

test('a reply that stops halfway is a network error, not a broken answer', async t => {
  const { userMessage } = await import('../src/lib/api.ts');
  const giveUp = new AbortController();
  const timeout = t.mock.method(AbortSignal, 'timeout', () => giveUp.signal);
  t.mock.method(globalThis, 'fetch', async (_, { signal }) => new Response(new ReadableStream({
    start(stream) {
      stream.enqueue(new TextEncoder().encode('{"view":'));
      signal.addEventListener('abort', () => stream.error(signal.reason));
    },
  })));

  const reply = api('/ui/home');
  setImmediate(() => giveUp.abort(new DOMException('too slow', 'TimeoutError')));
  await assert.rejects(reply, err => userMessage(err) === '連線發生錯誤，請再試一次。');
  // The server may spend 30 seconds on an AI answer.
  assert.ok(timeout.mock.calls[0].arguments[0] > 30_000);
});
