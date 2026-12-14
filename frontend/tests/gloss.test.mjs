import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseGloss } from '../src/lib/gloss.ts';

test('a leading part-of-speech tag is split from the meaning', () => {
  assert.deepEqual(parseGloss('[自動1]玩耍'), [{ tags: '自動1', text: '玩耍' }]);
});

test('tag separators are normalised and several senses split on "; ["', () => {
  assert.deepEqual(parseGloss('[名•他動3]統ー，總括起來'), [{ tags: '名・他動3', text: '統ー，總括起來' }]);
  assert.deepEqual(parseGloss('[嘆](極度感動或驚訝時發出的聲音）啊，哎呀; [副]那樣，那麼'), [
    { tags: '嘆', text: '(極度感動或驚訝時發出的聲音）啊，哎呀' },
    { tags: '副', text: '那樣，那麼' },
  ]);
});

test('semicolons inside one sense do not split it', () => {
  assert.equal(parseGloss('[他動2]放進，加人;開啟(機器等);沏(茶等)').length, 1);
});

test('untagged and empty glosses degrade gracefully', () => {
  assert.deepEqual(parseGloss('只有釋義'), [{ tags: '', text: '只有釋義' }]);
  assert.deepEqual(parseGloss(''), []);
});
