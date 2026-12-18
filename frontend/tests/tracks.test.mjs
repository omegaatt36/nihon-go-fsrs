import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lessonRange, pickTrack, planInputs } from '../src/lib/tracks.ts';

const tracks = [{ ID: 'n5' }, { ID: 'n4' }, { ID: 'course:3' }];

test('the saved focus wins while it exists', () => {
  assert.equal(pickTrack(tracks, 'course:3', 'n5')?.ID, 'course:3');
});

test('a missing focus falls back to the suggestion, then the first track', () => {
  assert.equal(pickTrack(tracks, '', 'n4')?.ID, 'n4');
  assert.equal(pickTrack(tracks, 'course:9', 'n4')?.ID, 'n4');
  assert.equal(pickTrack(tracks, 'course:9', 'n1')?.ID, 'n5');
});

test('a focus saved on one volume finds the series it joined', () => {
  const joined = [{ ID: 'series:Primer', Aliases: ['course:3', 'course:4'] }, { ID: 'n5' }];
  assert.equal(pickTrack(joined, 'course:4', 'n5')?.ID, 'series:Primer');
  assert.equal(pickTrack(joined, '', 'course:3')?.ID, 'series:Primer');
});

test('no tracks shows none', () => {
  assert.equal(pickTrack([], 'n5', 'n5'), undefined);
  assert.equal(pickTrack(null, 'n5', 'n5'), undefined);
});

test('lesson range names the lessons a cumulative review covers', () => {
  assert.equal(lessonRange(1), '1');
  assert.equal(lessonRange(4), '1–4');
});

test('the plan counts due cards only in the kinds the learner reviews', () => {
  const home = {
    Cards: [
      { Kind: 'kana', Due: { Show: true, Count: 4 } },
      { Kind: 'vocab', Due: { Show: true, Count: 3 } },
      { Kind: 'kanji', Due: { Show: false, Count: 9 } },
    ],
    Tracks: tracks,
    DefaultTrack: 'n4',
    LearningState: 'new',
  };
  assert.deepEqual(planInputs(home, ['vocab', 'kanji'], ''), { track: { ID: 'n4' }, due: 3, beginner: true });
});
