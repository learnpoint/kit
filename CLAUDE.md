# kit

kit is a CLI tool written in Go.


## Principles

- Style: Use idiomatic Go patterns whenever possible.
- Readability: The code should be simple, explicit, and easy to read. Avoid clever abstractions.
- Dependencies: Prefer the Go standard library. Only add a third-party dependency if really needed.


## Commands

- `kit serve`: launch a static web server for the current folder on localhost (`-p, --port`; an explicit port is used as given, otherwise 4444 falls back to the next free port up to 4453).
    - Live reload is always on: browsers refresh when any file in the served folder is added, changed or deleted. Dotfiles, editor temp files and `node_modules` folders are ignored (`node_modules` is still served, just not watched). `--no-reload` turns it off. The polling watcher lives in `internal/watch` (shared with dev).
    - Only visible tabs hold a reload stream (SSE): the script opens it while `document.visibilityState` is visible and closes it on `visibilitychange` to hidden, because browsers allow only 6 HTTP/1.1 connections per host. The Broadcaster keeps a version (server start time + a counter `Notify` increments). It is written into the injected script and sent as the first event of every stream. A page reloads on a reload event, or when a stream's version differs from its own. That covers changes missed while hidden and server restarts.
    - Don't write to stdout or stderr in response to a file change or a reload (including request logs for the reload stream). If output is redirected to a file inside the served folder, each write is itself a change, causing an endless reload loop.
    - Every 404 (missing file, folder without `index.html`, dotfile path) is answered with `<root>/404.html` as `text/html` with status 404, like GitHub Pages (`notFoundPage` intercepts the status the file handler writes). The file is read on every 404; live reload is injected into it too. Without a readable `404.html`, Go's plain text 404 stays. `/404.html` itself is a normal 200. 404s under `/.well-known/` (browser/tool probes) are answered the same way.
    - Request logging (same in serve and dev): by default only responses with status >= 400 are logged, and nothing under `/.well-known/` (browser/tool probes). `--verbose` (long form only) logs every request, `/.well-known/` included. The reload stream is never logged, with or without `--verbose` (`WithReload` routes it around `NewHandler`'s logger). Lines with status >= 400 are red, only when the output is a terminal and `NO_COLOR` is unset or empty; on Windows, only if virtual terminal processing can be enabled (`internal/color`).
    - Every response (dev too, reload stream included) sends `Server: kit/<version>`, the same string as `kit version`. It's set in `serve.Serve`, which is why serve and dev take the version.
    - Caching is disabled on purpose: responses send `Cache-Control: no-store`, and conditional request headers (`If-Modified-Since`, `If-None-Match`) are ignored. Browsers cache by URL, and `localhost:<port>` points at a different folder every time serve is restarted elsewhere, so a revalidated copy (a 304) can be a page from another folder.
- `kit copy owner/repo [folder]`: copies the files of a GitHub repo (default branch, no git history) into a folder, like a project template (`internal/repocopy`).
    - Input is only `owner/repo`; URLs, branches and subpaths are rejected. Without a folder, the current folder is used; a missing folder is created.
    - The target must be empty (hidden files count). Otherwise copy refuses and changes nothing.
    - Downloads `https://api.github.com/repos/owner/repo/tarball` once and extracts it while streaming (stdlib `archive/tar` + `os.Root`; no temp archive, no external tar). The archive's top-level folder is stripped.
    - Root-only excludes (LICENSE, README.md, .github, …) are the `excluded` list in `internal/repocopy/repocopy.go`.
    - Only regular files and directories are extracted; a path that would land outside the target aborts the copy. A 404 means the repo doesn't exist or is private.
    - On any failure (including Ctrl+C), everything written is removed, so the folder is left as it was.
- `kit build`: small static site generator, builds `./src` into `./docs` (`internal/build`). Existing sites must keep producing the same output.
    - No arguments or flags. Only `src/` is required; the top-level `src/_includes` and `src/_layouts` are optional and never copied.
    - Pages (`.html`, `.svg`, `.md`): flat frontmatter (no YAML library), markdown via goldmark (GFM, raw HTML allowed; `.md` becomes `.html`), `layout` with `{{ content }}`, `{{ name || default }}` variables, and include comments like `<!-- card.html, { src: "a.png" } -->`. Props are parsed, never evaluated. Other files are copied.
    - The regexes use JavaScript semantics for `.`, `\s` and `trim()` (`jstext.go`), because sites depend on them. The `<main>` regex uses a lookahead Go's regexp can't express, so it is hand-written (`mainTagContent`).
    - `build.Build` returns a `Result` (written count, deleted files, problems, duration) and prints nothing. `build.Print` prints it, so build and dev print the same lines. Its stderr lines are red, with the same rules as serve's request logs (`internal/color`, decided on stderr).
    - All or nothing: everything is rendered in memory first. Any problem (missing layout/include, layout without `{{ content }}`, invalid props, include cycle, bad frontmatter line, frontmatter without a closing `---`, output clash) is printed with its source file, nothing is written, exit 1.
    - Writes a file only when its content differs, so unchanged files keep their timestamps (dev's reload signal depends on this). No timestamp logic, no force flag.
    - Deletes files and folders in `docs/` without a source, except root `CNAME`, `.nojekyll` and `site_content.json`. Writes to `src/` only to copy a root `docs/CNAME` to a missing `src/CNAME` (exact name, never overwrites), printed as `Copied docs/CNAME to src/CNAME`; it happens with the other writes, so a failed build writes nothing. Creates `docs/.nojekyll`, and writes `docs/site_content.json` (`type Page`), formatted like JavaScript's `JSON.stringify(x, null, 4)`.
    - Golden tests: `internal/build/testdata/<case>/` holds `src/`, optionally `before/` (the existing `docs/`), and either the expected `docs/` plus `stdout.txt`, or `stderr.txt` for error cases. Optionally `src-after/` (the expected `src/` after the build); without it, `src/` must be unchanged. Run `go test ./internal/build -update` to regenerate, then review the diff.
- `kit dev`: builds `./src` into `./docs`, serves `./docs` with live reload, and rebuilds when `./src` changes (`internal/dev`). Built from build and serve.
    - Only `-p, --port` and `--verbose`, which work exactly like serve's. No `--no-reload` (that's what build + serve are for) and no arguments. `src/` is required (same error as build).
    - Serves `docs/` with serve's handler (no-store, hidden dotfiles, no listings) and serve's request logging.
    - Watches only `src/` with `internal/watch`. Rebuilds run inside the watcher's callback, so they never overlap. The watcher ignores dotfiles, editor temp files and `node_modules` folders, which build still copies, so a change to only such a file doesn't rebuild until something else changes.
    - Reloads browsers only when a build wrote or deleted at least one file. There is no watcher on `docs/`: build's counts are the signal (`build.Result`).
    - Build errors are printed, `docs/` stays as it was (build is all or nothing), nothing reloads. A failed first build still starts the server and watcher. After each build, it prints build's own lines (via `build.Print`).
- `kit version`: prints the version. In a folder with a `kit.json`, it prints `<version> (installed)` and then `<version> (from kit.json)`, without downloading anything. The install scripts read the first word of the first line. The version is set at build time with `-ldflags "-X main.version=vX.Y.Z"` (the `version` variable in `main.go`; release builds inject the git tag, `v` included). Without it, the output is `dev`.
- `kit help`: prints help documentation.
- `kit upgrade`: self-upgrades the cli from the latest GitHub release (`releases/latest` tag; refuses on `dev`; plain inequality, no semver). Downloads the archive for GOOS/GOARCH and `checksums.txt` for that exact tag, verifies the sha256, and swaps the executable via a temp file next to it. On windows the running exe is renamed to `kit.exe.old` first; a leftover `.old` is removed on the next upgrade run.


## Version pinning (kit.json)

- In a folder with a `kit.json` (`{ "version": "v0.1.2" }`), every command runs as that version (`internal/pin`). Only `version` and `upgrade`, and their aliases, always use the installed kit. `main.go` calls `pin.Run` before it looks up the command, so commands and flags this kit doesn't know are passed on.
- Only the current folder is checked, not its parents.
- `version` must be an exact release (`versionPattern`; pre-releases in lowercase). Unknown settings are ignored, because the site's version may be newer than the installed one. An invalid `kit.json` is an error for every command except `upgrade`; `version` prints the installed version first.
- Prints `Using kit <version> (from kit.json)` once, to stdout, also when it is the running version. The launched kit doesn't print it again.
- A development build (`dev`) ignores `kit.json` without reading it, and says so.
- Versions are cached in `os.UserCacheDir()/kit/<version>/kit_<goos>_<goarch>[.exe]`. They are downloaded with `upgrade.Release` (the same code as `kit upgrade`), verified, and renamed into place, so parallel downloads need no lock. On Windows an existing file is never replaced (`moveFile`), because another kit may be starting it. Cached files aren't verified again. Any failure is an error; another version is never used.
- On macOS and Linux, the other version replaces the process (`syscall.Exec`). On Windows it is a child process: both get Ctrl+C from the console, the parent ignores it and passes on the exit code.
- `KIT_LAUNCHED_VERSION` is set for the launched kit. A kit that sees it never launches another, and stops if its own version differs.
- Installed launchers start all later releases. Don't change the meaning of `version` in `kit.json`, the arguments or `KIT_LAUNCHED_VERSION`.
- `pin_test.go` runs real binaries with a pre-filled temporary cache.


## GitHub Pages workflow

- `.github/workflows/github-pages.yml` is a reusable workflow (`workflow_call` only) that sites call to build and publish, so they can gitignore `docs/`. PRs in the site's repo are built, pushes to its default branch are also published.
- `kit.json` is required, and there are no inputs: `src/` and `kit.json` alone decide the output. It downloads exactly that kit release and verifies the checksum. Its version pattern must match `versionPattern` in `internal/pin`.
- `docs/` is deleted before the build, so a committed `docs/` can't affect the result.
- Sites reference it by a tag, `github-pages-v<n>`. Every change gets a new tag; a published tag is never moved. These tags are separate from kit's versions and must not start with `v`, which triggers `release.yml`. When releasing one, update the version in README.md.


## Structure

- The `main` package lives at the repository root.
- Command implementations live in packages under `internal/`.


## Conventions

- Comments explain why, not what. Don't write comments that restate the code.
- Before considering a task done, run `go vet ./...` and `go test ./...`.
- Code must be `gofmt`-formatted.
- Return errors with context (`fmt.Errorf("...: %w", err)`); don't panic. User-facing errors go to stderr, followed by a non-zero exit code.
- Write tests for logic that can be tested without the network.
- LF line endings everywhere (see `.editorconfig` and `.gitattributes`).


## Workflow

- For anything beyond a small change, propose a plan before writing code.
- Keep changes small and focused. Don't refactor unrelated code.
- When changing a command or flag, update its help text, and check that README.md examples still work.
- Don't commit. Changes are reviewed and committed manually.
