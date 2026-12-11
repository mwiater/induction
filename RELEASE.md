# Induction feature development and release guide

This developer-facing guide describes the complete workflow for taking a feature
from a clean checkout through a tagged release. The example uses the fictional
branch `feature-example-01`; replace its name and version with the real values.

Run commands from the repository root. The normal flow is:

```text
development -> feature-example-01 -> development
development -> release/feature-example-01 -> main -> vX.Y.Z
```

`main` contains released code, `development` contains the next integrated
release, feature branches contain one feature, and release branches are short
lived stabilization branches. Never force-push shared branches or move a
published tag.

## 1. Confirm the starting state

Start from a clean, current `development` branch:

```bash
git fetch --prune --tags origin
git switch development
git pull --ff-only origin development
git status --short --branch
git branch -vv
git branch -r -vv
git tag --list --sort=-version:refname | head
git diff --check
go test ./...
go test -race ./...
go vet ./...
```

The working tree must be clean, `development` must track
`origin/development`, and all validation commands must pass. Resolve any
local work before continuing.

## 2. Create and publish the feature branch

Create the branch from the verified tip of `development`, then publish it:

```bash
git switch development
git pull --ff-only origin development
git switch -c feature-example-01
git push -u origin feature-example-01

git status --short --branch
git branch -vv
git rev-parse development
git rev-parse feature-example-01
```

The two `rev-parse` values should be identical immediately after creation.
The feature branch should show `[origin/feature-example-01]` in `git branch -vv`.

## 3. Develop and validate the feature

Implement the feature and its tests on `feature-example-01`. Before each
commit, inspect exactly what will be included:

```bash
git status --short
git diff --check
git diff
git diff --stat
```

Commit only intended files and push the branch:

```bash
git add <changed-files>
git diff --cached --check
git diff --cached --stat
git commit -m "feat: describe the example feature"
git push origin feature-example-01
```

Run the complete validation suite:

```bash
go test ./...
go test -race ./...
go vet ./...
git diff --check
git status --short --branch
git log --oneline --decorate development..feature-example-01
```

Do not request integration review until the branch is pushed, the working tree is
clean, and tests pass. Add or update automated tests before review.

## 4. Merge the feature into development

Open a pull request from `feature-example-01` into `development`. Include
the tests and validation results. Wait for required CI checks and approval,
then merge using the repository's protected-branch process.

After merging, verify the actual remote branch:

```bash
git fetch --prune origin
git switch development
git pull --ff-only origin development
git status --short --branch
git log --oneline --decorate -5 development
git diff --check
go test ./...
go test -race ./...
go vet ./...
git log --oneline --decorate origin/development
```

If the pull request was merged without squashing, this must succeed:

```bash
git merge-base --is-ancestor feature-example-01 origin/development
```

For a squash merge, use the resulting `origin/development` history and pull
request as the source of truth; the original feature tip need not be an
ancestor.

## 5. Create the release branch

Choose the next semantic version from the changes in `development`. This
example uses `v0.1.7`. Verify that it is unused, then branch from current
remote `development`:

```bash
NEXT_VERSION=v0.1.7

git fetch --prune --tags origin
git switch development
git pull --ff-only origin development
git status --short --branch
test -z "$(git tag --list "$NEXT_VERSION")"
if git ls-remote --exit-code --tags origin "refs/tags/$NEXT_VERSION*" >/dev/null 2>&1; then
  echo "ERROR: remote tag already exists: $NEXT_VERSION" >&2
  exit 1
fi

git switch -c release/feature-example-01
git push -u origin release/feature-example-01
git status --short --branch
git branch -vv
```

The release branch must start at the same commit as `origin/development` and
must not contain unrelated local changes.

## 6. Validate the release candidate with GoReleaser

GoReleaser builds and packages the release. The repository's
`.goreleaser.yaml` and `.github/workflows/release.yml` must be committed.
Validate the configuration and build a local snapshot without publishing:

```bash
goreleaser --version
goreleaser check
go test ./...
go test -race ./...
go vet ./...
goreleaser release --snapshot --clean --skip=publish
```

Inspect `dist/` and confirm the expected `induction` binary, archive, and
checksum files were produced. Snapshot output is local validation only; do not
commit it unless the project specifically requires it. Recheck the tree:

```bash
git status --short
git diff --check
git ls-files .goreleaser.yaml .github/workflows/release.yml
```

Fix any candidate issue on `release/feature-example-01`, commit, push, and
repeat all validation.

## 7. Promote the release candidate to main

Open a pull request from `release/feature-example-01` into `main`. Include
the release version, test results, GoReleaser snapshot result, and user-visible
changes. Wait for review and CI checks, then merge it.

Refresh references and verify that remote `main` contains the integrated
development history and release candidate:

```bash
git fetch --prune --tags origin
git switch main
git pull --ff-only origin main
git status --short --branch
git merge-base --is-ancestor origin/development origin/main
git merge-base --is-ancestor origin/release/feature-example-01 origin/main
git diff --check
go test ./...
go test -race ./...
go vet ./...
goreleaser check
```

