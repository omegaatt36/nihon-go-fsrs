# Website

The introduction page at <https://omegaatt36.github.io/nihon-go-fsrs/>, in
English and [Traditional Chinese](https://omegaatt36.github.io/nihon-go-fsrs/zh-TW/),
is built from `site/` with no packages.

| File | What it holds |
|---|---|
| `site/page.html` | The one template both languages share |
| `site/locales/*.json` | Every string, one file per language. Values may hold inline HTML. |
| `site/style.css` | Layout and animations, in the app's palette |
| `site/motion.js` | The forgetting curve, scroll-in animations and the Copy button |
| `docs/screenshots/` | The real app screens from `task screenshots`: English ones shared with the README, Traditional Chinese ones in `zh-TW/` |

```sh
task site              # build into tmp/site; fails on a missing string or broken link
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
- Example sentences are written for the page. Textbook text, other people's
  decks and audio do not belong here, in screenshots either.

## Publishing

The **Deploy website** workflow (`.github/workflows/pages.yml`) publishes on
every push to `main` that changes the page, and can be run by hand. It needs
**Settings > Pages > Source** set to **GitHub Actions** once.
