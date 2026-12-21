import { formatMessage, type Locale } from './i18n.ts';
import type { Milestone } from './models.ts';

/** Says what a milestone was, in the interface language. */
export function milestoneLabel(m: Milestone, locale: Locale): string {
  switch (m.Kind) {
    case 'words':
      return formatMessage(locale, 'milestone.words', { count: m.Count ?? 0 });
    case 'level':
      return formatMessage(locale, 'milestone.level', { level: m.Level ?? '' });
    case 'lesson':
      return m.Volume
        ? formatMessage(locale, 'milestone.volumeLesson', { book: m.Book ?? '', volume: m.Volume, lesson: m.Lesson ?? 0 })
        : formatMessage(locale, 'milestone.lesson', { book: m.Book ?? '', lesson: m.Lesson ?? 0 });
  }
}
