# Releasing

Versions are tagged `vMAJOR.MINOR.PATCH`. Only a maintainer publishes a
release.

## What a release builds

Publishing a GitHub Release runs the **Build multi-platform container image**
workflow (`.github/workflows/release.yml`). It:

1. checks out the release tag, reads the Go version from `go.mod` and takes its
   newest patch release;
2. checks, tests and builds the frontend, and verifies the committed output;
3. cross-compiles `cmd/bot` for `linux/amd64` and `linux/arm64`;
4. starts the `amd64` image once and checks that it answers, makes a sign-in code
   and stops cleanly;
5. pushes `ghcr.io/omegaatt36/nihon-go-fsrs:<tag>`, and moves `latest` unless
   the release is marked as a pre-release.

Pushing a tag on its own builds nothing. A release created by another workflow
with `GITHUB_TOKEN` does not trigger the build either, so create releases by
hand or with a personal token. The workflow can also be run by hand with a
branch and a tag.

No Data Pack, audio or textbook content is ever part of a release.

## Checklist

1. `main` is green: the **Test** workflow runs vet, tests, lint, the frontend
   checks and the website build.
2. `task integration` passes on that commit, or the **Integration** workflow run by
   hand on `main`. Nothing else runs the browser checks and the race detector.
3. The latest **Open data pack** run passed, or run it by hand when the
   release touches pack loading or the pack builders.
4. Publish a GitHub Release with a new tag on `main` and notes on what changed
   for learners and for people who run a server, including new or renamed
   settings.
5. Check that the image for the tag appears in the package registry.

People who run a server upgrade as
[Self-hosting](self-hosting.md#upgrading) describes. Database migrations run
when the new version starts, and an older version does not undo them.
