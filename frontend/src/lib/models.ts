// Shapes of the JSON the Go backend returns, taken from real responses. Every
// API reply is an envelope: `view` names the screen and `data` is its model.

/** The drills the web app has screens and texts for. */
export type BuiltinKind = 'kana' | 'vocab' | 'verb' | 'adjective' | 'particle' | 'cloze' | 'sentence' | 'grammar' | 'order' | 'counter' | 'kanji' | 'onyomi' | 'lesson_word';
/** Any drill, including those a study app brings itself, which arrive in Bootstrap.Drills. */
export type Kind = BuiltinKind | (string & {});

export interface Word {
  Kanji: string;
  Kana: string;
  Romaji: string;
  Simple: string;
  /** Simple in English, for words whose Simple is in another language. */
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
  /** A note that the kanji mean something else in Chinese, in the pack's language. */
  FalseFriend?: string;
  /** FalseFriend in English. */
  FalseFriendEN?: string;
}

export interface Sentence {
  Key: string;
  Prefix: string;
  Answer: string;
  Suffix: string;
  Translation: string;
  Level: string;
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
  /** Textbook lesson a graded passage is written for; 0 for news. */
  Lesson: number;
  /** One Chinese line per sentence of a graded passage. */
  Translations: string[] | null;
  CategoriesEN?: string[] | null;
  TranslationsEN?: string[] | null;
  /** The AI wrote it, so it can hold mistakes. */
  ByAI?: boolean;
  /** Share of its words mastered when the learner saved a text of their own. */
  SavedPct?: number;
}

export interface ReadingWord {
  Surface: string;
  Kanji: string;
  Kana: string;
  Summary: string;
  Level: string;
  DetailHref: string;
  /** Whether the learner can still ask to learn the word next; missing when their progress is unknown. */
  State?: 'new' | 'next' | 'met';
  /** How often the whole article uses the word; only for the words to learn before reading it. */
  Count?: number;
}

/** How much of a text the learner can read, and which of its words they can still ask to learn next. */
export interface KnownWords {
  Words: number;
  Known: number;
  Pct: number;
  Readable: boolean;
  /** Different words not met yet. */
  New: number;
  /** Item keys of the words already asked for, to be taught before other new words. */
  Next: string[] | null;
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
  /** How much of each listed article the learner can already read, by article ID; absent on an article's page. */
  Known?: Record<string, KnownWords>;
  /** Words to learn before reading a long article, the most repeated first; only on its own page. */
  Frequent?: ReadingWord[];
  AIAllowed: boolean;
  /** The AI can write a text once the learner has mastered Needed words; absent where it cannot be asked. */
  Story?: { Words: number; Needed: number };
}

export interface KanaEntry {
  h: string;
  k: string;
  r: string;
}

export type Labels = Record<string, Record<string, string>>;

export interface Bootstrap {
  DevMode: boolean;
  AllowGuest: boolean;
  CodeSignIn: boolean;
  /** The Telegram bot hands out sign-in codes too. */
  BotSignIn: boolean;
  /** Provider to sign in with, such as Google; empty when there is none. */
  ExternalSignIn: string;
  /** Visitors may ask for an account with that provider. */
  JoinRequests: boolean;
  LocalSignIn: boolean;
  HasSession: boolean;
  UserID?: string;
  AdminEnabled: boolean;
  LiveEnabled: boolean;
  SpeakEnabled?: boolean;
  /** False when browser speech replaces the server's audio clips for this account. */
  ClipsEnabled?: boolean;
  Labels: Labels;
  Kana: KanaEntry[];
  Preferences?: { Settings: unknown; Prefs: unknown } | null;
  Language?: StudyLanguage;
  /** The drills this server offers, in listing order. */
  Drills?: OfferedDrill[];
}

