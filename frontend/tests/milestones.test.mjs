import { test } from 'node:test';
import assert from 'node:assert/strict';
import { milestoneLabel } from '../src/lib/milestones.ts';

test('a milestone names its words, word list or lesson', () => {
  assert.equal(milestoneLabel({ Kind: 'words', Count: 50 }, 'zh-TW'), '熟練的字滿 50 個');
  assert.equal(milestoneLabel({ Kind: 'level', Level: 'N5' }, 'en'), 'Every N5 word mastered');
  assert.equal(milestoneLabel({ Kind: 'lesson', Book: '初級日語', Volume: 2, Lesson: 3 }, 'zh-TW'), '初級日語 第 2 冊第 3 課完成');
  assert.equal(milestoneLabel({ Kind: 'lesson', Book: 'My book', Lesson: 1 }, 'en'), 'My book: lesson 1 finished');
});
