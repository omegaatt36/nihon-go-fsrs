
export type BuiltinKind = 'kana' | 'vocab' | 'verb' | 'adjective' | 'particle' | 'cloze' | 'sentence' | 'grammar' | 'order' | 'counter' | 'kanji' | 'onyomi' | 'lesson_word' | 'lesson_cloze';
export type Kind = BuiltinKind | (string & {});

export interface Word {
  Kanji: string;
  Kana: string;
  Romaji: string;
  Simple: string;
  SimpleEN?: string;
  English: string;
  ExampleJP: string;
  ExampleEN: string;
  Audio: string;
  ExampleAudio?: string;
  PitchDemoAudio?: string;
  PitchDemoText?: string;
  Level: string;
  Pitch: number[] | null;
  FalseFriend?: string;
  FalseFriendEN?: string;
}

export interface Sentence {
  Key?: string;
  Prefix: string;
  Answer: string;
  Suffix: string;
  Translation: string;
  Level?: string;
  KanjiBlank?: boolean;
}

export interface Segment {
  Text: string;
  Reading: string;
}

export interface ReadingSource {
  ID: string;
  Name: string;
  URL: string;
  License: string;
  Notice: string;
  AutoRuby: boolean;
  Graded: boolean;
}

export interface ReadingArticle {
  ID: string;
  Revision: string;
  Title: string;
  URL: string;
  Published: string;
  Authors: string[];
  Categories: string[] | null;
  Sentences: Segment[][] | null;
  Minutes: number;
  Lesson: number;
  Translations: string[] | null;
  CategoriesEN?: string[] | null;
  TranslationsEN?: string[] | null;
  ByAI?: boolean;
  SavedPct?: number;
}

export interface ReadingWord {
  Key: string;
  Own?: boolean;
  Surface: string;
  Text: string;
  Reading: string;
  Summary: string;
  Level: string;
  DetailHref: string;
  State?: 'new' | 'next' | 'met';
  Count?: number;
}

export interface KnownWords {
  Words: number;
  Known: number;
  Pct: number;
  Readable: boolean;
  New: number;
  Next: string[] | null;
}

export interface ShadowData {
  Title: string;
  Sentences: { Text: string; Meaning: string; Audio: string }[];
}
export interface ReadingData {
  DailyShadow: number[] | null;
  ShadowEnabled: boolean;
  ShadowDue: Record<string, number[]> | null;
  ReviewShadow: boolean;
  Sources: ReadingSource[];
  Feed: {
    Source: ReadingSource;
    Articles: ReadingArticle[];
    FetchedAt: string;
    Stale: boolean;
    Warning: string;
  };
  Article: ReadingArticle | null;
  SentenceAudio?: string[] | null;
  Known?: Record<string, KnownWords>;
  Frequent?: ReadingWord[];
  AIAllowed: boolean;
  Story?: { Words: number; Needed: number };
  Study?: { Words: ReadingWord[] | null };
}

export interface KanaEntry {
  h: string;
  k: string;
  r: string;
}

export type Labels = Record<string, Record<string, string>>;

export interface Bootstrap {
  AppName: string;
  DevMode: boolean;
  AllowGuest: boolean;
  CodeSignIn: boolean;
  BotSignIn: boolean;
  ExternalSignIn: string;
  JoinRequests: boolean;
  LocalSignIn: boolean;
  HasSession: boolean;
  UserID?: string;
  AdminEnabled: boolean;
  LiveEnabled: boolean;
  SpeakEnabled?: boolean;
  ClipsEnabled?: boolean;
  Labels: Labels;
  Kana: KanaEntry[];
  Preferences?: { Settings: unknown; Prefs: unknown } | null;
  Language?: StudyLanguage;
  Drills?: OfferedDrill[];
  Scenes: Record<string, Record<string, SceneText>>;
}

export interface SceneText {
  Title: string;
  Goal: string;
}

export interface OfferedDrill {
  Kind: Kind;
  Title?: string;
  TitleEN?: string;
  Hint?: string;
  HintEN?: string;
  Badge?: string;
  CourseWords?: boolean;
  ListenHint?: string;
  ListenHintEN?: string;
  Typed?: boolean;
}

export interface StudyLanguage {
  Target: string;
  LearnerLanguages: string[];
  Reading: 'furigana' | 'ipa';
  SpeechVoice: string;
  Greeting: string;
  CourseSample: CourseSample;
}

