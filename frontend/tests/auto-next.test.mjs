import test from 'node:test';
import assert from 'node:assert/strict';
import { autoNext } from '../src/lib/auto-next.ts';

test('timer advances without relying on animation events', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let count = 0;
  autoNext(900, () => count++, new EventTarget());
  t.mock.timers.tick(899);
  assert.equal(count, 0);
  t.mock.timers.tick(1);
  assert.equal(count, 1);
  t.mock.timers.tick(900);
  assert.equal(count, 1);
});
for (const interaction of ['pointerdown', 'keydown', 'wheel', 'scroll', 'cleanup']) {
  test(`${interaction} cancels advancement and removes interaction listeners`, t => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const events = new EventTarget();
    let count = 0;
    const cleanup = autoNext(900, () => count++, events);
    if (interaction === 'cleanup') cleanup();
    else events.dispatchEvent(new Event(interaction));
    t.mock.timers.tick(1000);
    assert.equal(count, 0);
    cleanup();
  });
}