/** One drill; the texts come only with a drill the study app brought, as the built-in ones have theirs here. */
export interface OfferedDrill {
  Kind: Kind;
  Title?: string;
  TitleEN?: string;
  Hint?: string;
  HintEN?: string;
  Badge?: string;
  /** Asks the words of a textbook's lessons; at most one drill does. */
  CourseWords?: boolean;
  /** What to do when the drill plays an answer; without one it never does. */
  ListenHint?: string;
  ListenHintEN?: string;
  /** The answers have one spelling, so the learner may choose to type them. */
  Typed?: boolean;
}

/** What the deployment teaches, as the server was started with. Tags are BCP 47. */
export interface StudyLanguage {
  Target: string;
  LearnerLanguages: string[];
  Reading: 'furigana' | 'ipa';
  SpeechVoice: string;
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
  /** The learner has answered this drill, or their history is unavailable. */
  Started: boolean;
}

/** The easiest JLPT level whose words are not all learned yet. */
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

/** A textbook series' progress at the lesson the learner reached in its current volume. */
export interface CourseTrack {
  /** ID, Lessons, CurrentLesson and LessonTitle describe the current volume. */
  ID: number;
  Lessons: number;
  CurrentLesson: number;
  LessonTitle: string;
  /** The current volume's number, 0 when it has none. */
  Volume: number;
  Volumes: number;
  VolumeTitle: string;
  /** The lesson after the current one, in this volume or the next; absent at the series' end. */
  Next?: NextLesson;
  LessonTotal: number;
  LessonLearned: number;
  LessonLearning: number;
  Total: number;
  Learned: number;
  CanDo: LessonCanDo;
  /** The current lesson's end-of-lesson check; absent when checks are off. */
  Check?: LessonCheck;
  /** The day's path through the current lesson; absent when the day is not counted. */
  Today?: LessonStep[];
}

/** A lesson's end-of-lesson check: Ready when the lesson has enough to ask, and the best finished result. */
export interface LessonCheck {
  Ready: boolean;
  Correct: number;
  Total: number;
  Passed: boolean;
}

/** A finished round of an end-of-lesson check; Next is offered once a check of the lesson the learner is at passes. */
export interface LessonCheckResult {
  Course: number;
  Lesson: number;
  Correct: number;
  Total: number;
  Passed: boolean;
  Finished: boolean;
  Next?: NextLesson;
}

/** The lesson a learner moves on to. */
export interface NextLesson {
  Course: number;
  Lesson: number;
  Title: string;
  Volume: number;
}

/** How much of one lesson the learner has in hand: example sentences understood and words known. */
export interface LessonCanDo {
  Sentences: number;
  Understood: number;
  Words: number;
  Known: number;
  /** Every sentence and word is in hand; never for a lesson with nothing to drill. */
  Done: boolean;
}

/** One step of the day's lesson path: today's answers on the lesson's items of that kind, or role-play lines sent. */
export interface LessonStep {
  Kind: 'words' | 'grammar' | 'sentences' | 'order' | 'rolePlay';
  Count: number;
  Goal: number;
  /** Set on a words step that goes back to an earlier lesson whose words are not all met yet. */
  CatchUp?: CatchUp;
}

/** The earlier lesson a words step drills; the drill covers its volume up to that lesson. */
export interface CatchUp {
  Course: number;
  Lesson: number;
  /** The lesson's volume number, 0 when it has none. */
  Volume: number;
  /** The lesson's words not yet met. */
  Unmet: number;
}

