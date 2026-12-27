// Application controller: what is on screen, who is signed in, and the state of
// the current practice round. Components render it and call its methods; the Go
// backend stays the authority on grading and scheduling.

import { tick } from 'svelte';
import { answerBody, missOf, retryHref } from './answer.ts';
import { APIError, PRACTICE_LIMIT_MS, REPLY_LIMIT_MS, api, lastRoundTotal, setAPILocale, userMessage } from './api.ts';
import { Player, kanaSpeech, type AudioState } from './audio.ts';
import { type JoinOutcome, authResponse, embeddedHeader, isJoinOutcome, signInHeaders, takeSignInOutcome } from './auth.ts';
import {
  type Locale,
  type LocalePref,
  type MessageKey,
  detectLocale,
  formatMessage,
  localizedLabels,
  normalizeLocalePref,
} from './i18n.ts';
import {
  type AccessAction,
  type BrowseItemData,
  type Bootstrap,
  type HomeData,
  type Envelope,
  type Kind,
  type Labels,
  type OfferedDrill,
  type PlanUnavailable,
  type Question,
  type QuestionView,
  type ResultView,
  type RestingCard,
  type Result,
  isQuestionView,
  isResultView,
  kindOfQuestion,
} from './models.ts';
import { learnClip } from './learn.ts';
import { navigationState, withNavigationState } from './navigation.ts';
import { rememberOAuthResume, takeOAuthResume } from './oauth-resume.ts';
import { subscribePush, unsubscribePush } from './push.ts';
import { PreferenceSync, type SyncStatus } from './preference-sync.ts';
import { closeRecap, closedRecap } from './recap.ts';
import { type RoundSnapshot, clearRound, loadRound, localDay, saveRound } from './round-resume.ts';
import { type Guide, type GuideStep, currentStep, guideTotals, recordStep } from './guided-session.ts';
import { Session } from './session.ts';
import { KINDS, type Prefs, type Settings, defaultSettings, loadPrefs, loadSettings, normalizePrefs, normalizeSettings, courseHref, courseGrammarHref, courseLessonWordHref, isFixedRoundHref, lessonCheckHref, mistakesHref, courseOrderHref, courseSentenceHref, withoutListening, isListening, quizHref, reviewHref, savePrefs, wordDrillSettings, wordPathHref, saveSettings } from './settings.ts';
import { confirmDialog, followSystemScheme, haptic, initTelegram, onBackground, setBackButton } from './telegram.ts';

type Unavailable = 'due_unavailable' | 'vocab_unavailable' | 'plan_unavailable' | 'kanji_unavailable' | 'conjugation_unavailable';
type Plain = Exclude<Envelope, { view: 'bootstrap' | 'reading_answer' | 'explain_answer' | 'word_mnemonic' | 'live_review' | 'role_play_turn' | 'reading_words' | 'reading_vocabulary' | 'own_text' | 'pronounce_result' | QuestionView | ResultView | Unavailable }>;

export type Screen =
  | { view: 'loading' | 'login' | 'boot_error' | 'not_found' }
  | Plain
  | { view: 'restricted'; message: string }
  | { view: 'question'; kind: Kind; typed: boolean; data: Question }
  | { view: 'result'; kind: Kind; typed: boolean; question: Question; data: Result }
  | { view: 'unavailable'; reason: 'due' | 'vocab' | 'kanji' | 'conjugation' }
  | { view: 'unavailable'; reason: 'plan'; data: PlanUnavailable };

type History = 'push' | 'replace' | 'none';

const HOME = '/ui/home';
const ABOUT = '/ui/about';
const UNAVAILABLE = { due_unavailable: 'due', vocab_unavailable: 'vocab', kanji_unavailable: 'kanji', conjugation_unavailable: 'conjugation' } as const;

class App {
  screen = $state.raw<Screen>({ view: 'loading' });
  config = $state.raw<Bootstrap | null>(null);
  loggedIn = $state(false);
  /** True after "switch account", so the login screen can offer the way back. */
  canResume = $state(false);
  pending = $state(false);
  error = $state('');
  /** Where a visitor's request to join stands, shown on the sign-in page. */
  joinOutcome = $state<JoinOutcome | ''>('');
  /** Where a word detail's back link returns: the word list or a reading article. */
  detailReturn = $state('');
  preferenceStatus = $state<SyncStatus>('local');
  settings = $state<Settings>(loadSettings());
  prefs = $state<Prefs>(loadPrefs());
  tally = $state({ total: 0, correct: 0, streak: 0 });
  audioState = $state.raw<AudioState>({ status: 'idle', audio: '', text: '', rate: 1 });
  listeningReady = $state(false);
  /** The focus the home screen showed last, so importing a textbook can keep it. */
  homeTrack = '';
  answerToRetry = $state<string | null>(null);
  /** Today's round that was left before its summary, offered on the home screen. */
  unfinished = $state.raw<RoundSnapshot | undefined>();
  /** The short session in progress, whose rounds run one after another. */
  guide = $state.raw<Guide | undefined>();
  /** The steps of the short session the summary on screen reports. */
  sessionSteps = $state.raw<GuideStep[] | undefined>();
  retryQueued = $state(false);
  /** The question on screen is a word met for the first time, shown before it is asked. */
  learning = $state(false);
  private draining = $state(false);
  /** An IME composition is in progress; Enter then confirms a candidate rather than submitting. */
  composing = false;

