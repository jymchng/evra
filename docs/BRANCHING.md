# Branching, CI and release

## Branches

| Branch | Purpose | Protected |
| --- | --- | --- |
| `main` | Released code. Only receives merges from `dev`. | yes |
| `dev` | Integration branch. All work lands here first. | yes |
| `feat/<slug>`, `fix/<slug>`, `chore/<slug>` | Short-lived work branches, one per change or agent worktree. | no |

## Flow

```
feat/x ──┐
feat/y ──┼──▶ dev ──▶ main ──(tag vA.B.C)──▶ release workflow
feat/z ──┘
```

1. Each agent works in its own worktree on a `feat/*` branch and commits
   regularly (small, focused commits with a conventional prefix:
   `feat:`, `fix:`, `docs:`, `test:`, `chore:`).
2. When an agent finishes, it pushes its branch and reports. The orchestrator
   merges it into `dev` (squash or merge commit, review-first).
3. `dev` must be green: `go build ./...`, `go vet ./...`, `go test -race ./...`.
4. The orchestrator opens/merges `dev` → `main`. Full CI runs on `main`.
5. When CI on `main` passes, CI computes the next semantic version from the
   commits since the last tag and pushes `vA.B.C`.
6. The tag triggers the release workflow: cross-compiled binaries, checksums and
   a GitHub release.

## Versioning

Semantic versioning, derived automatically:

* `feat:` commits → minor bump.
* `fix:` / `perf:` commits → patch bump.
* `BREAKING CHANGE:` footer or `!` in the type → major bump.

Until the first stable release the project stays on `v0.x.y`, where any
`feat:` bumps the minor and everything else bumps the patch.

## CI

`.github/workflows/ci.yml` runs on pushes to `dev`/`main` and on pull requests:

* `gofmt -l` must be empty.
* `go vet ./...`.
* `go build ./...`.
* `go test -race -count=1 ./...`.
* `go test -tags e2e -count=1 ./test/e2e/...` (fake provider; no network).

`.github/workflows/release.yml` runs on `v*` tags:

* Builds linux/darwin/windows for amd64 and arm64.
* Emits `evra_<version>_<os>_<arch>.tar.gz` / `.zip` plus `checksums.txt`.
* Creates the GitHub release with generated notes.

## Local gate before pushing

```sh
make lint test e2e
```

## Agent orchestration notes

* Each implementation agent gets its own `git worktree` (see
  `EnterWorktree`) rooted at a `feat/*` branch. Agents commit to their own
  branch and never touch `dev` or `main`.
* The orchestrator is the only writer to `dev` and `main`.
* Run `make lint test e2e` before merging any branch into `dev`.
* After `dev` → `main` merges and CI is green, the tag job pushes `vA.B.C`;
  `release.yml` then publishes binaries.
