import { test } from 'node:test';
import assert from 'node:assert/strict';
import { lessonRange, pickTrack } from '../src/lib/tracks.ts';

const tracks = [{ ID: 'n5' }, { ID: 'n4' }, { ID: 'course:3' }];

test('the saved focus wins while it exists', () => {
  assert.equal(pickTrack(tracks, 'course:3', 'n5')?.ID, 'course:3');
});

test('a missing focus falls back to the suggestion, then the first track', () => {
  assert.equal(pickTrack(tracks, '', 'n4')?.ID, 'n4');
  assert.equal(pickTrack(tracks, 'course:9', 'n4')?.ID, 'n4');
  assert.equal(pickTrack(tracks, 'course:9', 'n1')?.ID, 'n5');
});

test('no tracks shows none', () => {
  assert.equal(pickTrack([], 'n5', 'n5'), undefined);
  assert.equal(pickTrack(null, 'n5', 'n5'), undefined);
});

test('lesson range names the lessons a cumulative review covers', () => {
  assert.equal(lessonRange(1), '1');
  assert.equal(lessonRange(4), '1–4');
});