  nativeBack = $state(false);
  private disposeShell?: () => void;
  private tg: TelegramWebApp | null = null;
  private session = new Session();
  private dailyLimit = $state<number | undefined>();
  /** How many questions a fixed round asks, as the server last said; 0 until it says. */
  private fixedRoundTotal = $state(0);
  /** The last round came from today's plan, so its summary leads back into the plan. */
  private planRound = $state(false);
  private sessionHref = '';
  private dueSkipped = new Set<string>();
  private answerRequestID = '';
  /** When the round on screen, or its short session, began. */
  private startedAt = '';
  /** The question on screen is an in-round retry of a miss. */
  private retrying = $state(false);
  private locationQueued = false;
  private activeMock?: { url: string; state: unknown };
  private player = new Player((state) => {
    this.audioState = state;
    if (this.screen.view === 'question' && isListening(this.screen.data.Direction)) {
      if (state.status === 'ended') this.listeningReady = true;
      else if (state.status === 'error' || state.status === 'unavailable') this.listeningReady = false;
    }
  });
  private accountGeneration = 0;
  private preferenceSync = new PreferenceSync((status) => { this.preferenceStatus = status; });
  telegramLang = $state('');
  /** Telegram signs its Mini App in again by itself, so signing out there does nothing. */
  inTelegram = $state(false);
  private preLoginLocale: LocalePref | null = null;

  constructor() {
    setAPILocale(this.locale);
  }

  get locale(): Locale {
    return detectLocale(this.prefs.locale, this.telegramLang);
  }

  t = (key: MessageKey, params?: Record<string, string | number>): string => {
    return formatMessage(this.locale, key, params);
  };

  kindTitle = (kind: Kind): string => {
    const drill = this.appDrill(kind);
    if (drill) return (this.locale === 'en' ? drill.TitleEN : drill.Title) ?? kind;
    return this.t(`kind.${kind}` as MessageKey);
  };

  /** What the study app says about a drill it brought itself; undefined for the built-in ones. */
  appDrill(kind: Kind): OfferedDrill | undefined {
    return this.config?.Drills?.find((drill) => drill.Kind === kind && drill.Title);
  }

  appDrillHint(kind: Kind): string {
    const drill = this.appDrill(kind);
    return (this.locale === 'en' ? drill?.HintEN : drill?.Hint) ?? '';
  }

  appListenHint(kind: Kind): string {
    const drill = this.appDrill(kind);
    return (this.locale === 'en' ? drill?.ListenHintEN : drill?.ListenHint) ?? '';
  }

  /** The drills this server offers, in the order its pages list them. */
  get drillKinds(): readonly Kind[] {
    return this.config?.Drills?.map((drill) => drill.Kind) ?? KINDS;
  }

  /** The drill that asks the words of a textbook's lessons. */
  get courseWordKind(): Kind {
    return this.config?.Drills?.find((drill) => drill.CourseWords)?.Kind ?? 'vocab';
  }

  /** A drill over the words of a textbook's lessons: every lesson up to `lesson`, or that lesson alone. */
  courseWordsHref(course: number, lesson: number, only = false): string {
    const href = this.courseWordKind === 'lesson_word' ? courseLessonWordHref : courseHref;
    return href(this.settings, course, lesson, only);
  }

  get reviewHref(): string {
    return reviewHref(this.drillKinds, this.prefs.reviewOff);
  }

  /** The language being learned, for lang attributes on its text. */
  get targetLang(): string {
    return this.config?.Language?.Target || 'ja';
  }

  /** The voice for speaking and hearing the language being learned. */
  get speechVoice(): string {
    return this.config?.Language?.SpeechVoice || 'ja-JP';
  }

  get labels(): Labels {
    return localizedLabels(this.locale, this.config?.Labels);
  }

  get kana() {
    return this.config?.Kana ?? [];
  }

  get inDrill(): boolean {
    return this.screen.view === 'question' || this.screen.view === 'result';
  }

  get roundLimit(): number {
    if (isFixedRoundHref(this.sessionHref || '/')) return 0;
    return this.dailyLimit ?? this.prefs.sessionLength;
  }

  /** The length the round's progress bar shows: the round limit, or a fixed round's own length. */
  get roundBarLimit(): number {
    return this.roundLimit || (isFixedRoundHref(this.sessionHref || '/') ? this.fixedRoundTotal : 0);
  }

  get roundDone(): boolean {
    return this.firstAttemptsDone && this.session.pendingRetries === 0;
  }

  get firstAttemptsDone(): boolean {
    return this.draining || (this.roundLimit > 0 && this.tally.total >= this.roundLimit);
  }

  get isRetry(): boolean {
    return this.retrying;
  }

  get fromPlan(): boolean {
    return this.planRound;
  }

  private get account(): string {
    return this.config?.UserID ?? '';
  }

  /** The week whose recap was closed during this visit, so Home hides it at once. */
  private recapClosedNow = $state('');

  /** Whether the learner closed the recap of the week that starts on week. */
  recapClosed(week: string): boolean {
    return this.recapClosedNow === week || closedRecap(this.account) === week;
  }

  closeRecap(week: string): void {
    closeRecap(this.account, week);
    this.recapClosedNow = week;
  }

  stopAudio = (): void => this.player.stop();
  play = (audio: string, text = '', rate = 1): void => this.player.play(audio, text, rate);