export interface SampleWord {
  Text: string;
  Reading: string;
}

export interface CourseSample {
  I: SampleWord;
  Student: SampleWord;
  Book: SampleWord;
  Water: SampleWord;
  IAmAStudent: string;
  AreYouAStudent: string;
  YesIAm: string;
}

export interface Counter {
  Show: boolean;
  Count: number;
}

export interface DrillCard {
  Kind: Kind;
  Title: string;
  Due: Counter;
  Coverage: { Show: boolean; Have: number; Total: number };
  Started: boolean;
}

export interface WordPath {
  Show: boolean;
  Set: string;
  Label: string;
  Total: number;
  Learned: number;
  Learning: number;
  Unseen: number;
  DaysLeft: number;
  Done: boolean;
}

export interface CourseTrack {
  ID: number;
  Lessons: number;
  CurrentLesson: number;
  LessonTitle: string;
  Volume: number;
  Volumes: number;
  VolumeTitle: string;
  Next?: NextLesson;
  LessonTotal: number;
  LessonLearned: number;
  LessonLearning: number;
  Total: number;
  Learned: number;
  CanDo: LessonCanDo;
  Check?: LessonCheck;
  Today?: LessonStep[];
}

export interface LessonCheck {
  Ready: boolean;
  Correct: number;
  Total: number;
  Passed: boolean;
}

export interface LessonCheckResult {
  Course: number;
  Lesson: number;
  Correct: number;
  Total: number;
  Passed: boolean;
  Finished: boolean;
  Untested?: number;
  Next?: NextLesson;
}

export interface NextLesson {
  Course: number;
  Lesson: number;
  Title: string;
  Volume: number;
}

export interface LessonCanDo {
  Sentences: number;
  Understood: number;
  Words: number;
  Known: number;
  Done: boolean;
}

export interface LessonStep {
  Kind: 'words' | 'grammar' | 'sentences' | 'order' | 'cloze' | 'rolePlay';
  Count: number;
  Goal: number;
  Optional?: boolean;
  CatchUp?: CatchUp;
  First?: number;
}

export interface CatchUp {
  Course: number;
  Lesson: number;
  Volume: number;
  Unmet: number;
}

export interface Track {
  ID: string;
  Aliases?: string[];
  Short: string;
  Title: string;
  Words?: WordPath;
  Course?: CourseTrack;
}

export interface Mission {
  ID: string;
  Pattern: string;
  Targets: { Text: string; Weak: boolean; Due: boolean; Wrong: number }[];
}

export interface WeekSummary {
  Start: string;
  Days: number;
  Met: number;
  Learned: number;
  Reviews: number;
  Recalled: number;
}

export interface WeeklyRecap {
  Week: WeekSummary;
  Milestones?: Milestone[];
  Comeback?: string;
}

export interface PlanUnavailable {
  More: number;
  Paused: boolean;
}

export interface HomeData {
  Recap?: WeeklyRecap;
  Day: { Drills: number; SecondsPerDrill?: number; Shadowed: number; ShadowDue: number; ShadowHref: string; Article: string; Title: string; Mission: string; Spoke: boolean } | null;
	LearningState: 'new' | 'due' | 'completed' | 'idle' | 'unavailable';
	TodayAnswers: number;
  Plan?: { NewLimit: number; ExtraToday: number; Timezone: string; Introduced: number };
  PlanAvailable: boolean;
  MoreNewItems: number;
  TotalDue: Counter;
  Streak: { Show: boolean; DaysThisWeek: number; Weeks: number; WeekGoal: number };
  Cards: DrillCard[];
  WordPath: WordPath;
  DueAvailable: boolean;
  IsAdmin: boolean;
  ReminderConfigured: boolean;
  AgentsConfigured: boolean;
  LiveAvailable: boolean;
  RolePlayAvailable: boolean;
  ReadingAvailable: boolean;
  WordListAvailable: boolean;
  HasGrammarList: boolean;
  Readable?: { ID: string; Title: string; Pct: number }[];
  Resting?: number;
  CoursesAvailable: boolean;
  MockAvailable: boolean;
  Tracks?: Track[] | null;
  DefaultTrack: string;
}

export interface ParamsData {
  Kind: Kind;
  Title: string;
}

