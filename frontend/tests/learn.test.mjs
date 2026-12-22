import { test } from 'node:test';
import assert from 'node:assert/strict';
import { learnClip } from '../src/lib/learn.ts';

test('a learn card reads the item it teaches', () => {
  const grammar = { Prompt: '', Answer: 'ます', Options: [], NextHref: '', Example: { JA: '夜は本を読みます。', ZH: '我晚上看書。', Audio: '/audio/a.mp3' } };
  assert.deepEqual(learnClip('grammar', grammar), { audio: '/audio/a.mp3', text: '夜は本を読みます。' });
  assert.deepEqual(learnClip('grammar', { ...grammar, Example: null }), { audio: '', text: '' });

  const word = { Prompt: '', Answer: 'たべる', Options: [], NextHref: '', Word: { Kana: 'たべる', Audio: '' } };
  assert.deepEqual(learnClip('vocab', word), { audio: '', text: 'たべる' });

  const lesson = { Prompt: '老師', Answer: 'teacher', Options: [], NextHref: '' };
  assert.deepEqual(learnClip('lesson_word', lesson), { audio: '', text: 'teacher' });
});
