import type { Kind, Question } from './models.ts';
import type { Miss } from './session.ts';
import { canType, isListening, type Settings } from './settings.ts';

// The server is stateless between question and answer: the form names the item
// and how it was asked, and the server grades against its own catalog.
/** `retry` marks an in-round retry, which the server grades but does not schedule. */
export function answerBody(kind: Kind, q: Question, picked: string, typed: boolean, retry = false, requestID = ''): URLSearchParams {
  const body = new URLSearchParams({ kind, key: missOf(kind, q).key, picked, set: q.Set ?? '', input: typed ? 'type' : 'choice' });
  if (q.Direction) body.set('direction', q.Direction);
  if (kind === 'kanji' && q.Direction === 'read' && q.Answer) body.set('expected', q.Answer);
  // The key is the rule, which has many kanji.
  if (kind === 'onyomi') body.set('char', q.Prompt);
  if (q.Mode) body.set('mode', q.Mode);
  if (q.Form) body.set('form', q.Form);
  if (q.StemOnly) body.set('stem', '1');
  if (q.Sentence) body.set('prefix', q.Sentence.Prefix);
  // Several grammar sentences can share an empty prefix, or the whole blanked frame
  // (これは何ですか。, それは何ですか。), so the grammar drill names the rest and the translation too.
  if (kind === 'grammar' && q.Sentence) {
    body.set('suffix', q.Sentence.Suffix);
    if (q.Sentence.Translation) body.set('zh', q.Sentence.Translation);
  }
  if (q.Group) body.set('group', q.Group);
  if (q.FromDueQueue) body.set('due', '1');
  if (retry) body.set('retry', '1');
  if (requestID) body.set('request_id', requestID);
  return body;
}

/** Identifies the item a question was about, so a miss can be retried and listed in the summary. */
export function missOf(kind: Kind, q: Question): Miss {
  const key = q.ItemKey || q.Hiragana || q.Sentence?.Key || (q.Word ? `${q.Word.Kanji}\t${q.Word.Kana}` : '');
  let direction = q.Direction || q.Form || (kind === 'particle' || kind === 'cloze' || kind === 'grammar' ? 'fill' : kind === 'counter' ? 'read' : '');
  if (kind === 'kana' && q.Mode === 'katakana') direction = `katakana:${direction}`;
  return { kind, key, direction };
}

/** A quiz URL that serves exactly the missed item again. */
export function retryHref(miss: Miss, settings: Settings): string {
  const params = new URLSearchParams({ kind: miss.kind, focus: miss.key, set: 'all' });
  if (miss.kind === 'kana') {
    const katakana = miss.direction.startsWith('katakana:');
    params.set('mode', katakana ? 'katakana' : 'hiragana');
    params.set('direction', katakana ? miss.direction.slice('katakana:'.length) : miss.direction);
    if (settings.kana.input === 'type' && canType('kana', params.get('direction') ?? undefined)) params.set('input', 'type');
  } else if (miss.kind === 'verb' || miss.kind === 'adjective') {
    params.set('form', miss.direction);
  } else if (miss.kind === 'kanji' || miss.kind === 'sentence') {
    params.set('direction', miss.direction);
  } else if (miss.kind === 'vocab') {
    params.set('direction', miss.direction);
    if (settings.vocab.input === 'type' && canType('vocab', miss.direction)) params.set('input', 'type');
  } else if (miss.kind === 'cloze' && settings.cloze.input === 'type') {
    params.set('input', 'type');
  } else if (isListening(miss.direction)) {
    params.set('direction', miss.direction);
  }
  return `/ui/quiz?${params}`;
}
