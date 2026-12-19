// Reusing one element keeps playback unlocked after a gesture in iOS WebViews.
const SILENCE = 'data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAEAfAAABAAgAZGF0YQAAAAA=';

export type AudioStatus = 'idle' | 'loading' | 'playing' | 'ended' | 'error';
export interface AudioState { status: AudioStatus; audio: string; text: string; rate: number }

/** The slow-playback speed: slow enough to hear each mora, still natural with pitch kept. */
export const SLOW_RATE = 0.7;

/** Maps particle-homograph hiragana so browser speech reads them as syllables ("ha", "he"). */
export function kanaSpeech(glyph: string): string {
  if (glyph === 'は') return 'ハ';
  if (glyph === 'へ') return 'ヘ';
  return glyph;
}

export class Player {
  /** The voice browser speech uses when a line has no recorded clip. */
  voice = 'ja-JP';
  private unlocked = false;
  private generation = 0;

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
    } else if (text && 'speechSynthesis' in globalThis) {
      const utterance = new SpeechSynthesisUtterance(text);
      utterance.lang = this.voice;
      utterance.rate = rate;
      utterance.onstart = () => state('playing');
      utterance.onend = () => state('ended');
      utterance.onerror = () => state('error');
      speechSynthesis.speak(utterance);
    } else {
      state('error');
    }
  }

  stop(): void {
    this.generation++;
    this.el.onplaying = null;
    this.el.onended = null;
    this.el.onerror = null;
    this.el.pause();
    if ('speechSynthesis' in globalThis) speechSynthesis.cancel();
    this.changed({ status: 'idle', audio: '', text: '', rate: 1 });
  }
}