/** One training focus on the home screen: a JLPT level's words or a textbook. */
export interface Track {
  ID: string;
  /** Older IDs that name this track too, such as a series' volumes. */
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

/** One Monday-to-Sunday week of practice. */
export interface WeekSummary {
  /** The week's Monday, YYYY-MM-DD. */
  Start: string;
  Days: number;
  /** Items answered for the first time. */
  Met: number;
  /** Words mastered that week that are still mastered now. */
  Learned: number;
  /** Scheduled reviews, and the right ones among them. */
  Reviews: number;
  Recalled: number;
}

/** Last week, looked back on during the first days of a week. */
export interface WeeklyRecap {
  Week: WeekSummary;
  Milestones?: Milestone[];
  /** A word missed before and recalled last week after a gap. */
  Comeback?: string;
}

/** Why today's plan stopped a drill. More is how many new items the learner may add for today, 0 for none. */
export interface PlanUnavailable {
  More: number;
  /** The learner's own daily limit is 0. */
  Paused: boolean;
}

export interface HomeData {
  /** Present during the first days of a week that follows a week with practice. */
  Recap?: WeeklyRecap;
  Day: { Drills: number; SecondsPerDrill?: number; Shadowed: number; ShadowDue: number; ShadowSource: string; Article: string; Title: string; Mission: string; Spoke: boolean } | null;
	LearningState: 'new' | 'due' | 'completed' | 'idle' | 'unavailable';
	TodayAnswers: number;
  Plan?: { NewLimit: number; ExtraToday: number; Timezone: string; Introduced: number };
  PlanAvailable: boolean;
  /** How many new items the learner may add for today now that the limit is reached; 0 offers none. */
  MoreNewItems: number;
  TotalDue: Counter;
  /** Practice counted by week: active days this week, and the run of weeks with at least WeekGoal of them. */
  Streak: { Show: boolean; DaysThisWeek: number; Weeks: number; WeekGoal: number };
  Cards: DrillCard[];
  WordPath: WordPath;
  DueAvailable: boolean;
  IsAdmin: boolean;
  ReminderConfigured: boolean;
  AgentsConfigured: boolean;
  LiveAvailable: boolean;
  RolePlayAvailable: boolean;
  /** False in an app whose study language has no reading sources. */
  ReadingAvailable: boolean;
  /** False in an app whose study language comes with no word list. */
  WordListAvailable: boolean;
  /** The built-in passages the learner can read now, easiest first. */
  Readable?: { ID: string; Title: string; Pct: number }[];
  /** How many cards rest after too many missed days. */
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

/** A question to answer. The server sends the superset; each drill fills its own part. */
export interface Question {
  /** Set by drills the study app brought, which all share one question view. */
  Kind?: Kind;
  Mode?: string;
  Direction?: string;
  Set?: string;
  Form?: string;
  Input?: string;
  Prompt: string;
  Answer: string;
  Options: string[];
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
  /** The sentence or word a listening question plays, to speak when Audio is empty. */
  Speech?: string;
  FromDueQueue?: boolean;
  /** The learner's settings decide whether this one is typed or picked. */
  Typable?: boolean;
  /** The learner has never answered this item, so it is shown before it is asked. */
  First?: boolean;
  /** A well-known reading asked typed, though the learner answers this drill by choice. */
  Recall?: boolean;
  /** The pronunciation of a course's word or an app's own answer, sent only with First. */
  Reading?: string;
  /** A new textbook sentence with readings over its kanji, sent only with First. */
  Ruby?: Segment[] | null;
  /** The textbook sentence drill's progress key: the sentence itself. */
  ItemKey?: string;
  /** The textbook lesson a sentence comes from. */
  Lesson?: number;
  /** The grammar drill's point, named above the sentence. */
  Title?: string;
  /** The grammar drill's shape, explanation and another sentence of the point, sent only with First. */
  Pattern?: string;
  Note?: string;
  Example?: { JA: string; ZH: string; Audio?: string } | null;
  /** The numbers-and-counters drill's group, counter stem, and what the counter counts. */
  Group?: string;
  Counter?: string;
  Meaning?: string;
  /** The kanji drill's character with its readings and gloss. */
  Kanji?: KanjiInfo;
  /** How the on'yomi drill's kanji sounds in Mandarin. */
  Onyomi?: OnyomiPrompt;
  NextHref: string;
}

/** What a learner who reads Chinese knows about the kanji whose on'yomi is asked. */
export interface OnyomiPrompt {
  /** The form written in Taiwan, when it differs. */
  Traditional?: string;
  Zhuyin: string;
  Pinyin: string;
  /** Tâi-lô reading, for a rule Mandarin alone cannot answer. */
  Taiwanese?: string;
  /** The learner has not been shown the rule behind the question yet. */
  Untaught: boolean;
}

/** The rule behind an on'yomi answer. */
export interface OnyomiResult {
  Rule: OnyomiRule;
  Untaught: boolean;
  /** The kanji breaks the rule; FitsRule says the picked reading followed it. */
  Exception: boolean;
  FitsRule: boolean;
  /** The kanji's other on'yomi, scored right too. */
  Others: string[] | null;
  Word: string;
  WordReading: string;
  Tally?: OnyomiTally;
}

/** What one Mandarin or Taiwanese sound becomes in Japanese; Holds of Total kanji in the drill follow it. */
export interface OnyomiRule {
  ID: string;
  From: string;
  To: string;
  Text: string;
  Holds: number;
  Total: number;
}

/** First guesses at kanji the learner had not studied, before and after being shown the rule. */
export interface OnyomiTally {
  BeforeRight: number;
  Before: number;
  AfterRight: number;
  After: number;
}

/** A kanji's Mandarin reading and each rule that links it to the on'yomi listed with it. */
export interface MandarinHelp {
  Pinyin: string;
  Hints: { Rule: 'ng' | 'n' | 'entering'; On: string[] }[] | null;
}

/** One kanji as the kanji drill shows it; On and Kun are display readings such as た（べる）. */
export interface KanjiInfo {
  Char: string;
  Meaning: string;
  MeaningEN: string;
  On: string[] | null;
  Kun: string[] | null;
  Strokes: number;
  Level: string;
  /** Hiragana to speak for the kanji's taught reading. */
  Speech: string;
}

export interface VerbForm {
  Key?: string;
  Label: string;
  Value: string;
  Tested: boolean;
}

/** The server's verdict on one answer, plus what is worth reading afterwards. */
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
  /** The adjective drill's い/な pattern key & name, shown above the forms. */
  Class?: string;
  ClassLabel?: string;
  /** The correct answer with readings over its kanji, when it has any; in a sentence listening result, the sentence that was played. */
  AnswerRuby?: Segment[] | null;
  /** Text to speak when there is no recorded clip, such as a textbook sentence. */
  Speech?: string;
  /** The answer's pronunciation as the course or the app writes it, such as IPA. */
  Reading?: string;
  /** The grammar drill's point, its shape and explanation, shown after each answer. */
  Title?: string;
  Pattern?: string;
  Note?: string;
  /** Every reading the numbers-and-counters drill scores correct, the taught one first. */
  Accepted?: string[];
  /** The word-order drill's sentence cut into its chunks, in order. */
  Chunks?: string[];
  /** The kanji drill's character, and loaded words spelled with it, easiest first. */
  Kanji?: KanjiInfo;
  Examples?: Word[] | null;
  /** After a kanji miss: its Mandarin reading and the on'yomi rules it follows. */
  Mandarin?: MandarinHelp;
  /** The on'yomi drill's rule and how well the learner guesses by the rules. */
  Onyomi?: OnyomiResult;
  /** Present after a miss when AI explanations are on: the server-sealed ticket that asks why. */
  Explain?: string;
  NextHref: string;
}

export interface SummaryData {
  Correct: number;
  Total: number;
  Missed: { Label: string; RetryHref: string }[];
  AgainHref: string;
  /** Set when the round was an end-of-lesson check, scored from the answers on record. */
  Check?: LessonCheckResult;
  /** What the round added to the learner's progress; absent when the server could not tell. */
  Gains?: SummaryGains;
  /** Milestones the round reached for the first time. */
  Milestones?: Milestone[];
}

/** A point of progress the learner reached: mastered words, a whole word list or a finished lesson. */
export interface Milestone {
  Kind: 'words' | 'level' | 'lesson';
  Count?: number;
  Level?: string;
  Lesson?: number;
  Volume?: number;
  Book?: string;
  /** Absent for a milestone reached before milestones were kept. */
  ReachedAt?: string;
}

export interface SummaryGains {
  /** Items answered for the first time during the round. */
  Met: number;
  /** Words that reached review in every direction during the round; Words names the first of them. */
  Learned: number;
  Words?: string[];
  /** Home focuses whose words the round moved on. */
  Tracks?: TrackGain[];
}

export interface TrackGain {
  /** Matches the home screen's track ID. */
  ID: string;
  /** A textbook's current lesson and volume; a word list has Level instead. */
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
  /** Delayed recall in the last 7 days, the same reviews answered without options, and every scheduled review in the last 30 days. */
  Recall: { NextDay: RecallPair; ThreeDays: RecallPair; UnaidedNextDay: RecallPair; UnaidedThreeDays: RecallPair; Retention: RecallPair } | null;
  /** The share of scheduled reviews the schedule aims to keep right. */
  TargetRetentionPct: number;
  Daily: DailyAnswer[] | null;
  DailyTotal: number;
  DailyAccuracyPct: number;
  /** Absent when milestones are off. Next is the next mastered-word count to reach, 0 past the last one. */
  Milestones?: { Reached: Milestone[]; Words: number; Next: number };
  /** The last weeks of practice, this one first. */
  Weeks?: WeekSummary[];
}

/** A role-play or voice-chat correction the learner saved to the notebook. */
export interface ReviewCorrection {
  ID: number;
  Said: string;
  JA: string;
  ZH: string;
  Note: string;
  RetryHref: string;
}

/** A sentence card an AI assistant suggested, waiting for the learner. */
export interface ReviewSuggestion {
  ID: number;
  /** The assistant that suggested it. */
  Source: string;
  Said: string;
  JA: string;
  ZH: string;
  Note: string;
}

export interface ReviewData {
  /** Saved corrections, newest first. */
  Corrections?: ReviewCorrection[] | null;
  CanSaveCorrections?: boolean;
  /** Cards AI assistants suggested, oldest first; none is drilled until added. */
  Suggestions?: ReviewSuggestion[] | null;
  /** Starts a mixed round over the notebook; empty when there is nothing to ask. */
  PracticeHref?: string;
  PracticeCount?: number;
  Sections: { Kind?: Kind; Title: string; Entries: { Label: string; Correct: number; Wrong: number; RetryHref: string; DetailHref?: string }[] | null }[];
  /** Word detail pages can offer AI memory aids. */
  MnemonicAvailable?: boolean;
  /** Mistakes the learner keeps making, most frequent first. */
  Recurring?: RecurringMistake[] | null;
  /** Cards out of the queue after too many missed days, the ones that come back first leading. */
  Resting?: RestingCard[] | null;
}

export interface RestingCard {
  Kind: Kind;
  Direction: string;
  Key: string;
  Label: string;
  Wrong: number;
  /** Learner-local day 'YYYY-MM-DD' the card comes back. */
  BackOn: string;
}

/** A kind of mistake that recurs: a reading slip, two particles mixed up, or one form missed again. */
export interface RecurringMistake {
  Pattern: 'small_tsu' | 'long_vowel' | 'voicing' | 'small_kana' | 'particle' | 'form';
  Kind: Kind;
  /** The particles ("は・が") or the form. */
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
  /** The learner may ask the AI for a memory aid: this is one of their weak cards. */
  MnemonicAllowed?: boolean;
  /** The memory aid the learner asked for earlier, if any. */
  Mnemonic?: WordMnemonic | null;
}

/** An AI-written memory aid for one word. */
export interface WordMnemonic {
  Tip: string;
  Examples: { Japanese: string; Reading: string; Meaning: string }[] | null;
}

export type LiveOutcome = 'correct' | 'correct_after_hint' | 'wrong' | 'revealed' | 'unclear';

/** How the learner did on one word the Live coach quizzed. */
export interface LiveReviewItem {
  Index: number;
  Text: string;
  Meaning: string;
  Outcome: LiveOutcome;
  ToMeaning: boolean;
  LearnerSaid: string;
  /** The outcome can be written to the schedule; `Correct` says as what. */
  Writes: boolean;
  Correct: boolean;
  Applied: boolean;
}

export interface LiveReview {
  SessionID: number;
  Applied: boolean;
  /** Too long after the conversation to write results. */
  Expired: boolean;
  Items: LiveReviewItem[];
  /** Learner lines with a more natural version, which may go into the mistakes notebook. */
  Corrections?: LiveCorrection[] | null;
  SaveCorrections?: boolean;
}

export interface LiveCorrection {
  Said: string;
  /** A more natural version of Said, in the language being learned. */
  Target: string;
  Meaning: string;
  Note: string;
}

/** The preferences page; Drills are the drills this server offers, whose progress it can reset. */
export interface PreferencesData {
  Drills: Kind[] | null;
}

export interface RolePlayData {
  Scenarios: string[];
  /** How many lines the learner may say in one scene. */
  MaxTurns: number;
  /** Textbooks a scene can keep to, at the lesson the learner reached; the first is the default. */
  Courses: RolePlayCourse[] | null;
  /** Whether a correction can be added to the sentence drill. */
  SaveCorrections: boolean;
  /** A scene to start at once, for a link from a lesson's dialogue or the weak words scene. */
  Start?: string;
  /** The words the weak words scene is built around; the scene is offered only when there are some. */
  WeakWords: { Key: string; Text: string }[] | null;
}

export interface RolePlayCourse {
  ID: number;
  Title: string;
  Lesson: number;
  LessonTitle: string;
  /** Whether the reached lesson has a dialogue to replay. */
  Dialogue: boolean;
}

export interface RolePlayHint {
  /** The line in the language being learned. */
  Text: string;
  Reading: string;
  Meaning: string;
  /** Text with each kanji's reading; null when the reading does not fit. */
  Furigana: Segment[] | null;
}

/** The role-play partner's next line, with notes on the learner's last one. */
export interface RolePlayTurn {
  Reply: string;
  Reading: string;
  Translation: string;
  /** Reply with each kanji's reading; null when the reading does not fit. */
  Furigana: Segment[] | null;
  Corrected: string;
  /** The meaning of Corrected, which a saved correction is drilled from. */
  CorrectedTranslation: string;
  Feedback: string;
  Hints: RolePlayHint[] | null;
  GoalMet: boolean;
  TurnsLeft: number;
  Ended: boolean;
  /** The target words the learner's last line used, in the weak words scene. */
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

/** The built-in N5 grammar points, with the learner's progress on each. */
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
  /** Data pack sentences; Tatoeba is the sentence's number there, zero for another source. */
  Examples: { JA: string; Meaning: string; Audio: string; Tatoeba: number }[] | null;
  /** The pack gave the point sentences to practise with. */
  Drillable: boolean;
  Learned: boolean;
  Started: boolean;
}

/** The on'yomi rules. One the learner has not met holds back To, Text and its kanji, so the first guess stays a guess. */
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
  /** The token may suggest cards. */
  CanSuggest: boolean;
}