  /** Wires global listeners; returns the cleanup. */
  mount(): () => void {
    const stopWatching = onBackground(this.stopAudio);
    const viewport = window.visualViewport;
    const revealInput = () => {
      const field = document.activeElement;
      if (!viewport || viewport.scale !== 1 || !(field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) return;
      const rect = field.getBoundingClientRect();
      if (rect.bottom > viewport.offsetTop + viewport.height || rect.top < viewport.offsetTop) {
        field.scrollIntoView({ block: 'center', behavior: 'instant' });
      }
    };
    viewport?.addEventListener('resize', revealInput);
    const onPop = () => this.queueLocation();
    const onKey = (event: KeyboardEvent) => this.handleKey(event);
    const unlock = () => this.player.unlock();
    const online = () => this.retryPreferences();
    const oldScrollRestoration = history.scrollRestoration;
    history.scrollRestoration = 'manual';
    window.addEventListener('online', online);
    window.addEventListener('popstate', onPop);
    window.addEventListener('keydown', onKey);
    window.addEventListener('pointerdown', unlock, { once: true });
    void this.boot();
    return () => {
      viewport?.removeEventListener('resize', revealInput);
      stopWatching();
      this.disposeShell?.();
      window.removeEventListener('popstate', onPop);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('pointerdown', unlock);
      this.player.stop();
      window.removeEventListener('online', online);
      history.scrollRestoration = oldScrollRestoration;
      this.preferenceSync.detach();
    };
  }

  // ---- boot and authentication ----

  async boot(): Promise<void> {
    const generation = ++this.accountGeneration;
    this.error = '';
    try {
      const envelope = await api('/ui/api/bootstrap', undefined, embeddedHeader());
      if (generation !== this.accountGeneration) return;
      if (envelope.view !== 'bootstrap') throw new Error('unexpected bootstrap view');
      this.config = envelope.data;
      this.player.voice = this.speechVoice;
      this.player.clips = envelope.data.ClipsEnabled !== false;
      this.disposeShell?.();
      const context = initTelegram(envelope.data.DevMode, () => void this.back());
      this.tg = context.tg;
      this.inTelegram = context.tg !== null;
      this.telegramLang = context.tg?.initDataUnsafe?.user?.language_code ?? '';
      setAPILocale(this.locale);
      this.disposeShell = context.dispose ?? followSystemScheme();
      this.loggedIn = envelope.data.HasSession;
      rememberOAuthResume(location.search);
      if (this.loggedIn && this.resumeOAuth()) return;
      if (this.loggedIn) this.adoptPreferences(envelope.data);
      else {
        this.preferenceSync.detach();
        if (context.initData && location.pathname !== ABOUT) return await this.signIn('/ui/api/auth', { headers: { 'X-Telegram-Init-Data': context.initData } });
      }
      const outcome = takeSignInOutcome();
      await this.loadLocation();
      if (outcome && !this.loggedIn && generation === this.accountGeneration) {
        if (isJoinOutcome(outcome)) this.joinOutcome = outcome;
        else this.error = this.t(outcome === 'error.external.unlinked' && envelope.data.JoinRequests ? 'error.external.unlinkedJoin' : outcome);
      }
    } catch {
      if (generation !== this.accountGeneration) return;
      this.error = this.t('error.auth.boot');
      this.screen = { view: 'boot_error' };
    }
  }

  signInWithCode(code: string): Promise<void> {
    return this.signIn('/ui/api/auth/otp', { body: { code }, failure: this.t('error.auth.otp') });
  }

  signInAsGuest(): Promise<void> {
    return this.signIn('/ui/api/auth?guest=true', { failure: this.t('error.auth.guest') });
  }

  signInLocally(): Promise<void> {
    return this.signIn('/ui/api/auth?local=true', {});
  }

  /**
   * Leaves for the outside provider's page: to sign in, to ask to join or to
   * link it to this account. The provider sends the browser back, which opens the app again.
   */
  async openProvider(purpose: 'sign-in' | 'join' | 'link'): Promise<void> {
    if (this.pending) return;
    this.pending = true;
    this.error = '';
    try {
      const response = await fetch('/ui/api/auth/oidc', {
        method: 'POST',
        headers: signInHeaders({ 'Content-Type': 'application/json' }),
        body: JSON.stringify({ link: purpose === 'link', join: purpose === 'join' }),
        signal: AbortSignal.timeout(REPLY_LIMIT_MS),
      });
      if (!response.ok) throw new Error(`external sign-in answered ${response.status}`);
      location.assign((await response.json()).url);
    } catch {
      this.error = this.t('error.external.failed');
    }
    this.pending = false;
  }

  private async signIn(url: string, { headers = {}, body, failure = this.t('error.auth.failed') }: { headers?: Record<string, string>; body?: object; failure?: string }): Promise<void> {
    if (this.pending) return;
    this.preferenceSync.detach();
    const generation = ++this.accountGeneration;
    this.pending = true;
    this.error = '';
    let ok = false;
    try {
      const response = await fetch(url, {
        method: 'POST',
        headers: signInHeaders(body ? { ...headers, 'Content-Type': 'application/json' } : headers),
        body: body && JSON.stringify(body),
        signal: AbortSignal.timeout(REPLY_LIMIT_MS),
      });
      const payload = await response.json();
      if (generation !== this.accountGeneration) return;
      if (!response.ok || !payload.authorized) this.error = failure;
      else ok = true;
    } catch {
      if (generation === this.accountGeneration) this.error = this.t('error.network');
    } finally {
      if (generation === this.accountGeneration) this.pending = false;
    }
    if (!ok || generation !== this.accountGeneration) return;
    this.pending = true;
    const authenticated = await this.confirmSession();
    if (generation !== this.accountGeneration) return;
    this.pending = false;
    if (!authenticated) {
      this.loggedIn = false;
      this.showLogin();
      return;
    }
    this.canResume = false;
    if (this.resumeOAuth()) return;
    await this.go(HOME);
  }

  /** Goes back to an AI app's consent page the learner signed in for, if any. */
  private resumeOAuth(): boolean {
    const target = takeOAuthResume();
    if (!target) return false;
    location.assign(target);
    return true;
  }

  /** Replaces the local settings with the account's saved ones after a sign-in. */
  private async confirmSession(): Promise<boolean> {
    const generation = this.accountGeneration;
    try {
      const envelope = await api('/ui/api/bootstrap');
      if (generation !== this.accountGeneration) return false;
      if (envelope.view !== 'bootstrap') throw new Error('unexpected bootstrap view');
      if (!envelope.data.HasSession) {
        this.error = this.t('error.auth.cookie');
        return false;
      }
      this.config = envelope.data;
      this.player.clips = envelope.data.ClipsEnabled !== false;
      this.loggedIn = true;
      this.adoptPreferences(envelope.data);
      return true;
    } catch {
      if (generation === this.accountGeneration) this.error = this.t('error.network');
      return false;
    }
  }

  private applyPreferences(preferences: Bootstrap['Preferences'] | undefined): boolean {
    this.settings = normalizeSettings(preferences?.Settings);
    const nextPrefs = normalizePrefs(preferences?.Prefs);
    let preserved = false;
    if (this.preLoginLocale !== null && nextPrefs.locale === '') {
      nextPrefs.locale = this.preLoginLocale;
      preserved = true;
    }
    this.prefs = nextPrefs;
    saveSettings(this.settings);
    savePrefs(this.prefs);
    setAPILocale(this.locale);
    return preserved;
  }

  private adoptPreferences(data: Bootstrap): void {
    const pending = this.preferenceSync.attach(data.UserID ?? '');
    this.unfinished = loadRound(data.UserID ?? '');
    const preserved = this.applyPreferences(pending ? { Settings: pending.settings, Prefs: pending.prefs } : data.Preferences);
    this.preLoginLocale = null;
    if (pending) this.retryPreferences();
    else if (!data.Preferences || preserved) this.syncPreferences();
  }

  private syncPreferences(): void {
    if (this.loggedIn) this.preferenceSync.save({ settings: this.settings, prefs: this.prefs });
  }

  retryPreferences = (): void => { void this.preferenceSync.retry(); };

  async resumeAccount(): Promise<void> {
    this.screen = { view: 'loading' };
    await this.boot();
  }

  switchAccount(): void {
    this.accountGeneration++;
    this.preferenceSync.detach();
    this.unfinished = undefined;
    this.pending = false;
    this.locationQueued = false;
    this.loggedIn = false;
    this.canResume = true;
    this.showLogin();
  }

  /** Ends this device's session on the server, then starts over at the sign-in page. */
  async signOut(guest: boolean): Promise<void> {
    if (this.pending || (guest && !(await confirmDialog(this.tg, this.t('devices.confirmGuest'))))) return;
    this.pending = true;
    this.error = '';
    let ended = false;
    try {
      ended = (await fetch('/ui/api/auth/sign-out', { method: 'POST', signal: AbortSignal.timeout(REPLY_LIMIT_MS) })).ok;
    } catch {
      // Reported below.
    }
    this.pending = false;
    if (!ended) {
      this.error = this.t('devices.signOutFailed');
      return;
    }
    this.switchAccount();
    this.canResume = false;
    await this.boot();
  }

  /** Answers a join request or changes an account on the admin page, after confirm when it is given. */
  async changeAccess(action: AccessAction, target: string, confirm?: string): Promise<void> {
    if (confirm && !(await confirmDialog(this.tg, confirm))) return;
    const field = action === 'approve' || action === 'decline' ? 'id' : 'user_id';
    await this.request('/ui/admin/access', new URLSearchParams({ action, [field]: target }));
  }

  async signOutOthers(): Promise<void> {
    if (!(await confirmDialog(this.tg, this.t('devices.confirmOthers')))) return;
    await this.request('/ui/devices', new URLSearchParams({ action: 'revoke_others' }));
  }

  private showLogin(): void {
    this.screen = { view: 'login' };
    this.nativeBack = setBackButton(this.tg, false);
    window.scrollTo(0, 0);
  }

  // ---- requests and navigation ----

  private async request(path: string, body?: URLSearchParams, history: History = 'none', url = path): Promise<boolean> {
    if (this.pending) return false;
    const publicPage = body === undefined && path.split('?', 1)[0] === ABOUT;
    if (!this.loggedIn && !publicPage) {
      this.showLogin();
      return false;
    }
    const fromLogin = this.screen.view === 'login';
    this.pending = true;
    this.error = '';
    const generation = this.accountGeneration;
    try {
      const practice = path === '/ui/answer' || path.startsWith('/ui/quiz?');
      const envelope = await api(path, body, undefined, practice ? PRACTICE_LIMIT_MS : REPLY_LIMIT_MS);
      if (generation !== this.accountGeneration) return false;
      const state = navigationState(globalThis.history.state);
      // A word detail opened from the word list or from a reading article returns there.
      const leavingBrowse = this.screen.view === 'browse' || this.screen.view === 'reading' && this.screen.data.Article !== null;
      const origin = leavingBrowse ? { href: location.pathname + location.search, scroll: window.scrollY } : state.browseReturn;
      if (history !== 'none') globalThis.history.replaceState(withNavigationState(globalThis.history.state, { ...state, scroll: window.scrollY }), '');
      this.detailReturn = envelope.view === 'browse_item' ? origin?.href ?? '' : '';
      await this.show(envelope);
      if (generation !== this.accountGeneration) return false;
      if (history !== 'none') {
        const same = url === location.pathname + location.search;
        const push = history === 'push' && !same;
        const nextState = {
          scroll: 0,
          browseReturn: envelope.view === 'browse_item' ? origin : undefined,
          aboutFromLogin: push && fromLogin && publicPage,
        };
        globalThis.history[push ? 'pushState' : 'replaceState'](withNavigationState(same ? globalThis.history.state : {}, nextState), '', url);
      }
      return true;
    } catch (err) {
      if (generation !== this.accountGeneration) return false;
      if (err instanceof APIError && !publicPage) {
        if (err.status === 403 && !body && path.split('?', 1)[0] === '/ui/role-play') {
          this.screen = { view: 'restricted', message: userMessage(err, this.locale) };
          this.nativeBack = setBackButton(this.tg, true);
          window.scrollTo(0, 0);
          return false;
        }
        const next = authResponse(err.status, { loggedIn: this.loggedIn, view: this.screen.view });
        this.loggedIn = next.loggedIn;
        if (!next.loggedIn) { this.preferenceSync.detach(); this.showLogin(); }
        // A rejected form comes back as its own screen with the validation message filled in.
        else if (err.envelope && !this.inDrill) {
          await this.show(err.envelope);
          if (err.envelope.view === 'courses' && err.envelope.data.Error) return false;
        }
      }
      this.error = this.loggedIn || publicPage ? userMessage(err, this.locale) : this.t('error.auth.expired');
      if (this.screen.view === 'loading') this.screen = { view: 'boot_error' };
      return false;
    } finally {
      if (generation === this.accountGeneration) {
        this.pending = false;
        if (this.locationQueued) {
          this.locationQueued = false;
          setTimeout(() => void this.loadLocation(), 0);
        }
      }
    }
  }

  private async show(envelope: Envelope): Promise<void> {
    const previous = this.screen;
    this.player.stop();
    this.listeningReady = false;
    const { view } = envelope;
    if (isQuestionView(view)) {
      const data = envelope.data as Question;
      this.answerRequestID = crypto.randomUUID();
      this.answerToRetry = null;
      this.retryQueued = false;
      this.learning = !!data.First;
      const kind = kindOfQuestion(view, data);
      const typed = view === 'type_kana' || view === 'type_vocab' || (view === 'cloze_quiz' && data.Input === 'type')
        || (!!data.Typable && wordDrillSettings(this.settings, kind).input === 'type');
      this.screen = { view: 'question', kind, typed, data };
    } else if (isResultView(view)) {
      if (previous.view !== 'question') throw new Error('result without a question');
      this.screen = { view: 'result', kind: previous.kind, typed: previous.typed, question: previous.data, data: envelope.data as Result };
    } else if (view === 'plan_unavailable') {
      this.screen = { view: 'unavailable', reason: 'plan', data: envelope.data };
    } else if (view === 'due_unavailable' || view === 'vocab_unavailable' || view === 'kanji_unavailable' || view === 'conjugation_unavailable') {
      this.screen = { view: 'unavailable', reason: UNAVAILABLE[view] };
    } else if (view === 'bootstrap') {
      throw new Error('unexpected bootstrap view');
    } else {
      this.screen = envelope as Plain;
    }
    this.nativeBack = setBackButton(this.tg, this.screen.view !== 'home');
    // Marking a word or changing an account re-renders the same page; every other change starts at the top.
    if (!(previous.view === this.screen.view && (this.screen.view === 'browse_item' || this.screen.view === 'admin'))) window.scrollTo(0, 0);
    await tick();
    this.autoplay();
  }

  /** The server decides whether a prompt may carry audio; a result always may, as confirmation. */
  private autoplay(): void {
    if (!this.prefs.autoAudio) return;
    const s = this.screen;
    if (s.view === 'result') {
      if (s.kind === 'particle' || s.kind === 'cloze') {
        this.play(s.data.Audio || '', s.data.Speech || '');
      } else {
        const text = s.data.Glyph || s.data.Word?.Kana || s.data.Speech || (s.kind === 'counter' ? s.question.Answer : '');
        this.play(s.data.Audio || s.data.Word?.Audio || '', s.kind === 'kana' ? kanaSpeech(text) : text);
      }
    } else if (s.view === 'question' && this.learning) {
      const clip = learnClip(s.kind, s.data);
      if (clip.text) this.play(clip.audio, clip.text);
    } else if (s.view === 'question' && s.data.PromptAudio) {
      const text = s.data.Word?.Kana || s.data.Speech || s.data.Glyph || '';
      this.play(s.data.Word?.Audio || s.data.Audio || '', s.kind === 'kana' ? kanaSpeech(text) : text);
    }
  }

  /** Opens a page. Leaving a practice round replaces its history entry instead of stacking one. */
  go(path: string): Promise<boolean> {
    return this.request(path, undefined, this.inDrill ? 'replace' : 'push');
  }

  private queueLocation(): void {
    if (this.pending) this.locationQueued = true;
    else void this.loadLocation();
  }

  private async loadLocation(): Promise<void> {
    const exam = this.activeMock;
    if (exam && !(await confirmDialog(this.tg, this.t('mock.confirmExit')))) {
      history.pushState(exam.state, '', exam.url);
      return;
    }
    const home = location.pathname === '/ui' || location.pathname === '/ui/';
    const path = home ? HOME : location.pathname + location.search;
    if (this.loggedIn && path.startsWith('/ui/quiz')) {
      // Reloading mid-round lands on the question's page; that continues the round rather than restarting it.
      if (this.unfinished?.url !== path || !(await this.resumeRound('none'))) await this.start(path, 'none');
    }
    else if (await this.request(path)) window.scrollTo(0, navigationState(globalThis.history.state).scroll);
  }

  /** From the Telegram back button or an on-screen back control: one level up. */
  async back(): Promise<void> {
    const view = this.screen.view;
    if (this.activeMock && !(await confirmDialog(this.tg, this.t('mock.confirmExit')))) return;
    if (view === 'about' && !this.loggedIn) {
      if (navigationState(globalThis.history.state).aboutFromLogin) {
        globalThis.history.back();
      } else {
        globalThis.history.replaceState(withNavigationState(globalThis.history.state, { scroll: 0 }), '', '/ui/');
        this.error = '';
        this.showLogin();
      }
    } else if (this.screen.view === 'reading' && this.screen.data.Article) {
      await this.go(`/ui/reading?source=${encodeURIComponent(this.screen.data.Feed.Source.ID)}`);
    } else if (view === 'question' || view === 'result') {
      if (this.tally.total > 0 || this.guide?.index) await this.end();
      else await this.go(HOME);
    } else if (view === 'browse_item') {
      const origin = navigationState(globalThis.history.state).browseReturn;
      if (origin) {
        globalThis.history.back();
      } else await this.request('/ui/browse', undefined, 'replace');
    } else {
      await this.go(HOME);
    }
  }

  // ---- practice rounds ----

  private resetSession(href: string): void {
    this.session = new Session();
    this.tally = { total: 0, correct: 0, streak: 0 };
    this.dueSkipped.clear();
    this.sessionHref = this.withDueExclusions(href);
    this.retrying = false;
    this.draining = false;
  }

  async start(href: string, history: History = 'push', dailyLimit?: number): Promise<void> {
    if (this.pending) return;
    this.guide = undefined;
    this.sessionSteps = undefined;
    this.startedAt = new Date().toISOString();
    await this.begin(href, history, dailyLimit);
  }

  private async begin(href: string, history: History, dailyLimit?: number): Promise<boolean> {
    this.dailyLimit = dailyLimit;
    this.fixedRoundTotal = 0;
    this.resetSession(href);
    href = this.sessionHref;
    if (!(await this.request(href, undefined, history))) return false;
    this.noteRoundTotal();
    this.forgetRound();
    const s = this.screen;
    // The server names the URL that serves the next question; retries must not replace it.
    if (s.view === 'question') this.sessionHref = s.data.NextHref || href;
    return true;
  }

  /** Runs a short session: the given plan steps one after another, then one summary for all of them. */
  async startSession(steps: GuideStep[]): Promise<void> {
    if (this.pending || !steps.length) return;
    this.sessionSteps = undefined;
    this.guide = { steps, index: 0 };
    this.startedAt = new Date().toISOString();
    await this.beginStep('push');
  }

  /** Starts the short session's current step, passing over steps with nothing to ask, or ends the session after the last. */
  private async beginStep(history: History): Promise<void> {
    for (let step = currentStep(this.guide); step; step = currentStep(this.guide)) {
      if (!(await this.begin(step.href, history, step.count))) return;
      if (this.screen.view !== 'unavailable') {
        // Kept before the step's first answer, so closing the app between steps does not lose the earlier ones.
        this.keepRound();
        return;
      }
      this.guide = recordStep(this.guide!, { correct: 0, total: 0 }, [], true);
      history = 'replace';
    }
    await this.end();
  }

  /** A round that reached its length ends the session's step, or the round itself when it is not part of one. */
  private async endRound(): Promise<void> {
    if (!this.guide) return this.end();
    this.guide = recordStep(this.guide, this.tally, [...this.session.misses.values()]);
    await this.beginStep('replace');
  }

  startDrill(kind: Kind): Promise<void> {
    return this.start(quizHref(this.settings, kind));
  }

  startHiragana(): Promise<void> {
    return this.start(quizHref(defaultSettings, 'kana'));
  }

  /** Practises one JLPT level's words without changing the saved vocabulary set. */
  startWordPath(set: string): Promise<void> {
    return this.start(wordPathHref(this.settings, set));
  }

  /** Asks a set of a lesson's own questions; passing it offers the next lesson. */
  startLessonCheck(course: number, lesson: number): Promise<void> {
    return this.start(lessonCheckHref(course, lesson));
  }

  /** Practises the mistakes notebook: saved corrections and most-missed items, each once. */
  startMistakes(): Promise<void> {
    return this.start(mistakesHref());
  }

  /** Practises a textbook's words without changing the saved vocabulary set. */
  startCourse(course: number, lesson: number, only = false): Promise<void> {
    return this.start(this.courseWordsHref(course, lesson, only));
  }

  startCourseSentences(course: number, lesson: number, only = false): Promise<void> {
    return this.start(courseSentenceHref(this.settings, course, lesson, only));
  }

  startCourseGrammar(course: number, lesson: number, only = false): Promise<void> {
    return this.start(courseGrammarHref(course, lesson, only));
  }

  startCourseOrder(course: number, lesson: number, only = false): Promise<void> {
    return this.start(courseOrderHref(course, lesson, only));
  }

  /** Moves the learner on to a lesson, possibly in the series' next volume, and stays on the home screen. */
  advanceLesson(course: number, lesson: number): Promise<boolean> {
    return this.post('/ui/course/current', { id: String(course), lesson: String(lesson), then: 'home' });
  }

  /** Removes an imported textbook after the learner confirms; progress on its words stays. */
  async deleteCourse(course: number, title: string): Promise<void> {
    if (!(await confirmDialog(this.tg, this.t('confirm.deleteCourse', { title })))) return;
    await this.post('/ui/course/delete', { id: String(course) });
  }

  /** Keeps a pasted text and opens it; false leaves the form as it was, with the reason in error. */
  async saveText(event: SubmitEvent): Promise<boolean> {
    event.preventDefault();
    const body = new URLSearchParams(new FormData(event.currentTarget as HTMLFormElement) as unknown as Record<string, string>);
    const id = await this.changeText('/ui/reading/own', body);
    return id !== undefined && this.go(`/ui/reading?source=own&id=${encodeURIComponent(id)}`);
  }

  /** Has the AI write a text from the learner's words and opens it. */
  async writeStory(): Promise<void> {
    const id = await this.changeText('/ui/reading/own/story', new URLSearchParams());
    if (id !== undefined) await this.go(`/ui/reading?source=own&id=${encodeURIComponent(id)}`);
  }

  async deleteText(id: string, title: string): Promise<void> {
    if (!(await confirmDialog(this.tg, this.t('confirm.deleteText', { title })))) return;
    if (await this.changeText('/ui/reading/own/delete', new URLSearchParams({ id })) === undefined) return;
    await this.request('/ui/reading?source=own', undefined, 'replace');
  }

  /** Posts a change to the learner's own texts and returns the changed text's id, or undefined after an error. */
  private async changeText(path: string, body: URLSearchParams): Promise<string | undefined> {
    if (this.pending) return undefined;
    this.pending = true;
    this.error = '';
    const generation = this.accountGeneration;
    try {
      const envelope = await api(path, body);
      if (envelope.view !== 'own_text') throw new Error('unexpected own text reply');
      return generation === this.accountGeneration ? envelope.data.ID : undefined;
    } catch (err) {
      if (generation === this.accountGeneration) this.error = userMessage(err, this.locale);
      return undefined;
    } finally {
      if (generation === this.accountGeneration) this.pending = false;
    }
  }

  async answerSuggestion(id: number, add: boolean): Promise<boolean> {
    const screen = this.screen;
    if (this.pending || screen.view !== 'review' || !screen.data.Suggestions?.some(s => s.ID === id)) return false;
    this.error = '';
    let current: Screen = screen;
    let accepted = false;
    try {
      const response = await api(add ? '/ui/api/suggestions/add' : '/ui/api/suggestions/dismiss', new URLSearchParams({ id: String(id) }));
      if (current !== this.screen) return false;
      if (response.view !== 'suggestion') throw new Error('unexpected suggestion reply');
      const Suggestions = screen.data.Suggestions.filter(s => s.ID !== id);
      current = this.screen = { view: 'review', data: { ...screen.data, Suggestions } };
      accepted = true;
      if (add) {
        // request() skips while another page loads, which would leave the new correction out.
        const refreshed = await api('/ui/review');
        if (refreshed.view !== 'review') throw new Error('unexpected review reply');
        if (current === this.screen) this.screen = refreshed as Plain;
      }
      return true;
    } catch (err) {
      if (current === this.screen) this.error = userMessage(err, this.locale);
      return accepted;
    }
  }

  startReview(): Promise<void> {
    return this.start(this.reviewHref);
  }

  /** Brings a resting card back to today's reviews; the reply is the refreshed mistakes notebook. */
  endRest(card: RestingCard): Promise<boolean> {
    return this.post('/ui/review/rest/end', { kind: card.Kind, direction: card.Direction, key: card.Key });
  }

  /** Erases one drill's progress and history after the learner confirms; the reply is the refreshed home screen. */
  async resetProgress(kind: Kind): Promise<void> {
    const title = this.kindTitle(kind);
    if (!(await confirmDialog(this.tg, this.t('confirm.resetProgress', { title })))) return;
    await this.post('/ui/progress/reset', { kind });
  }

  async answer(picked: string): Promise<void> {
    const s = this.screen;
    if (s.view !== 'question' || this.pending || this.composing) return;
    if (isListening(s.data.Direction) && !this.listeningReady) return;
    if (this.answerToRetry !== null && picked !== this.answerToRetry) return;
    this.player.unlock();
    if (!(await this.request('/ui/answer', answerBody(s.kind, s.data, picked, s.typed, this.retrying, this.answerRequestID)))) {
      if (this.screen.view === 'question') this.answerToRetry = picked;
      return;
    }
    this.answerToRetry = null;
    const now = this.screen;
    if (now.view !== 'result') return;
    this.session.record(now.data.Correct === true, missOf(s.kind, s.data), this.retrying);
    this.retryQueued = this.session.hasRetry(missOf(s.kind, s.data));
    this.tally = { total: this.session.total, correct: this.session.correct, streak: this.session.streak };
    this.keepRound();
    haptic(this.tg, now.data.Correct === true);
  }

  private keepRound(): void {
    if (!this.loggedIn) return;
    const round: RoundSnapshot = {
      href: this.sessionHref,
      url: location.pathname + location.search,
      limit: this.dailyLimit,
      session: this.session.snapshot(),
      skipped: [...this.dueSkipped],
      day: localDay(),
      guide: this.guide,
      started: this.startedAt || undefined,
    };
    saveRound(this.account, round);
    this.unfinished = round;
  }

  private forgetRound(): void {
    clearRound(this.account);
    this.unfinished = undefined;
  }

  /** Brings back today's unfinished round; returns false when there is none left to bring back. */
  private restoreRound(): boolean {
    const round = loadRound(this.account);
    if (!round) {
      this.forgetRound();
      return false;
    }
    this.dailyLimit = round.limit;
    this.session = Session.restore(round.session);
    this.tally = { total: this.session.total, correct: this.session.correct, streak: this.session.streak };
    this.dueSkipped = new Set(round.skipped);
    this.sessionHref = round.href;
    this.retrying = false;
    this.draining = false;
    this.guide = round.guide;
    this.startedAt = round.started ?? '';
    this.sessionSteps = undefined;
    return true;
  }

  /** Continues the round that was left before its summary; false when there was none to continue. */
  async resumeRound(history: History = 'push'): Promise<boolean> {
    if (this.pending || !this.restoreRound()) return false;
    if (this.roundDone) await this.endRound();
    else await this.next(history);
    return true;
  }

  /** Ends the round that was left before its summary and shows that summary. */
  async finishRound(): Promise<void> {
    if (this.pending || !this.restoreRound()) return;
    await this.end();
  }

  async next(history: History = 'replace'): Promise<void> {
    if (this.pending) return;
    if (this.roundDone) return this.endRound();
    // At the round limit, finish pending reinforcement without counting it as new work.
    const retry = this.session.nextRetry(this.firstAttemptsDone);
    const href = retry ? retryHref(retry, this.settings) : this.withDueExclusions(this.sessionHref || '/ui/quiz');
    const ok = await this.request(href, undefined, history);
    if (ok) {
      this.retrying = !!retry;
      this.noteRoundTotal();
    }
    if (!ok && retry) this.session.restoreRetry(retry);
    // The due queue can run dry mid-round; the round still deserves its summary.
    else if (ok && this.screen.view === 'unavailable' && this.tally.total > 0) {
      this.draining = true;
      await this.next();
    }
  }

  private noteRoundTotal(): void {
    if (this.screen.view === 'question' && lastRoundTotal() > 0) this.fixedRoundTotal = lastRoundTotal();
  }

  private withDueExclusions(href: string): string {
    const url = new URL(href, 'http://nihongo.local');
    if (url.searchParams.get('kind') !== 'due') return href;
    url.searchParams.delete('skip');
    for (const identity of this.dueSkipped) url.searchParams.append('skip', identity);
    return url.pathname + url.search;
  }

  async skipTechnical(): Promise<void> {
    if (this.screen.view !== 'question' || !isListening(this.screen.data.Direction) || this.pending || this.answerToRetry !== null) return;
    this.player.stop();
    if (this.screen.data.FromDueQueue) {
      const miss = missOf(this.screen.kind, this.screen.data);
      this.dueSkipped.add(JSON.stringify([miss.kind, miss.direction, miss.key]));
      if (this.dueSkipped.size >= 100) {
        await this.end();
        if ((this.screen as Screen).view === 'summary') this.error = this.t('error.skipLimit', { count: 100 });
        return;
      }
    } else {
      this.sessionHref = withoutListening(this.sessionHref);
    }
    await this.next();
  }

  async end(): Promise<void> {
    if (this.pending) return;
    let guide = this.guide;
    // Leaving mid-step still counts the step's answers so far.
    if (guide && guide.index < guide.steps.length) guide = recordStep(guide, this.tally, [...this.session.misses.values()]);
    const tally = guide ? guideTotals(guide) : { ...this.tally, misses: [...this.session.misses.values()] };
    const body = new URLSearchParams(this.sessionHref.split('?')[1] ?? '');
    body.set('correct', String(tally.correct));
    body.set('total', String(tally.total));
    if (this.startedAt) body.set('round_started', this.startedAt);
    for (const miss of tally.misses) {
      body.append('miss_kind', miss.kind);
      body.append('miss_key', miss.key);
      body.append('miss_direction', miss.direction);
    }
    this.planRound = this.dailyLimit !== undefined;
    this.sessionSteps = guide?.steps;
    if (await this.request('/ui/summary', body, 'replace', HOME)) {
      this.guide = undefined;
      this.forgetRound();
    }
  }

  /** Today's plan as it stands now, for the summary of a plan round; undefined when it cannot be read. */
  async planToday(): Promise<HomeData | undefined> {
    try {
      const envelope = await api(HOME);
      return envelope.view === 'home' ? envelope.data : undefined;
    } catch {
      return undefined;
    }
  }

  /** Opens a few more new items for today, then starts the round the daily limit stopped, or stays on the home screen. */
  async learnMoreToday(): Promise<void> {
    if (this.pending) return;
    const path = '/ui/daily-plan/more';
    if (this.screen.view !== 'unavailable') {
      const scroll = window.scrollY;
      if (await this.post(path)) window.scrollTo(0, scroll);
      return;
    }
    const generation = this.accountGeneration;
    this.pending = true;
    this.error = '';
    try {
      // The reply is the home screen, which would flash by before the question.
      await api(path, new URLSearchParams());
    } catch (err) {
      if (generation === this.accountGeneration) this.error = userMessage(err, this.locale);
    }
    if (generation !== this.accountGeneration) return;
    this.pending = false;
    if (!this.error) await this.start(this.sessionHref, 'replace', this.dailyLimit);
  }

  // ---- forms and actions ----

  async submitForm(event: SubmitEvent, path: string, method: 'GET' | 'POST' = 'POST'): Promise<void> {
    event.preventDefault();
    const body = new URLSearchParams(new FormData(event.currentTarget as HTMLFormElement) as unknown as Record<string, string>);
    if (method === 'GET') await this.go(`${path}?${body}`);
    else await this.request(path, body);
  }

  /** Turns reminders as notifications on for this device, asking the browser first. */
  async turnOnPush(key: string): Promise<void> {
    if (this.pending) return;
    this.pending = true;
    this.error = '';
    let subscription: Record<string, string> | undefined;
    try {
      subscription = await subscribePush(key);
      if (!subscription) this.error = this.t('reminder.push.denied');
    } catch {
      this.error = this.t('reminder.push.failed');
    }
    this.pending = false;
    if (subscription) await this.request('/ui/reminder/push', new URLSearchParams({ action: 'subscribe', ...subscription }));
  }

  async turnOffPush(): Promise<void> {
    // The server stops sending even if the browser keeps its subscription.
    await unsubscribePush().catch(() => {});
    await this.request('/ui/reminder/push', new URLSearchParams({ action: 'unsubscribe' }));
  }

  async testPush(): Promise<void> {
    await this.request('/ui/reminder/push', new URLSearchParams({ action: 'test' }));
  }

  async mark(item: BrowseItemData, mark: string): Promise<void> {
    if (mark === 'forgotten' && !(await confirmDialog(this.tg, this.t('confirm.markForgotten')))) return;
    await this.request('/ui/browse/item/mark', new URLSearchParams({ key: `${item.Word.Kanji}\t${item.Word.Kana}`, mark }));
  }

  guardMockExit(): () => void {
    this.activeMock = { url: location.href, state: history.state };
    const beforeUnload = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener('beforeunload', beforeUnload);
    return () => {
      this.activeMock = undefined;
      window.removeEventListener('beforeunload', beforeUnload);
    };
  }

  /** Hands in a mock test; choices keep the exam's question order, blank when unanswered. */
  async submitMock(token: string, choices: string[], seconds: number): Promise<void> {
    const unanswered = choices.filter((c) => c === '').length;
    if (unanswered > 0 && !(await confirmDialog(this.tg, this.t('mock.confirmUnanswered', { count: unanswered })))) return;
    const body = new URLSearchParams({ token, seconds: String(Math.round(seconds)) });
    for (const choice of choices) body.append('choice', choice);
    await this.request('/ui/mock', body);
  }

  post(path: string, params: Record<string, string> = {}): Promise<boolean> {
    return this.request(path, new URLSearchParams(params));
  }

  setPrefs(patch: Partial<Prefs>): void {
    if (!this.loggedIn && 'locale' in patch) {
      this.preLoginLocale = normalizeLocalePref(patch.locale);
    }
    this.prefs = { ...this.prefs, ...patch };
    savePrefs(this.prefs);
    setAPILocale(this.locale);
    this.syncPreferences();
  }

  persistSettings(): void {
    saveSettings(this.settings);
    this.syncPreferences();
  }

  // ---- keyboard ----

  /**
   * Digits answer a choice question. Enter and Space are deliberately left to
   * whichever control has focus: the result screen focuses its Next button, so
   * a handler here would fire twice and skip a question.
   */
  private handleKey(event: KeyboardEvent): void {
    if (event.ctrlKey || event.metaKey || event.altKey || event.isComposing || this.pending) return;
    if (event.target instanceof HTMLElement && event.target.closest('input, textarea, select, button, a')) return;
    const s = this.screen;
    if (s.view === 'question' && !this.learning && !s.typed && s.kind !== 'order' && s.data.Direction !== 'writing' && !(s.kind === 'kanji' && s.data.Direction === 'write') && /^[1-4]$/.test(event.key)) {
      const option = s.data.Options[Number(event.key) - 1];
      if (option !== undefined) void this.answer(option);
    } else if (s.view === 'result' && event.key === 'Enter') {
      event.preventDefault();
      void this.next();
    }
  }
}

export const app = new App();
