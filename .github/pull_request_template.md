## What changes

<!-- What a learner or a contributor sees before and after this change. -->

## Checks

- [ ] `task fmt` leaves no changes
- [ ] `task` (go vet and the Go test suite) passes
- [ ] `task lint` passes
- [ ] `task frontend` and `task frontend-verify` pass, if `frontend/` changed
- [ ] `task integration` passes, or the parts of it that cover this change
- [ ] Generated files were rebuilt with `task frontend` or `task sqlc`, not edited by hand
- [ ] New interface strings are in both `en.json` and `zh-TW.json`
- [ ] Changed user documentation has its Chinese version updated, and `task site` passes
- [ ] Database changes are in a new migration file
- [ ] No new Go module or npm package, or it was agreed in an issue first
- [ ] No textbook text, exercises, question banks, commercial decks or audio, including in tests and fixtures
