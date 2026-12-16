# Mini App design system

The shared styles live in [style.css](src/lib/style.css). Start with the existing
classes when adding a screen. Keep page-specific layout in the Svelte component.

## Visual language

Use paper and ink for reading, indigo for the next action, matcha for success
and vermilion for errors. Pair status colors with text or a symbol. Both
`:root` and `:root.dark` define the palette. Telegram decides which one to use
inside the Mini App.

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
content with `lang="ja"` and leave space above kanji for ruby.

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
  drill badges as text.
- On Home, show today's plan and due reviews first. Keep shortcuts and the
  current track close to the plan. Reading is always available. Render each
  conversation entry only when the server enables it. Keep setup and account
  tools separate from practice.

## Verification

Run `task frontend` and `task frontend-acceptance`. Check both locales, both
themes and the 320px layout. Verify focus, wrapping, native audio controls and
safe areas on Telegram before release. The automated checks simulate Telegram.
