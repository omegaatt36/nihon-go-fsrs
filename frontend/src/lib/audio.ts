import type { StudyLanguage } from './models.ts';

// Reusing one element keeps playback unlocked after a gesture in iOS WebViews.
const SILENCE = 'data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAEAfAAABAAgAZGF0YQAAAAA=';

/**
 * A line plays its recorded clip when it has one and is otherwise read by
 * browser speech. 'error' is a failure worth retrying; 'unavailable' means the
 * line has no clip and this device cannot speak it, so only its text is left.
 */
export type AudioStatus = 'idle' | 'loading' | 'playing' | 'ended' | 'error' | 'unavailable';
export interface AudioState { status: AudioStatus; audio: string; text: string; rate: number }

/** The slow-playback speed: slow enough to hear each mora, still natural with pitch kept. */
export const SLOW_RATE = 0.7;

/**
 * How long browser speech may take to start, in milliseconds. Some Android
 * WebViews accept an utterance for a language they have no voice for and never
 * fire start, end or error; past this the line counts as having no voice.
 */
export const SPEECH_START_TIMEOUT = 5000;

function languageTag(tag: string): string {
  return tag.replace('_', '-').toLowerCase();
}

/** The installed voice for a BCP 47 tag: the same region first, else any voice of the language. */
export function matchVoice<V extends { lang: string }>(voices: readonly V[], lang: string): V | undefined {
  const want = languageTag(lang);
  const language = want.split('-')[0];
  return voices.find((v) => languageTag(v.lang) === want) ?? voices.find((v) => languageTag(v.lang).split('-')[0] === language);
}

/** Maps particle-homograph hiragana so browser speech reads them as syllables ("ha", "he"). */
export function kanaSpeech(glyph: string): string {
  if (glyph === 'は') return 'ハ';
  if (glyph === 'へ') return 'ヘ';
  return glyph;
}

/**
 * What to say for a textbook word. Kana settles how a Japanese word is read
 * aloud, but speech engines spell out phonetic symbols, so a word with an IPA
 * reading is said from its spelling.
 */
export function wordSpeech(entry: { Word: string; Reading: string }, notation?: StudyLanguage['Reading']): string {
  return notation === 'ipa' ? entry.Word : entry.Reading || entry.Word;
}

export class Player {
  /** The voice browser speech uses when a line has no recorded clip. */
  voice = 'ja-JP';
  /** False when the account may not play the server's clips, so speech reads every line. */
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
      // Loading a source resets playbackRate to defaultPlaybackRate, so set both.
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
    // Chrome lists voices only once they have loaded, so an empty list proves
    // nothing; the start timeout covers a browser that then cannot speak.
    const voices = synth.getVoices?.() ?? [];
    const voice = matchVoice(voices, this.voice);
    if (voices.length > 0 && !voice) {
      state('unavailable');
      return;
    }
    const utterance = new SpeechSynthesisUtterance(text);
    utterance.lang = this.voice;
    // Some engines ignore lang and read with their default voice unless given one.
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
      // Being cut off by other audio can succeed on retry; any other failure means no voice.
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
