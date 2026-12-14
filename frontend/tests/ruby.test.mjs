import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseRuby } from '../src/lib/ruby.ts';
test('ruby segments keep text escaped and consume annotation delimiters',()=> {
  assert.deepEqual(parseRuby('私[わたし]は 学生[がくせい]です。'),[{Text:'私',Reading:'わたし'},{Text:'は',Reading:''},{Text:'学生',Reading:'がくせい'},{Text:'です。',Reading:''}]);
  assert.deepEqual(parseRuby('<script>[よみ]'),[{Text:'<script>',Reading:'よみ'}]);
  assert.deepEqual(parseRuby('途中[とちゅう'),[{Text:'途中[とちゅう',Reading:''}]);
});
