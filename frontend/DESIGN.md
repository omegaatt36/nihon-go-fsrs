# Mini App design system

The shared styles live in [style.css](src/lib/style.css). Start with the existing
classes when adding a screen. Keep page-specific layout in the Svelte component.

## Visual language

The palette is [Flexoki](https://stephango.com/flexoki), light and dark. Use
paper and ink for reading, blue for the next action, green for success and red
for errors. Pair status colors with text or a symbol. Both `:root` and
`:root.dark` define the palette. Telegram decides which one to use inside the
Mini App.

Take a new color from Flexoki's published values rather than mixing one. Keep
text at 4.5:1 against the surface behind it: pick a darker shade in light mode
or a lighter one in dark mode when the usual accent falls short. The six
`--band-*` colors run from red to blue, so neighboring stages differ in hue
for color-blind readers too.

The [course editor](../tools/course-editor/README.md) takes its colors from the same
file. After changing one, run `go generate` in `tools/course-editor`; a test there
fails until you do.

| Purpose | CSS |
| --- | --- |
| Page, card and inset backgrounds | `--bg`, `--surface`, `--surface-2` |
| Main and supporting text | `--ink`, `--ink-2` |
| Card and divider lines | `--line` |
| Field, answer option and drop-zone borders (3:1 against surfaces) | `--line-strong` |
| Action and selection | `--accent` with `--accent-ink`, or `--accent-soft` with `--accent` |
| Caption, label, body and section heading | `--text-caption` (13px), `--text-label` (15px), `--text-body` (16px), `--text-heading` (18px) |
| Page title, prompt and large word | `--text-title` (20px), `--text-display` (24px), `--text-jumbo` (28px) |
| Big counts and single glyphs | `--text-numeral` (40px), `--text-glyph` (64px) |
| Inline gap through section gap | `--space-1` (4px), `--space-2` (8px), `--space-3` (12px), `--space-4` (16px), `--space-5` (20px), `--space-6` (24px), `--space-8` (32px) |
| Small, control, card and pill corners | `--radius-sm`, `--radius-control`, `--radius`, `--radius-pill` |
| Minimum touch dimension | `--target` (at least 44 CSS pixels) |

Keep form text at 1rem or larger to avoid focus zoom on iOS. Keep all
other text at `--text-caption` or larger, and pick a size from the scale
rather than a new rem value. Prompts may scale with `clamp()`, and ruby and
part-of-speech tags stay relative to their text in `em`. Mark Japanese
content with `lang="ja"`; shared views mark text in the language being
learned with `lang={app.targetLang}`. Japanese text that directly holds ruby gets at least
`--text-title` and a 2.2 line height from the shared rule, so furigana stays at
10px or more and lines stay evenly spaced; a view that sets its own size or
line height, like the reading passage, must leave the same room above kanji.
Use rem or em, not px, for text and for boxes that hold text, so a larger
browser or system text size grows the layout with it. Check screens at 200%
text: a row that puts a count or chevron beside a label lets the label take
the full width and moves the rest below it.

## Components

- Use `.btn.primary` for the next action, `.btn` for alternatives and
  `.btn.ghost` for low-emphasis navigation. Use `.btn.danger` for ending a call
  or stopping a recording. Keep a visible keyboard focus ring.
- Show a selected toggle, segment, chip or option with `--accent-soft`, an
  `--accent` border and `--accent` text: `.btn.on`, `.seg > label.on`,
  `.opt.on` or `aria-pressed="true"` on a chip or track button. Keep solid
  `--accent` for the next action.
- Use `.card` for one task and `.grouped-list` for related rows. Its direct
  children get separators. Label each group with a `.section-title` heading.
- Use [Icon.svelte](src/lib/components/Icon.svelte) for decorative line icons.
  Draw on a 24-unit grid using the shared stroke. Place text beside the icon
  or supply a translated accessible name on the parent button. Keep Japanese
  drill badges as text. Keep emoji, arrows and other symbols out of
  translation strings: put the icon in the component, so every language shows
  the same one and translators only see words. `--icon-size` sets its size.
- On Home, show today's plan and due reviews first. Keep shortcuts and the
  current track close to the plan. Reading is always available. Render each
  conversation entry only when the server enables it. Keep setup and account
  tools separate from practice.

## Verification

Run `task frontend` and `task frontend-acceptance`. Check both locales, both
themes and the 320px layout. Verify focus, wrapping, native audio controls and
safe areas on Telegram before release. The automated checks simulate Telegram.
