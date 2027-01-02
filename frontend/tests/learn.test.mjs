import { test } from 'node:test';
import assert from 'node:assert/strict';
import { learnClip } from '../src/lib/learn.ts';

test('a learn card reads the item it teaches', () => {
  const grammar = { Prompt: '', Answer: 'ます', Options: [], NextHref: '', Example: { JA: '夜は本を読みます。', ZH: '我晚上看書。', Audio: '/audio/a.mp3' } };
  assert.deepEqual(learnClip('grammar', grammar), { audio: '/audio/a.mp3', text: '夜は本を読みます。' });
  assert.deepEqual(learnClip('grammar', { ...grammar, Example: null }), { audio: '', text: '' });

  const word = { Prompt: '', Answer: 'たべる', Options: [], NextHref: '', Word: { Kana: 'たべる', Audio: '' } };
  assert.deepEqual(learnClip('vocab', word), { audio: '', text: 'たべる' });

  const sentence = { Prompt: '我收到了朋友的照片。', Answer: '私は友達に写真をもらいました。', Options: [], NextHref: '', Audio: '/audio/s.mp3' };
  assert.deepEqual(learnClip('order', sentence), { audio: '/audio/s.mp3', text: '私は友達に写真をもらいました。' });

  const lesson = { Prompt: '老師', Answer: 'teacher', Options: [], NextHref: '' };
  assert.deepEqual(learnClip('lesson_word', lesson), { audio: '', text: 'teacher' });

  const cloze = { Prompt: '他昨天寄了信。', Answer: 'sent', Speech: 'send', Options: [], NextHref: '', Audio: '/audio/s.mp3' };
  assert.deepEqual(learnClip('lesson_cloze', cloze), { audio: '', text: 'send' });
});
