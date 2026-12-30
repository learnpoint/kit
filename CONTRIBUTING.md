To install kit as a user, see the [readme](README.md#install). This file is for working on kit itself.


## Getting started

1. Install go (the version in `go.mod` or newer): https://go.dev/doc/install
2. Clone the repo and enter it:

       git clone https://github.com/learnpoint/kit.git
       cd kit

3. Check that everything builds and passes:

       go vet ./...
       go test ./...


## Running the dev version

Set up a `kid` command that builds your local source and runs it in the current folder. It takes the same arguments as `kit`, so you can use it anywhere you would use the released version:

    kid serve
    kid help

Replace `<path to repo>` below with the folder you cloned into.

windows (powershell): add this to your profile (`notepad $PROFILE`, create the file if it doesn't exist), then open a new terminal:

    function kid {
        go build -C <path to repo>
        if ($LASTEXITCODE -eq 0) { & <path to repo>\kit.exe @args }
    }

If powershell says running scripts is disabled, run `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` once.

macos and linux: add this to `~/.zshrc` or `~/.bashrc`, then open a new terminal:

    kid() { go build -C <path to repo> && <path to repo>/kit "$@"; }

Go caches builds, so when nothing has changed this takes a fraction of a second. The binary is written to the repo root (ignored by git), and `kid version` prints `dev`. Release builds get their version from the git tag.


## Before you commit

- Format the code: `gofmt -w .` (most editors do this on save).
- Run `go vet ./...` and `go test ./...`.


## Releasing

Find latest version:

    git fetch --tags
    git describe --tags --abbrev=0 --match "v*"

Push a version tag. The github workflow (`.github/workflows/release.yml`) will build and publish it.

    git tag v0.0.1
    git push origin v0.0.1

Tags containing a `-` (like `v0.0.1-test`) are published as pre-releases.

Avoid reusing a version tag that has been published, even after deleting the release. Release a new version instead. Sites can pin a version in `kit.json`, and kit caches each version it downloads without checking it again. If a tag is reused, some people keep the old binary while others get the new one, and the same site can build differently.

The release workflow first runs the CI checks on linux, windows and macos. If any of them fail, nothing is published, so there is no release to delete, only the tag (step 2 in [Deleting a release](#deleting-a-release)). Then fix the problem and tag again.


## Releasing the github pages workflow

Sites use `.github/workflows/github-pages.yml` to build and publish (see the [readme](README.md#publish-with-github-actions)). It has its own versions, separate from kit's: `github-pages-v1`, `github-pages-v2` and so on. Each site chooses a version in its own workflow file, so a new version changes nothing for a site until it switches.

To release a new version:

1. Push the change to `main`.
2. Test it on one site: replace the version in the site's workflow file with `main`. A pull request only tests the build, so merge it to test publishing too.
3. When it works, tag it with the next version:

       git tag github-pages-v2
       git push origin github-pages-v2

4. Update the version in the readme, and in the test site.

The tag must not start with `v`, because that would publish a kit release. Like kit's versions, a published tag is never reused.


## Deleting a release

Sites that pin the deleted version stop working for everyone who doesn't have it cached. Don't reuse the tag, see [Releasing](#releasing).

1. On github, open Releases, open the release and delete it.
2. Delete the tag on github and locally:

       git push origin --delete v0.0.1
       git tag -d v0.0.1