export interface Question {
  Kind?: Kind;
  Mode?: string;
  Direction?: string;
  Set?: string;
  Form?: string;
  Input?: string;
  Prompt: string;
  Answer: string;
  Options: string[];
  Joiner?: string;
  Accepted?: string[];
  Romaji?: string;
  Glyph?: string;
  Hiragana?: string;
  Audio?: string;
  Word?: Word;
  Sentence?: Sentence;
  Affixes?: { Prefix: string; Stem: string; Suffix: string; Reading: string };
  StemOnly?: boolean;
  PromptAudio?: boolean;
  Speech?: string;
  FromDueQueue?: boolean;
  Typable?: boolean;
  First?: boolean;
  Recall?: boolean;
  Reading?: string;
  Ruby?: Segment[] | null;
  ItemKey?: string;
  Lesson?: number;
  Title?: string;
  Pattern?: string;
  Note?: string;
  Example?: { JA: string; ZH: string; Audio?: string } | null;
  Group?: string;
  Counter?: string;
  Meaning?: string;
  Kanji?: KanjiInfo;
  Onyomi?: OnyomiPrompt;
  NextHref: string;
}

export interface OnyomiPrompt {
  Traditional?: string;
  Zhuyin: string;
  Pinyin: string;
  Taiwanese?: string;
  Untaught: boolean;
}

export interface OnyomiResult {
  Rule: OnyomiRule;
  Untaught: boolean;
  Exception: boolean;
  FitsRule: boolean;
  Others: string[] | null;
  Word: string;
  WordReading: string;
  Tally?: OnyomiTally;
}

export interface OnyomiRule {
  ID: string;
  From: string;
  To: string;
  Text: string;
  Holds: number;
  Total: number;
}

export interface OnyomiTally {
  BeforeRight: number;
  Before: number;
  AfterRight: number;
  After: number;
}

export interface MandarinHelp {
  Pinyin: string;
  Hints: { Rule: 'ng' | 'n' | 'entering'; On: string[] }[] | null;
}

export interface KanjiInfo {
  Char: string;
  Meaning: string;
  MeaningEN: string;
  On: string[] | null;
  Kun: string[] | null;
  Strokes: number;
  Level: string;
  Speech: string;
}

export interface VerbForm {
  Key?: string;
  Label: string;
  Value: string;
  Tested: boolean;
}

export interface Result {
  Correct: boolean;
  Picked: string;
  Answer?: string;
  Audio?: string;
  Glyph?: string;
  Romaji?: string;
  Word?: Word;
  Sentence?: Sentence;
  Forms?: VerbForm[];
  Class?: string;
  ClassLabel?: string;
  AnswerRuby?: Segment[] | null;
  Speech?: string;
  Reading?: string;
  Meaning?: string;
  Title?: string;
  Pattern?: string;
  Note?: string;
  Accepted?: string[];
  Chunks?: string[];
  Kanji?: KanjiInfo;
  Examples?: Word[] | null;
  Mandarin?: MandarinHelp;
  Onyomi?: OnyomiResult;
  Explain?: string;
  NextHref: string;
}

export interface SummaryData {
  Correct: number;
  Total: number;
  Missed: { Label: string; RetryHref: string }[];
  AgainHref: string;
  Check?: LessonCheckResult;
  Gains?: SummaryGains;
  Milestones?: Milestone[];
}

export interface Milestone {
  Kind: 'words' | 'level' | 'lesson';
  Count?: number;
  Level?: string;
  Lesson?: number;
  Volume?: number;
  Book?: string;
  ReachedAt?: string;
}

export interface SummaryGains {
  Met: number;
  Learned: number;
  Words?: string[];
  Tracks?: TrackGain[];
}

export interface TrackGain {
  ID: string;
  Lesson?: number;
  Volume?: number;
  Level?: string;
  Learned: number;
  Total: number;
  Added: number;
}

export interface Band {
  Label: string;
  Count: number;
}

export interface StatsSection {
  Kind?: Kind;
  Title: string;
  Bands: Band[];
  DueNow: number;
  AccuracyPct: number;
  Last7Days: number;
}

export interface RecallPair {
  Correct: number;
  Total: number;
}

export interface ForecastDay {
  Date: string;
  DateLabel: string;
  Weekday: string;
  DueCount: number;
  WidthPct: number;
}

