# Website

The website at <https://omegaatt36.github.io/nihon-go-fsrs/>, in English and
[Traditional Chinese](https://omegaatt36.github.io/nihon-go-fsrs/zh-TW/), has an
introduction page, a round of a drill to try without installing anything, and the
user documentation. It is built from `site/` and `docs/`
with no packages.

| File | What it holds |
|---|---|
| `docs/*.md`, `docs/zh-TW/*.md` | The text of the documentation. [Translation](translation.md#documentation) says how the two languages stay in step. |
| `site/page.html` | The introduction page, shared by both languages |
| `site/trial.html`, `trial.js` | The round to try, at `/try/` |
| `site/trial.json` | Its rules, kanji and options, written by `task site-trial` from the app's on'yomi drill. A Go test fails when it is behind. |
| `site/docs.html`, `side.html` | The frame of a documentation page and its menu |
| `site/head.html`, `header.html`, `footer.html` | What every page shares |
| `site/locales/*.json` | Every string, one file per language. Values may hold inline HTML. |
| `site/style.css` | Layout and animations, in the app's [Flexoki](https://stephango.com/flexoki) palette |
| `site/motion.js` | The forgetting curve, scroll-in animations and the Copy buttons |
| `site/search.html`, `search.js` | The search box of the documentation. The build writes every section to `docs/search.json` for each language, and the browser searches it. |
| `scripts/markdown.mjs` | Turns the Markdown these documents use into HTML |
| `docs/screenshots/` | The real app screens from `task screenshots`: English ones shared with the README, Traditional Chinese ones in `zh-TW/` |

```sh
task site              # build into tmp/site; fails on a missing string, a broken link or
                       # a Chinese section that is behind the English
task site-trial        # rewrite site/trial.json after the on'yomi rules or kanji change
task site-acceptance   # open it in headless Chrome and save screenshots
python3 -m http.server --directory tmp/site 8000
```

- The page must stay true for the latest release. Update it in the pull
  request that changes what it describes.
- The review days on the curve come from `core/learning`: a card answered right
  every time with the default FSRS-6 weights. They are listed in
  `scripts/build-site.mjs`; recompute them if go-fsrs changes its defaults.
- Every animation starts from the finished page. With reduced motion, or with
  scripts off, everything is visible and nothing moves.
- The page loads nothing from another host, and the build fails if it would.
- The round to try runs in the page alone: it keeps no answers and sends none.
- Example sentences are written for the page. Textbook text, other people's
  decks and audio do not belong here, in screenshots either.

## Documentation pages

`scripts/doc-translations.mjs` lists the pages the website shows, grouped by who
reads them, in the order of the menu. To add one, add its name there and in
[the index](README.md), its Chinese version in `docs/zh-TW/` and its one-line
summary as `docs.<name>` in `site/locales/`.

- Links stay ordinary Markdown links that work on GitHub. The build turns a link to
  another page into one on the website, publishes the JSON Schema, and sends the
  rest to GitHub.
- Only the Markdown these pages need is supported: headings, paragraphs, flat
  lists, tables, fenced code, links, code, bold, italics and pictures. The build
  fails on anything else instead of showing it wrongly.
- A picture is `![what it shows](screenshots/name.png)` in a paragraph of its own, and
  comes from `docs/screenshots/`. `task screenshots` takes the `first-day-*` and `tour-*`
  ones, cut to the part the text is about. The numbered dots on the `tour-*` ones are
  drawn by the script and explained by the numbered list under the picture. Copy
  both languages when the app changes. `ask` and `ask-dark` are the phone at the top
  of the introduction page, asking for the word on its forgetting curve.
- The pages follow `main`, so they can describe a change before it is released. With
  `RELEASE=v0.1.18` the build shows that version and says so; without it, as in
  `task site`, it shows none.

## Publishing

The **Deploy website** workflow (`.github/workflows/pages.yml`) publishes on
every push to `main` that changes `site/` or `docs/`, after the image of a new release
is built, so that the pages show its version, and can be run by hand. It needs
**Settings > Pages > Source** set to **GitHub Actions** once.