Both ancestry checks must succeed. If the repository uses a squash merge, verify
the resulting remote history and release contents instead of relying on the
local release branch name.

## 8. Create and publish the release tag

Tag the exact commit now present on `origin/main`. Use an annotated tag and
check local and remote tag state first:

```bash
NEXT_VERSION=v0.1.7

git switch main
git pull --ff-only origin main
test -z "$(git tag --list "$NEXT_VERSION")"
if git ls-remote --exit-code --tags origin "refs/tags/$NEXT_VERSION*" >/dev/null 2>&1; then
  echo "ERROR: remote tag already exists: $NEXT_VERSION" >&2
  exit 1
fi
test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"

git tag -a "$NEXT_VERSION" -m "Release $NEXT_VERSION"
git show --stat --oneline "$NEXT_VERSION"
git push origin "$NEXT_VERSION"
```

The tag push triggers GitHub Actions. The workflow checks out the tag, runs
GoReleaser, and publishes archives and checksums. Monitor it and correct
failures in a new commit/version; never move or force-push a published tag.

Validate the tag locally and remotely:

```bash
git fetch --prune --tags origin
git rev-parse "$NEXT_VERSION^{commit}"
git rev-parse main
git rev-parse origin/main
git ls-remote origin "refs/tags/$NEXT_VERSION*"
test "$(git rev-parse "$NEXT_VERSION^{commit}")" = "$(git rev-parse origin/main)"
```

For an annotated tag, `git ls-remote` shows the tag object and peeled commit
(`^{}`). The peeled commit must equal `origin/main`.

## 9. Validate the post-release branch state

After the release workflow succeeds, refresh every reference and inspect the
branches, tag, and recent graph:

```bash
git fetch --prune --tags origin
git status --short --branch
git branch -vv
git branch -r -vv
git tag --list --sort=-version:refname | head
git log --graph --oneline --decorate --all -20
```

Expected state:

- `main` and `origin/main` point to the released commit.
- `v0.1.7` points to that commit and exists on the remote.
- `development` and `origin/development` are synchronized.
- `release/feature-example-01` is no longer needed after release.
- The working tree is clean and no branch is unexpectedly ahead or behind.

Run final verification from both long-lived branches:

```bash
git switch main
git pull --ff-only origin main
git status --short --branch
git diff --check
go test ./...
go vet ./...

git switch development
git pull --ff-only origin development
git status --short --branch
git diff --check
go test ./...
go test -race ./...
go vet ./...
```

Delete short-lived branches only after confirming their work is merged and the
release is recoverable from `main` and the tag. Deletion is optional and must
follow repository policy:

```bash
git branch -d feature-example-01
git branch -d release/feature-example-01
git push origin --delete feature-example-01
git push origin --delete release/feature-example-01
git fetch --prune origin
```

Never delete `main`, `development`, release tags, recovery branches, or
other long-lived branches as routine cleanup.

## 10. Publish the documentation

After the release succeeds, `main` and `development` are synchronized, and
short-lived release branches have been cleaned up, publish the documentation
before creating the next feature branch.

### 10.1 One-time documentation setup

Install `gomarkdoc` locally:

```bash
go install github.com/princjef/gomarkdoc/cmd/gomarkdoc@latest
```

Generate the first documentation build from `main`:

```bash
git switch main
mkdir -p /tmp/docs
gomarkdoc --output /tmp/docs/index.md ./...
```

If `gh-pages` does not exist, create and publish the orphan branch. The
`git rm -rf .` command is intentional here: it runs only on the new orphan
branch so that the branch contains documentation files rather than source
history.

```bash
git switch --orphan gh-pages
git rm -rf .
cp -r /tmp/docs/* .
git add index.md
git commit -m "Initial docs deployment"
git push -u origin gh-pages
```

Enable GitHub Pages once in the repository settings:

1. Open **Settings** → **Pages** on GitHub.
2. Under **Source**, select **Deploy from a branch**.
3. Select branch `gh-pages` and folder `/ (root)`.
4. Click **Save**.

The site will be available at:
`https://<username>.github.io/<repository-name>/`.

### 10.2 Update and publish documentation

For each release, generate documentation from the released `main` branch,
publish it to `gh-pages`, and return to `development`:

```bash
git switch main
git pull --ff-only origin main
mkdir -p /tmp/docs
gomarkdoc --output /tmp/docs/index.md ./...

git switch gh-pages
git pull --ff-only origin gh-pages
cp -r /tmp/docs/* .
git add index.md
git commit -m "Update documentation"
git push origin gh-pages

git switch development
git pull --ff-only origin development
```

Confirm that the documentation push succeeds and that the working tree is
clean before proceeding.

## 11. Confirm readiness for the next feature

The repository is ready for another feature only when the final checks pass and
the next branch is created from current `development`:

```bash
git fetch --prune --tags origin
git switch development
git pull --ff-only origin development
git status --short --branch
git rev-parse development
git rev-parse origin/development
git diff --check
go test ./...

git switch -c feature-next-example
git push -u origin feature-next-example
git status --short --branch
git branch -vv
```

The new branch is now based on synchronized, release-validated `development`;
the working tree is clean, and the process can begin again.