export interface DailyAnswer {
  Date: string;
  DateLabel: string;
  Weekday: string;
  Total: number;
  Correct: number;
  AccuracyPct: number;
  WidthPct: number;
}

export interface StatsData {
  Sections: StatsSection[];
  Forecast: ForecastDay[] | null;
  Forecast30Days: number;
  Recall: { NextDay: RecallPair; ThreeDays: RecallPair; UnaidedNextDay: RecallPair; UnaidedThreeDays: RecallPair; Retention: RecallPair } | null;
  TargetRetentionPct: number;
  Daily: DailyAnswer[] | null;
  DailyTotal: number;
  DailyAccuracyPct: number;
  Milestones?: { Reached: Milestone[]; Words: number; Next: number };
  Weeks?: WeekSummary[];
}

export interface ReviewCorrection {
  ID: number;
  Said: string;
  JA: string;
  ZH: string;
  Note: string;
  RetryHref: string;
}

export interface ReviewSuggestion {
  ID: number;
  Source: string;
  Said: string;
  JA: string;
  ZH: string;
  Note: string;
}

export interface ReviewData {
  Corrections?: ReviewCorrection[] | null;
  CanSaveCorrections?: boolean;
  Suggestions?: ReviewSuggestion[] | null;
  PracticeHref?: string;
  PracticeCount?: number;
  Sections: { Kind?: Kind; Title: string; Entries: { Label: string; Correct: number; Wrong: number; RetryHref: string; DetailHref?: string }[] | null }[];
  MnemonicAvailable?: boolean;
  Recurring?: RecurringMistake[] | null;
  Resting?: RestingCard[] | null;
}

export interface RestingCard {
  Kind: Kind;
  Direction: string;
  Key: string;
  Label: string;
  Wrong: number;
  BackOn: string;
}

export interface RecurringMistake {
  Pattern: 'small_tsu' | 'long_vowel' | 'voicing' | 'small_kana' | 'particle' | 'form';
  Kind: Kind;
  Detail?: string;
  Count: number;
  Items: { Label: string; Expected: string; Picked: string; RetryHref: string }[];
}

export interface BrowseRow {
  Kanji: string;
  Kana: string;
  Summary: string;
  Level: string;
  Practiced: boolean;
  Percent: number;
  Mark: string;
  DetailHref: string;
}

export interface BrowseData {
  Rows: BrowseRow[] | null;
  Query: string;
  Set: string;
  Band: string;
  Bands: { Value: string; Label: string }[];
  Page: number;
  TotalPages: number;
  Total: number;
  PrevHref: string;
  NextHref: string;
}

export interface BrowseItemData {
  Word: Word;
  Level: string;
  Mark: string;
  HasAudio: boolean;
  KanjiRuby: Segment[] | null;
  ExampleRuby: Segment[] | null;
  Practiced: boolean;
  Rows: { DirectionKey?: string; Direction: string; Percent: number; Correct: number; Wrong: number; Due: string }[] | null;
  MnemonicAllowed?: boolean;
  Mnemonic?: WordMnemonic | null;
}

export interface CourseWordData {
  Word: string;
  Reading: string;
  Meaning: string;
  Lesson: number;
  Correct: number;
  Wrong: number;
  MnemonicAllowed: boolean;
  Mnemonic: WordMnemonic | null;
}

export interface WordMnemonic {
  Tip: string;
  Examples: { Japanese: string; Reading: string; Meaning: string }[] | null;
}

export type LiveOutcome = 'correct' | 'correct_after_hint' | 'wrong' | 'revealed' | 'unclear';

export interface LiveReviewItem {
  Index: number;
  Text: string;
  Meaning: string;
  Outcome: LiveOutcome;
  ToMeaning: boolean;
  LearnerSaid: string;
  Writes: boolean;
  Correct: boolean;
  Applied: boolean;
}

export interface LiveReview {
  SessionID: number;
  Applied: boolean;
  Expired: boolean;
  Items: LiveReviewItem[];
  Corrections?: LiveCorrection[] | null;
  SaveCorrections?: boolean;
}

export interface LiveCorrection {
  Said: string;
  Target: string;
  Meaning: string;
  Note: string;
}

export interface PreferencesData {
  Drills: Kind[] | null;
}

