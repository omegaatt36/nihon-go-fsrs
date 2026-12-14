import { test } from 'node:test';
import assert from 'node:assert/strict';
import { initialAuth, authResponse } from '../src/lib/auth.ts';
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
