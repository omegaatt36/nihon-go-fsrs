# Course Editor (Wails v3.2 + FluidUI Preview)

Experimental desktop course authoring and inspection tool for `nihon-go-fsrs`.
It lives in its own nested Go module (`tools/course-editor/go.mod`) so Wails and
GPU dependencies never enter the root `nihon-go-fsrs` module, and can later be
extracted cleanly into a standalone repository.

It reuses the root module's public packages directly via a local `replace`:

- `core/course`: course parsing (`Parse`), textbook grammar rule files
  (`ParseGrammarFile`, `NewGrammarPoint`, `NormalizeBookTitle`).
- `jpcourse`: `LessonRules`, `VerbForms`, `AdjForms`, `IsPureKana`,
  `FileOrderWords`, `InspectOrderChunks`, `OwnWord` and `SplitReading`, and
  `VocabIndex` for the same word matching as the importer.

## Run Against Your Course Repository or Files

Folder mode (auto-pairs `courses/` and `grammar/` by normalized book title, then
by filename stem, and lets you switch books in the sidebar):

```sh
cd tools/course-editor
go run . --dir=/home/raiven/dev/nihon-go-fsrs-course
```

Single-file mode:

```sh
cd tools/course-editor
go run . \
  --course=/home/raiven/dev/nihon-go-fsrs-course/courses/book1.json \
  --grammar=/home/raiven/dev/nihon-go-fsrs-course/grammar/book1.json
```

Optional integrations:

- `--data-dir=/path/to/open-pack`: loads `words.json` read-only and marks each
  word as `[PACK <level>]` (shared progress/audio) or `[OWN]`.
- `--voicevox=http://127.0.0.1:50121 --speaker=10005`: enables live audio
  preview buttons on the Words, Examples and Dialogue tabs via local VOICEVOX
  Nemo (`pw-play`, `paplay`, `aplay`, `ffplay` or `afplay`).
- `Ctrl+S` (or `Cmd+S` on macOS): saves modified course and/or grammar files.
  Switching books, opening another file, closing the window or quitting offers to
  keep unsaved changes as a draft or discard them.
- `Ctrl+Z` and `Ctrl+Shift+Z` or `Ctrl+Y` (`Cmd` on macOS), or **Undo** and
  **Redo**: step through the last 100 changes to the open book. Typing in one
  field counts as one change. Opening another book or grammar file starts over.

Unsaved changes are written to a private draft about two seconds after an edit,
so a crash loses little. Opening the book again brings them back, and **Undo**
returns to the file. Saving or discarding deletes the draft. Drafts never go next
to your course files. They are in `~/.local/state/nihon-go-course-editor/drafts`
on Linux (or under `XDG_STATE_HOME`), `~/Library/Application Support` on macOS and
`%AppData%` on Windows.

CSV, TSV, single lessons and lesson arrays open as imports. Save prompts for
a different whole-book JSON file. Existing file permissions are preserved.
A file that another program changed after you opened it is replaced only after
you confirm.
New files are private (0600 on Unix). A save is refused when the importer or the
data pack loader would reject the file, so finish a new grammar point before
saving. Edits made during a save stay marked
as unsaved. Finish saving before opening or switching books.

A grammar file belongs to the book it names; a file name only pairs a course with
a grammar file no other book names. The folder is scanned again after each save.
Opening another course opens its own grammar with it.

Grammar points follow their lesson when its number changes and are deleted with
it. A point whose lesson does not exist is listed under every lesson, and
**Move Here** gives it to the open one.

Folder mode lists readable books even when another file fails. The folder
check exits nonzero for unreadable or malformed inputs and for a second grammar
file of one book, which the editor would not open. It validates grammar keys
across all grammar files, including unpaired files.

Run the same checks as CI from this module without installing a desktop stack:

```sh
go vet -tags purego ./...
go test -race -tags purego -count=1 ./...
```

The `purego` tag selects Wails' Go-only backend, so the window code compiles
without the GTK and WebKitGTK headers.

Headless validation smoke test (no GUI window):

```sh
cd tools/course-editor
go run . --check --dir=/home/raiven/dev/nihon-go-fsrs-course
go run . --check --dir=/home/raiven/dev/nihon-go-fsrs-course --data-dir=/path/to/open-pack
```

Without `--dir`, `--course` or `--grammar`, the editor opens an original
synthetic sample workspace held only in memory.

### Font Flags

On Linux, FluidUI enables `SystemFonts: true` by default on top of Inter. To
keep mixed ASCII, Japanese kanji/kana and Traditional Chinese metrics aligned,
this preview automatically probes static/VF CJK fonts in order unless disabled:

1. `--font=/path/to/font.otf` (explicit override)
2. `/usr/share/fonts/truetype/SourceHanSansTW-Regular.otf`
3. `/usr/share/fonts/truetype/NotoSansCJKtc-VF.otf`
4. `/usr/share/fonts/truetype/SourceHanSansTW-Light.otf`
5. `/usr/share/fonts/truetype/wqy-zenhei.ttc`

Pass `--system-font` to compare against FluidUI's default Inter + system
font fallback path. Pass `--theme=light` or `--theme=dark` for the initial
Flexoki appearance. The editor uses the same light and dark colors as the web app.

## Words

The words tab is a table you fill in from the keyboard. Type in the last row to
add a word, which starts with the part of speech of the word above it.

| Key | Goes to |
| --- | --- |
| `Tab`, `Shift+Tab` | the next or previous cell |
| `Enter` | the first cell of the next row |
| `Up`, `Down` | the same column of the row above or below |

While an input method is composing, these keys stay with it. The panel on the
right shows the questions the app asks about the word, in the words of the Data
Pack when it matches one. Below it, press a problem to go to its cell.

## Linux / Wayland / fcitx5 IME Testing Checklist

Verified working on openSUSE Tumbleweed (KDE Wayland, GTK 4.24.2, AMD Radeon
RX 6650 XT OpenGL) with **fcitx5 新酷音** and **fcitx5 Anthy**. When checking
other environments, use the **IME 測試 / 總覽** tab to verify:

1. **Preedit & underline**: composing text renders inline before commit.
2. **Candidate window anchor**: popup tracks the caret in single-line `Input`
   and multi-line `Textarea`.
3. **Commit vs. action keys**: `Enter` commits without triggering unintended
   actions.
4. **Backspace / arrows / Escape**: mid-composition edits and cancellation keep
   focus intact.
5. **Mixed CJK + ASCII + regex**: glyphs render without tofu and selection
   aligns cleanly.
6. **Copy / paste**: multi-line Japanese/Traditional Chinese JSON preserves all
   characters and newlines.

## Extracting to a Standalone Repo Later

When ready to split out:

1. Move `tools/course-editor/` into its own repository.
2. Replace `replace github.com/omegaatt36/nihon-go-fsrs => ../..` in `go.mod`
   with a pinned module version of `github.com/omegaatt36/nihon-go-fsrs`.