export interface RolePlayData {
  Scenarios: string[];
  MaxTurns: number;
  Courses: RolePlayCourse[] | null;
  SaveCorrections: boolean;
  Start?: string;
  WeakWords: { Key: string; Text: string }[] | null;
}

export interface RolePlayCourse {
  ID: number;
  Title: string;
  Lesson: number;
  LessonTitle: string;
  Dialogue: boolean;
}

export interface RolePlayHint {
  Text: string;
  Reading: string;
  Meaning: string;
  Furigana: Segment[] | null;
}

export interface RolePlayTurn {
  Reply: string;
  Reading: string;
  Translation: string;
  Furigana: Segment[] | null;
  Corrected: string;
  CorrectedTranslation: string;
  Feedback: string;
  Hints: RolePlayHint[] | null;
  GoalMet: boolean;
  TurnsLeft: number;
  Ended: boolean;
  UsedTargets: string[] | null;
}

export type MockSection = 'kanji_reading' | 'orthography' | 'context' | 'grammar';

export interface MockExamData {
  Set: string;
  Minutes: number;
  Sections: { Section: MockSection; Questions: { Prompt: string; Options: string[] }[] }[] | null;
  Missing: MockSection[] | null;
  Token: string;
}

export interface MockResultData {
  Set: string;
  Correct: number;
  Total: number;
  Seconds: number;
  Sections: { Section: MockSection; Correct: number; Total: number }[] | null;
  Missed: {
    Section: MockSection;
    Prompt: string;
    Choice: string;
    Answer: string;
    Spelling: string;
    Reading: string;
    Gloss: string;
    RetryHref: string;
  }[] | null;
}

export interface GrammarListData {
  Points: GrammarListPoint[] | null;
  Learned: number;
  Started: number;
}

export interface GrammarListPoint {
  Key: string;
  Pattern: string;
  Title: string;
  Meaning: string;
  Connection: string;
  Examples: { JA: string; Meaning: string; Audio: string; Tatoeba: number }[] | null;
  Drillable: boolean;
  Learned: boolean;
  Started: boolean;
}

export interface OnyomiRulesData {
  Rules: OnyomiRuleItem[] | null;
  Tally: OnyomiTally;
}

export interface OnyomiRuleItem extends OnyomiRule {
  Started: boolean;
  Learned: boolean;
  Examples: OnyomiExample[] | null;
  Exceptions: OnyomiExample[] | null;
  Tally: OnyomiTally;
}

export interface OnyomiExample {
  Char: string;
  Zhuyin: string;
  Pinyin: string;
  Reading: string;
  Taiwanese?: string;
}

export interface ExamPlanData {
  Set: string;
  Date: string;
  Minutes: number;
  Calculated: boolean;
  Error?: string;
  Total: number;
  Learned: number;
  Remaining: number;
  Days: number;
  StudyDays: number;
  NeededPerDay: number;
  Capacity: number;
  Fits: boolean;
}

export interface AgentTokenData {
  ID: string;
  Name: string;
  CreatedAt: string;
  ExpiresAt?: string;
  LastUsedAt?: string;
  CanSuggest: boolean;
}

export interface AgentAppData {
  ClientID: string;
  Name: string;
  Host: string;
  ConnectedAt: string;
  LastUsedAt: string;
  CanSuggest: boolean;
}

export interface AgentsData {
  Tokens: AgentTokenData[] | null;
  NewToken: string;
  Error: string;
  Guest: boolean;
  ServerURL: string;
  Apps: AgentAppData[] | null;
  Suggest: boolean;
}

export interface DeviceData {
  ID: string;
  Name: string;
  CreatedAt: string;
  LastUsedAt: string;
  Current: boolean;
}

export interface DevicesData {
  Devices: DeviceData[] | null;
  NewCode: string;
  CanAdd: boolean;
  Provider: string;
  Identities: { ID: number; Label: string }[] | null;
  Notice: string;
  Error: string;
  Guest: boolean;
}

export interface ReminderData {
  Enabled: boolean;
  Time: string;
  Timezone: string;
  Error: string;
  Saved: boolean;
  Telegram: boolean;
  HasTelegram: boolean;
  PushKey: string;
  PushOn: boolean;
  PushDevices: number;
  Notice: string;
}