export interface AgentAppData {
  ClientID: string;
  Name: string;
  Host: string;
  ConnectedAt: string;
  LastUsedAt: string;
  /** The learner let the app suggest cards. */
  CanSuggest: boolean;
}

export interface AgentsData {
  Tokens: AgentTokenData[] | null;
  NewToken: string;
  Error: string;
  Guest: boolean;
  /** The MCP address to add as a connector; empty while sign-in for apps is off. */
  ServerURL: string;
  Apps: AgentAppData[] | null;
  /** Assistants may be allowed to suggest cards. */
  Suggest: boolean;
}

export interface DeviceData {
  ID: string;
  /** Empty when the browser did not say what it is. */
  Name: string;
  CreatedAt: string;
  LastUsedAt: string;
  Current: boolean;
}

export interface DevicesData {
  Devices: DeviceData[] | null;
  /** A code just made for another device; empty otherwise. */
  NewCode: string;
  CanAdd: boolean;
  /** Provider that can be linked here, such as Google; empty when there is none. */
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
  /** The server's key for browser notifications; empty when it sends none. */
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
  /** Each lesson's cell on the textbook's map, in lesson order. */
  Map: LessonMapCell[] | null;
  /** Lessons whose State is done. */
  Done: number;
}

/** One lesson on a textbook's map; done follows the lesson milestone's rule. */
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
  /** Drilled from the textbook's own reading and meaning; the JLPT list lacks it. */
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
  /** Understood is true once the sentence drill counts the sentence learned. */
  Examples: { JA: string; ZH: string; Understood: boolean; Audio?: string }[] | null;
  /** The lesson's conversation in the book's order. */
  Dialogue: DialogueLine[] | null;
  CanDo: LessonCanDo;
  /** The lesson's grammar points, for textbooks the app has notes for. */
  Grammar?: GrammarNote[] | null;
  /** How many of the lesson's sentences the word-order drill can cut into chunks. */
  Orders?: number;
  /** The lesson's end-of-lesson check; absent when checks are off. */
  Check?: LessonCheck;
}

