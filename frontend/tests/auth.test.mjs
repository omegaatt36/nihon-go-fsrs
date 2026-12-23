import { test } from 'node:test';
import assert from 'node:assert/strict';
import { initialAuth, authResponse, deviceTimezone, isJoinOutcome, signInHeaders, takeSignInOutcome } from '../src/lib/auth.ts';
test('development mode without a session still displays login', () => {
  assert.deepEqual(initialAuth({DevMode:true,HasSession:false}),{loggedIn:false,view:'login'});
  assert.deepEqual(initialAuth({DevMode:false,HasSession:true}),{loggedIn:true,view:'loading'});
});
test('expired session leaves loading or practice for login while policy denial preserves the screen', () => {
  for(const view of ['loading','quiz','home']) {
    assert.deepEqual(authResponse(401,{loggedIn:true,view}),{loggedIn:false,view:'login'});
    assert.deepEqual(authResponse(403,{loggedIn:true,view}),{loggedIn:true,view});
  }
});
test('sign-in requests carry the device timezone when the browser reports one', () => {
  assert.deepEqual(signInHeaders({ A: '1' }, 'Asia/Tokyo'), { A: '1', 'X-Nihongo-Timezone': 'Asia/Tokyo' });
  assert.deepEqual(signInHeaders({ A: '1' }, ''), { A: '1' });
  assert.equal(typeof deviceTimezone(), 'string');
});

test('embedded sign-in reports the frame even without a timezone', () => {
  assert.deepEqual(signInHeaders({}, '', true), { 'X-Nihongo-Embedded': '1' });
});

test('the outcome of a trip to the provider is read once', () => {
  const visit = (search) => {
    globalThis.location = { href: `https://app.example/ui/${search}` };
    globalThis.history = { state: null, replaceState(_state, _title, url) { globalThis.location = { href: String(url) }; } };
    return takeSignInOutcome();
  };
  assert.equal(visit(''), undefined);
  assert.equal(visit('?sign_in=unlinked'), 'error.external.unlinked');
  assert.equal(visit('?sign_in=toString'), 'error.external.failed');
  const requested = visit('?sign_in=requested&tab=1');
  assert.equal(requested, 'login.join.requested');
  assert.ok(isJoinOutcome(requested));
  assert.ok(!isJoinOutcome('error.external.failed'));
  assert.equal(globalThis.location.href, 'https://app.example/ui/?tab=1');
  assert.equal(takeSignInOutcome(), undefined);
});