export interface Cycle {
  At: string;
  Scanned: number;
  Sent: number;
  Failed: number;
  SkippedDedup: number;
  SkippedSilent: number;
  SkippedOptedOut: number;
  SkippedWaiting: number;
  SkippedErrored: number;
}

export interface CourseSummary {
  ID: number;
  Title: string;
  CurrentLesson: number;
  Lessons: number;
  Entries: number;
  Matched: number;
  Map: LessonMapCell[] | null;
  Done: number;
}

export interface LessonMapCell {
  Number: number;
  Title: string;
  Words: number;
  Known: number;
  State: 'done' | 'started' | 'ahead';
  Current: boolean;
}

export interface CoursesData {
  Courses: CourseSummary[] | null;
  Error: string;
  Data: string;
  Guest: boolean;
}

export interface CourseEntry {
  Word: string;
  Reading: string;
  Meaning: string;
  POS: string;
  Key: string;
  Own: boolean;
  Learned: boolean;
  Audio?: string;
  PitchDemoAudio?: string;
  PitchDemoText?: string;
}

export interface CourseLesson {
  Number: number;
  Title: string;
  Words: number;
  Matched: number;
  Learned: number;
  Entries: CourseEntry[] | null;
  Examples: { JA: string; ZH: string; Understood: boolean; Audio?: string }[] | null;
  Dialogue: DialogueLine[] | null;
  CanDo: LessonCanDo;
  Grammar?: GrammarNote[] | null;
  Orders?: number;
  Clozes?: number;
  Check?: LessonCheck;
}

export interface DialogueLine {
  Speaker: string;
  JA: string;
  ZH: string;
  Audio?: string;
}

export interface GrammarNote {
  Key: string;
  Title: string;
  Pattern: string;
  Note: string;
  Examples: { JA: string; ZH: string; Audio?: string }[] | null;
}

export interface CourseData {
  ID: number;
  Title: string;
  CurrentLesson: number;
  OpenLesson: number;
  RolePlay: boolean;
  Lessons: CourseLesson[] | null;
  Imported: {
    Lessons: number[] | null;
    Partial: boolean;
    Entries: number;
    Matched: number;
    Own: number;
    Unmatched: string[] | null;
    Skipped: number;
  } | null;
}

export interface AboutCredit {
  Name: string;
  URL: string;
  License: string;
}

export interface AboutData {
  Credits: AboutCredit[];
  Reading: AboutCredit[];
  Words: number;
  Kanji: number;
  Grammar: number;
  PackFiles: string[];
  PackAttribution: string;
  Audio: boolean;
  AudioPackFiles?: string[];
  AudioPackAttribution?: string;
  AudioPackClips?: number;
}

export interface AdminData {
  RemindersConfigured: boolean;
  StatusError: string;
  TriggerError: string;
  Triggered?: Cycle;
  SendResult?: { UserID: number; Sent: boolean; Reason: string; TotalDue: number };
  HasLast: boolean;
  Last?: Cycle;
  Users: { UserID: number; TotalDue: number; RemindedToday: boolean }[] | null;
  RequestsOpen: boolean;
  Requests: { ID: number; Email: string; EmailVerified: boolean; RequestedAt: string }[] | null;
  Accounts: AdminAccount[] | null;
  Events: { At: string; Action: AccessAction; UserID: string; Label: string }[] | null;
  AccessError: string;
}

export interface AdminAccount {
  ID: string;
  Labels: string[] | null;
  Admin: boolean;
  Listed: boolean;
  Suspended: boolean;
  AI: boolean;
  Audio: boolean;
  Devices: number;
  LastUsedAt?: string;
}

export type AccessAction = 'approve' | 'decline' | 'suspend' | 'restore' | 'sign_out' | 'ai_on' | 'ai_off' | 'audio_on' | 'audio_off';

export const QUESTION_VIEWS = ['quiz', 'type_kana', 'vocab_quiz', 'type_vocab', 'verb_quiz', 'adjective_quiz', 'particle_quiz', 'cloze_quiz', 'sentence_quiz', 'grammar_quiz', 'order_quiz', 'counter_quiz', 'kanji_quiz', 'onyomi_quiz', 'lesson_word_quiz', 'lesson_cloze_quiz', 'choice_quiz'] as const;
export const RESULT_VIEWS = ['result', 'vocab_result', 'verb_result', 'adjective_result', 'particle_result', 'cloze_result', 'sentence_result', 'grammar_result', 'order_result', 'counter_result', 'kanji_result', 'onyomi_result', 'lesson_word_result', 'lesson_cloze_result', 'choice_result'] as const;
export type QuestionView = (typeof QUESTION_VIEWS)[number];
export type ResultView = (typeof RESULT_VIEWS)[number];

