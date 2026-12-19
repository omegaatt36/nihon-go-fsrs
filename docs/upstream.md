# Upstream extraction plan

The goal is to let a second study app reuse the server and supply its own
drills and content. The first test case is an English course for Mandarin
speakers. The Japanese app remains the reference implementation.

## Existing boundary

[Architecture](architecture.md#toward-a-reusable-core) describes the current
packages and the parts that depend on Japanese.

`core/learning` already owns the FSRS memory model. It depends only on
the standard library and `go-fsrs`. A card takes a rating and a time to
calculate its next state. The package also calculates recall probability
and retention bands.

`study.Progress` keeps the learner, item key, drill kind and direction, and
converts drill answers and shadowing ratings to FSRS ratings.
The practice scheduler selects the next item and applies daily limits.

The shared core grows under `core/` in this repository, as GPUI grew inside
the Zed repository. Its packages are public and may import only the standard
library, `go-fsrs` and each other; `core/doc_test.go` enforces this. A package
moves there once nothing in it depends on Japanese or on this app. So far
these are `core/learning` (FSRS cards), `core/study` (progress, answer
history, the daily plan and the progress store interface), `core/mcp` (the
MCP server), `core/otp` (sign-in codes) and `core/coordinator` (server
lifecycle).

## Order of work

Keep each change small enough to review separately. Preserve stored progress,
course files and public API fields throughout the work.

1. **Translated text.** Use `Target` and `Meaning` for sentences, corrections,
   suggestions and dialogue lines. Map the existing `ja` and `zh` fields at
   the file and storage boundaries. Keep each sentence's original progress key.
2. **Drill selection.** Share the conversion from a drill's item pool to keys.
   Keep the original pool order and return the first matching index.
3. **Drill registry and content.** Let each drill supply its kind, directions,
   question generator, answer check and labels. Start with sentence and cloze
   drills. Keep Japanese word splitting in the word-order drill. Let the kana
   drill specify its teaching order. Give each drill access to its own content
   so the scheduler only needs item keys.
4. **Course import.** Separate validation of the series, volumes, lessons,
   examples and dialogues from validation of readings and conjugation forms.
   Keep the Japanese JSON, CSV and TSV formats compatible.
5. **Language settings.** Supply the target language, supported learner
   languages, reading format, speech voice and prompt language at startup.
   A course for English learners could use IPA where Japanese uses furigana.
   The prompt language is the set of AI instructions the study language
   supplies for each learner language.
6. **Web interface.** Share the home page, daily plan, statistics, mistakes
   notebook, courses, assistant access and account settings. Keep drill views
   and reading aids specific to each language.
7. **Second-language test.** Use original English examples in tests. Import
   a lesson, answer a question, save a correction and review it when due.
   Check that the same scheduling and storage code works for both languages.
8. **Separate module.** Move the shared packages to their own repository
   only after the second-language test works without changes to those packages.

The [English prototype](english-prototype.md) (`cmd/english-web`) runs the
second language as an app, not only a test. It offers the sentence drill alone
through `webapp.Params.Drills`. Its list of what is missing is the work left
before step 8.

## Constraints

Keep the server self-hosted and free of analytics. Use the standard library
where possible. Keep private course files and audio outside the repository.
Use synthetic test data and check the licences of any distributed content.
