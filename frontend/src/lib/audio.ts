import type { StudyLanguage } from './models.ts';

// why: reusing one audio element keeps playback unlocked after a user gesture in iOS WebViews
const SILENCE = 'data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAEAfAAABAAgAZGF0YQAAAAA=';

export type AudioStatus = 'idle' | 'loading' | 'playing' | 'ended' | 'error' | 'unavailable';
export interface AudioState { status: AudioStatus; audio: string; text: string; rate: number }

export const SLOW_RATE = 0.7;

export const SPEECH_START_TIMEOUT = 5000;

function languageTag(tag: string): string {
  return tag.replace('_', '-').toLowerCase();
}

export function matchVoice<V extends { lang: string }>(voices: readonly V[], lang: string): V | undefined {
  const want = languageTag(lang);
  const language = want.split('-')[0];
  return voices.find((v) => languageTag(v.lang) === want) ?? voices.find((v) => languageTag(v.lang).split('-')[0] === language);
}

export function kanaSpeech(glyph: string): string {
  if (glyph === 'は') return 'ハ';
  if (glyph === 'へ') return 'ヘ';
  return glyph;
}

export function wordSpeech(entry: { Word: string; Reading: string }, notation?: StudyLanguage['Reading']): string {
  return notation === 'ipa' ? entry.Word : entry.Reading || entry.Word;
}

export class Player {
  voice = 'ja-JP';
  clips = true;
  private unlocked = false;
  private generation = 0;
  private speechTimer?: ReturnType<typeof setTimeout>;

  private changed: (state: AudioState) => void;
  private el: HTMLAudioElement;

  constructor(changed: (state: AudioState) => void = () => {}, el: HTMLAudioElement = new Audio()) {
    this.changed = changed;
    this.el = el;
    this.el.preload = 'auto';
  }

  unlock(): void {
    if (this.unlocked) return;
    this.unlocked = true;
    if (this.el.src && this.el.src !== SILENCE) return;
    this.el.src = SILENCE;
    void this.el.play().catch(() => {});
  }

  play(audio: string, text = '', rate = 1): void {
    this.stop();
    const generation = this.generation;
    if (!this.clips && text) audio = '';
    const state = (status: AudioStatus) => {
      if (generation === this.generation) this.changed({ status, audio, text, rate });
    };
    state('loading');
    if (audio) {
      this.el.onplaying = () => state('playing');
      this.el.onended = () => state('ended');
      this.el.onerror = () => state('error');
      this.el.defaultPlaybackRate = rate;
      this.el.playbackRate = rate;
      this.el.preservesPitch = true;
      this.el.src = `/ui/static/audio/${audio}`;
      void this.el.play().catch(() => state('error'));
    } else if (text) {
      this.speak(text, rate, state);
    } else {
      state('unavailable');
    }
  }

  private speak(text: string, rate: number, state: (status: AudioStatus) => void): void {
    if (!('speechSynthesis' in globalThis) || typeof SpeechSynthesisUtterance === 'undefined') {
      state('unavailable');
      return;
    }
    const synth = speechSynthesis;
    // why: Chrome lists voices only after they load, so an empty list proves nothing; the start timeout covers a browser that then cannot speak
    const voices = synth.getVoices?.() ?? [];
    const voice = matchVoice(voices, this.voice);
    if (voices.length > 0 && !voice) {
      state('unavailable');
      return;
    }
    const utterance = new SpeechSynthesisUtterance(text);
    utterance.lang = this.voice;
    if (voice) utterance.voice = voice;
    utterance.rate = rate;
    const generation = this.generation;
    const timer = setTimeout(() => {
      if (generation !== this.generation) return;
      synth.cancel();
      state('unavailable');
    }, SPEECH_START_TIMEOUT);
    this.speechTimer = timer;
    utterance.onstart = () => {
      clearTimeout(timer);
      state('playing');
    };
    utterance.onend = () => {
      clearTimeout(timer);
      state('ended');
    };
    utterance.onerror = (event) => {
      clearTimeout(timer);
      const interrupted = event?.error === 'interrupted' || event?.error === 'canceled';
      state(interrupted ? 'error' : 'unavailable');
    };
    synth.speak(utterance);
  }

  stop(): void {
    this.generation++;
    clearTimeout(this.speechTimer);
    this.el.onplaying = null;
    this.el.onended = null;
    this.el.onerror = null;
    this.el.pause();
    if ('speechSynthesis' in globalThis) speechSynthesis.cancel();
    this.changed({ status: 'idle', audio: '', text: '', rate: 1 });
  }
}
