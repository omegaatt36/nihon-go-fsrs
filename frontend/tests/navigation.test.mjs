import test from 'node:test';
import assert from 'node:assert/strict';
import { navigationState, withNavigationState } from '../src/lib/navigation.ts';

test('browse return retains query filters page and scroll alongside framework history', () => {
  const browseReturn = { href: '/ui/browse?q=cat&set=n4&band=weak&page=3', scroll: 1240 };
  const state = withNavigationState({ framework: 'keep' }, { scroll: 0, browseReturn });
  assert.equal(state.framework, 'keep');
  assert.deepEqual(navigationState(state).browseReturn, browseReturn);
});
test('direct detail and invalid history fall back without an external or detail return', () => {
  for (const href of ['https://example.com', '/ui/browse/item?key=x', '//example.com']) {
    assert.equal(navigationState({ nihongo: { browseReturn: { href, scroll: 10 } } }).browseReturn, undefined);
  }
  assert.deepEqual(navigationState(null), { scroll: 0, browseReturn: undefined, aboutFromLogin: false });
});
test('a reading article is a valid return for a word detail', () => {
  const browseReturn = { href: '/ui/reading?source=n5&id=abc', scroll: 300 };
  assert.deepEqual(navigationState(withNavigationState({}, { scroll: 0, browseReturn })).browseReturn, browseReturn);
  assert.equal(navigationState({ nihongo: { browseReturn: { href: '/ui/readingx', scroll: 0 } } }).browseReturn, undefined);
});