export type Envelope =
  | { view: 'bootstrap'; data: Bootstrap }
  | { view: 'home'; data: HomeData }
  | { view: 'shadow'; data: ShadowData }
  | { view: 'shadow_saved'; data: null }
  | { view: 'reading'; data: ReadingData }
  | { view: 'reading_answer'; data: { Answer: string } }
  | { view: 'explain_answer'; data: { Answer: string } }
  | { view: 'word_mnemonic'; data: WordMnemonic }
  | { view: 'live_review'; data: LiveReview }
  | { view: 'role_play'; data: RolePlayData }
  | { view: 'role_play_turn'; data: RolePlayTurn }
  | { view: 'correction'; data: { ID: number } }
  | { view: 'suggestion'; data: { ID: number } }
  | { view: 'own_text'; data: { ID: string } }
  | { view: 'reading_vocabulary'; data: KnownWords }
  | { view: 'reading_words'; data: { Words: ReadingWord[] } }
  | { view: 'pronounce_result'; data: PronounceResult }
  | { view: 'params'; data: ParamsData }
  | { view: 'preferences'; data: PreferencesData }
  | { view: 'live'; data: { Missions: Mission[]; Selected: string } }
  | { view: 'due_unavailable' | 'vocab_unavailable' | 'kanji_unavailable' | 'conjugation_unavailable'; data: null }
  | { view: 'plan_unavailable'; data: PlanUnavailable }
  | { view: QuestionView; data: Question }
  | { view: ResultView; data: Result }
  | { view: 'summary'; data: SummaryData }
  | { view: 'stats'; data: StatsData }
  | { view: 'review'; data: ReviewData }
  | { view: 'browse'; data: BrowseData }
  | { view: 'browse_item'; data: BrowseItemData }
  | { view: 'course_word'; data: CourseWordData }
  | { view: 'exam_plan'; data: ExamPlanData }
  | { view: 'grammar_list'; data: GrammarListData }
  | { view: 'onyomi_rules'; data: OnyomiRulesData }
  | { view: 'about'; data: AboutData }
  | { view: 'mock'; data: MockExamData }
  | { view: 'mock_result'; data: MockResultData }
  | { view: 'reminder'; data: ReminderData }
  | { view: 'agents'; data: AgentsData }
  | { view: 'devices'; data: DevicesData }
  | { view: 'admin'; data: AdminData }
  | { view: 'courses'; data: CoursesData }
  | { view: 'course'; data: CourseData };

export function kindOfQuestion(view: string, question: Question): Kind {
  if (question.Kind) return question.Kind;
  if (view.startsWith('lesson_word')) return 'lesson_word';
  if (view.startsWith('lesson_cloze')) return 'lesson_cloze';
  if (view.startsWith('vocab') || view === 'type_vocab') return 'vocab';
  if (view.startsWith('verb')) return 'verb';
  if (view.startsWith('adjective')) return 'adjective';
  if (view.startsWith('particle')) return 'particle';
  if (view.startsWith('cloze')) return 'cloze';
  if (view.startsWith('sentence')) return 'sentence';
  if (view.startsWith('grammar')) return 'grammar';
  if (view.startsWith('order')) return 'order';
  if (view.startsWith('counter')) return 'counter';
  if (view.startsWith('kanji')) return 'kanji';
  if (view.startsWith('onyomi')) return 'onyomi';
  return 'kana';
}

export function isQuestionView(view: string): view is QuestionView {
  return (QUESTION_VIEWS as readonly string[]).includes(view);
}

export function isResultView(view: string): view is ResultView {
  return (RESULT_VIEWS as readonly string[]).includes(view);
}

export interface PronounceMark {
  Text: string;
  Status: 'ok' | 'wrong' | 'missing' | 'extra';
  Heard: string;
}

export interface PronounceResult {
  Text: string;
  Heard: string;
  Expected: string;
  Scored: boolean;
  Score: number;
  Marks: PronounceMark[] | null;
}