/** One line of a textbook lesson's dialogue. Audio is empty when the audio pack has no clip for it. */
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
  /** The lesson the link named; 0 opens the page on the current lesson. */
  OpenLesson: number;
  /** Whether the current lesson's dialogue can be replayed with the AI partner. */
  RolePlay: boolean;
  Lessons: CourseLesson[] | null;
  Imported: {
    Lessons: number[] | null;
    Partial: boolean;
    Entries: number;
    Matched: number;
    /** Words drilled from the textbook's own reading and meaning. */
    Own: number;
    /** The first of the Own words. */
    Unmatched: string[] | null;
    /** Words without a kana reading, which are not drilled. */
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
  /** Built-in N5 grammar points that have example sentences from the data pack. */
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
  /** Email addresses of the outside sign-ins linked to it. */
  Labels: string[] | null;
  Admin: boolean;
  /** The server's settings let it in, rather than an approved request. */
  Listed: boolean;
  Suspended: boolean;
  AI: boolean;
  Audio: boolean;
  Devices: number;
  LastUsedAt?: string;
}

export type AccessAction = 'approve' | 'decline' | 'suspend' | 'restore' | 'sign_out' | 'ai_on' | 'ai_off' | 'audio_on' | 'audio_off';

export const QUESTION_VIEWS = ['quiz', 'type_kana', 'vocab_quiz', 'type_vocab', 'verb_quiz', 'adjective_quiz', 'particle_quiz', 'cloze_quiz', 'sentence_quiz', 'grammar_quiz', 'order_quiz', 'counter_quiz', 'kanji_quiz', 'onyomi_quiz', 'lesson_word_quiz', 'choice_quiz'] as const;
export const RESULT_VIEWS = ['result', 'vocab_result', 'verb_result', 'adjective_result', 'particle_result', 'cloze_result', 'sentence_result', 'grammar_result', 'order_result', 'counter_result', 'kanji_result', 'onyomi_result', 'lesson_word_result', 'choice_result'] as const;
export type QuestionView = (typeof QUESTION_VIEWS)[number];
export type ResultView = (typeof RESULT_VIEWS)[number];

export type Envelope =
  | { view: 'bootstrap'; data: Bootstrap }
  | { view: 'home'; data: HomeData }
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

/** The drill a question belongs to: the one it names, else from the view names the server uses. */
export function kindOfQuestion(view: string, question: Question): Kind {
  if (question.Kind) return question.Kind;
  if (view.startsWith('lesson_word')) return 'lesson_word';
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
