# c7search

![c7search: Context7 library docs from the command line, as one static binary](docs/img/social-preview.png)

An **independent third-party Go CLI client** for the public
[Context7](https://context7.com) documentation HTTP API. It gives the same
two operations as Upstash's official MCP server
([upstash/context7](https://github.com/upstash/context7)):
`resolve-library-id` and `get-library-docs`. It also gives two more
operations from the public API: a documentation search that needs no
library ID (`search`), and a read of one web page narrowed to a question
(`fetch`). It is a single static binary, not an MCP transport.

Use it where a new MCP server needs an approval but a signed CLI does not.
**This is not a replacement for, nor a fork of, Upstash's MCP server.** It is
a different transport for the same public API. If your client supports MCP,
use the upstream [`@upstash/context7-mcp`](https://github.com/upstash/context7).

## Why a CLI

- Locked-down enterprise: an MCP allow-list blocks new servers, but a CLI
  binary is permitted.
- Mixed OS team: Windows users get a `.exe`. macOS and Linux users get a
  static binary. You do not need Python, Node or a container runtime.
- Pipe-friendly: status goes to stderr and the payload to stdout. ANSI colour
  appears only on a TTY. It works with `glow`, `jq` and `less`.

## Install

Use Homebrew or `go install`. Both give a binary that macOS runs without a
warning.

| You have | Run | Extra step on macOS |
|---|---|---|
| Homebrew (macOS or Linux) | `brew install --cask kevin-burns/tap/c7search` | None. The binary is signed and notarised. |
| Go ≥ 1.27.5 | `go install github.com/kevin-burns/c7search@latest` | None. Go builds the binary on your machine. |
| No Homebrew and no Go | Download a release archive (see [From a release archive](#from-a-release-archive)) | None from v0.2.1. Older releases need one command. |

Check the install:

```bash
which c7search        # prints the path of the binary
c7search version      # prints the version, commit and build date
```

### Homebrew

```bash
brew install --cask kevin-burns/tap/c7search
c7search version
```

To update:

```bash
brew upgrade --cask c7search
```

### Go

Requires Go ≥ 1.27.5.

```bash
go install github.com/kevin-burns/c7search@latest
```

Go puts the binary in `$(go env GOBIN)`. If `GOBIN` is empty, Go uses
`$(go env GOPATH)/bin`, usually `~/go/bin`. If that directory is not on your
`PATH`, add it:

```bash
echo 'export PATH="$(go env GOPATH)/bin:$PATH"' >> ~/.zshrc
source ~/.zshrc
c7search version
```

The binary is built on your machine. It never gets the
`com.apple.quarantine` extended attribute, so macOS does not check it.

**Do not install with both Homebrew and Go.** Your shell runs the first
`c7search` it finds on `PATH`, which can be an old copy. To see every copy:

```bash
which -a c7search
```

Remove the copies you do not use.

#### Troubleshooting: `c7search: command not found` after `go install`

The usual cause on macOS: the install worked, but the Go binary directory is
not on your `PATH`. Do these checks:

```bash
# 1. Where does Go put binaries?
go env GOBIN GOPATH
# If GOBIN is set, the binary is in $GOBIN.
# If GOBIN is empty, the binary is in $(go env GOPATH)/bin, usually ~/go/bin.

# 2. Is the binary there?
ls -l "$(go env GOPATH)/bin/c7search"

# 3. Is that directory on your PATH?
echo "$PATH" | tr ':' '\n' | grep -E '(/go/bin|GOBIN)'
# No output means the directory is not on your PATH. Add it as shown above.
```

If the binary is not there, the install failed without a message. Run it again
with `-v`:

```bash
go install -v github.com/kevin-burns/c7search@latest 2>&1 | tail -20
```

Two common causes:

- **A corporate proxy blocks `proxy.golang.org`.** Run
  `GOPROXY=direct go install github.com/kevin-burns/c7search@latest`. This
  bypasses the module proxy and is slower.
- **`root` owns `~/go`** after an earlier `sudo go install`. Run
  `sudo chown -R "$USER" ~/go`.

### From a release archive

Use this method if you have neither Homebrew nor Go, or if you want the exact
file from a tagged release.

1. Download the archive for your platform and `checksums.txt` from the
   [Releases page](https://github.com/kevin-burns/c7search/releases).
2. Check the SHA256 sums, then extract the binary and move it onto your `PATH`:

   ```bash
   shasum -a 256 -c checksums.txt --ignore-missing
   tar -xzf c7search-darwin-arm64.tar.gz       # use the archive for your platform
   mv c7search ~/.local/bin/                    # or another directory, see the table below
   chmod +x ~/.local/bin/c7search
   c7search version
   ```

Each archive holds `c7search`, `LICENSE`, `README.md` and `SECURITY.md`.
Windows releases are `.zip` files.

| Location | Scope | sudo | Notes |
|---|---|---|---|
| `~/.local/bin` | this user | no | XDG-style, lowest friction. Add it to `PATH` if it is not there. |
| `~/bin` | this user | no | The classic per-user directory. |
| `/usr/local/bin` | all users | **yes** | Shared with other CLI tools. |

#### macOS: signed and notarised from v0.2.1

From v0.2.1, the macOS release binaries are signed with a Developer ID
certificate and notarised by Apple. macOS runs them without a warning, also
when a browser downloaded them. The archive holds a bare binary, which cannot
carry a stapled notarisation ticket. So on the first run, macOS checks the
notarisation online.

To check the signature and the notarisation yourself:

```bash
codesign -dv --verbose=2 ~/.local/bin/c7search 2>&1 | grep Authority
# first line: Authority=Developer ID Application: Kevin Burns (...)

spctl -a -vv -t install ~/.local/bin/c7search
# expected: accepted, source=Notarized Developer ID
```

Do not use `spctl -t execute` for this check. It rejects a bare binary
with "does not seem to be an app", also a notarised one.

**Do not run `codesign --force --sign -` on v0.2.1 or later.** That command
replaces Apple's Developer ID signature with an ad-hoc signature.

#### macOS: releases before v0.2.1

v0.2.0 and earlier are not notarised. Browsers set the `com.apple.quarantine`
extended attribute on a downloaded file. (`curl` does not.) With that
attribute set, macOS does not run the binary and shows:
*"c7search" cannot be opened because the developer cannot be verified.*

To fix it, remove the attribute:

```bash
xattr -d com.apple.quarantine ~/.local/bin/c7search
c7search version
```

For a binary in `/usr/local/bin`, use `sudo`:

```bash
sudo xattr -d com.apple.quarantine /usr/local/bin/c7search
```

If `xattr -d` reports *No such xattr*, the file has no quarantine attribute.
Run `c7search version` directly.

To list the extended attributes:

```bash
xattr -l ~/.local/bin/c7search
# after the fix: no output
```

> **Why this works:** removing `com.apple.quarantine` skips the first-launch
> Gatekeeper check for that one file. Do this only for a binary whose SHA256
> sum you checked.

#### Windows: clear the SmartScreen mark

Browsers such as Edge and Chrome add a Mark-of-the-Web zone identifier to a
downloaded `.exe`. SmartScreen shows a prompt the first time you run it. The
Windows binary is not signed.

**GUI:** right-click `c7search.exe`, select **Properties**, tick **Unblock**,
then select **OK**.

**PowerShell:**

```powershell
Unblock-File -Path .\c7search.exe
.\c7search.exe version
```

**Linux:** there is no quarantine system. Run `chmod +x`, then run the binary.

## API key

`c7search` works without a key against the public Context7 API. Calls
without a key are rate-limited (~200 requests per window per IP). Set an API
key to lift that limit.

### Get a key

Sign in at <https://context7.com> and copy your key from the dashboard. Keys
start with `ctx7sk-`. The redactor uses that prefix for safer display.

### Give the key to c7search

There are three ways. The first one found wins:

| Precedence | Method | When to use |
|---|---|---|
| 1. highest | `--api-key ctx7sk-...` flag | one-off override, or a CI job with a per-run key |
| 2. | `CONTEXT7_API_KEY` environment variable | normal daily use |
| 3. lowest | none | anonymous tier, for trivia and casual lookups |

```bash
# 1. one command only (overrides the environment variable)
c7search --api-key ctx7sk-XXXX auth status

# 2. the current shell session only
export CONTEXT7_API_KEY=ctx7sk-XXXX
c7search auth status

# 3. every new session: add it to ~/.zshrc (or ~/.bashrc)
echo 'export CONTEXT7_API_KEY=ctx7sk-XXXX' >> ~/.zshrc
source ~/.zshrc
```

If your shell rc file is in a public dotfiles repository, do not put the key
in it. Read the key from a file that git ignores:

```bash
# in ~/.zshrc (committed)
[ -f ~/.zshrc.local ] && source ~/.zshrc.local

# in ~/.zshrc.local (ignored by git)
export CONTEXT7_API_KEY=ctx7sk-XXXX
```

### Check the key

```bash
$ c7search auth status
key:    ctx7sk...XXXX
source: $CONTEXT7_API_KEY
status: ok
usage:  412 of 1000 requests this month (free plan, resets 2026-11-01)
```

The `key` line shows only `prefix...last4`. If you see `status: invalid key`,
the API returned 401 and the exit code is `3`.

The `usage` line comes from the Context7 `/api/v2/usage` endpoint. This
call does not count as a request. The endpoint needs a key, so without a
key the line is `usage:  needs an API key`. If the usage call fails, the
line says `unavailable` and the exit code does not change.

### Check that the key does not leak

`--debug` writes a structured request log to stderr. A `redactHandler`
removes bearer tokens and credentials in URLs before it writes each line:

```bash
c7search --debug resolve fastmcp 2>&1 | grep -i bearer  # → no output
```

If this command prints anything that contains your key, **report it as a
security bug**. See [SECURITY.md](SECURITY.md).
`TestRedactHandler_ScrubsBearerAndCreds` covers the redactor, so a regression
fails CI before it ships.

### The cache and the API key

The on-disk cache keys every entry on `sha256(key)[:8]`, or on `anon` when no
key is set. Example: an agent runs without a key, then sets a key and runs
the same query again. The second query calls the API again. It does not get
the cached anonymous result. The key itself is never written to disk.

With `--base-url` or `CONTEXT7_BASE_URL`, the cache also keys every entry
on the base URL. Answers from a self-hosted server and from
`https://context7.com` never share an entry.

## Commands

```text
c7search resolve next.js                                        # library name
c7search resolve fastmcp tool registration                      # name, then a question
c7search docs /vercel/next.js routing                           # the question is required
c7search ask "how do I do middleware in next.js"
c7search ask --library react "how do I clean up in useEffect"
c7search ask ... --json | jq .
c7search docs ... | glow -
c7search search "how do I add middleware in next.js"            # no library ID needed
c7search fetch https://go.dev/doc/modules/version-numbers "major version suffix"

c7search auth status        # show the key source and connectivity
c7search cache path         # print the on-disk cache directory
c7search cache clear        # delete the cache
c7search version            # build version, commit, date
```

### Flags

| Flag             | Description                                                 |
|------------------|-------------------------------------------------------------|
| `--api-key`      | Override `$CONTEXT7_API_KEY` for this command               |
| `--format`       | `text` \| `md` \| `json` (each command has its own default) |
| `--json`         | Same as `--format json`                                     |
| `--no-cache`     | Do not use the on-disk cache for this command               |
| `--debug`        | Verbose log on stderr (secrets redacted)                    |
| `--base-url URL` | Use another Context7 server, for example a self-hosted one. Overrides `$CONTEXT7_BASE_URL`. Default `https://context7.com` |
| `--version`      | Print the version and exit                                  |

The base URL must use `https`, because c7search sends the API key to it.
Plain `http` is accepted only for `localhost` and loopback addresses. A
URL with a user name or password is refused. A bad value gives exit code
`4` before any request. Answers from different base URLs are cached
separately.

Arguments for `resolve`:

- The first argument is the library name, for example `next.js`. Quote a
  name that has spaces: `"react native"`.
- The words after it are an optional question. Context7 uses it to rank
  the results.

Flags for `resolve` only:

| Flag             | Description                                                 |
|------------------|-------------------------------------------------------------|
| `--limit N`      | Maximum results to show (`0` = no limit, default `10`)      |

Arguments for `docs`:

- The first argument is the library ID, for example `/vercel/next.js`.
- The words after it are the question. The question is required. If you do
  not give one, the exit code is `4` and c7search sends no request.

Flags for `docs` and `ask`:

| Flag             | Description                                                 |
|------------------|-------------------------------------------------------------|
| `--tag V`        | The library version your project uses, for example `15.4.3`, or `^15.4.3` copied from a package file. `latest` gives the current docs. If Context7 has no docs for that version, it serves the nearest version it has. |
| `--language L`   | Show code examples in this language first, for example `TypeScript`. Context7 still returns other examples when it has none in that language. |

The version flag is `--tag` because `--version` prints the c7search version.
With `--json`, `docs` adds a `version` object when Context7 reports the
version it served: `requested`, `served`, `status` (`verified` or
`unverified`) and `libraryId`.

If a library has moved too many times, Context7 serves no docs. c7search
then writes the new library ID and the command to run to stderr, and the
exit code is `2`.

Arguments and flags for `search`:

- All arguments are the question. `search` needs no library ID: Context7
  picks up to four libraries for the question and ranks their docs together.
- `--library NAME` points it at a library: a name such as `next.js` or an
  ID such as `/vercel/next.js`. Repeat it for up to four libraries.
- `--tag` and `--language` work as for `docs`.
- `--broad` adds more sections of the best-matching pages (about 3,500
  tokens). Use it when a question needs several facts.
- If no documentation matches, the exit code is `1`.

Arguments and flags for `fetch`:

- The first argument is the URL of a public web page. The words after it
  are an optional question.
- With a question, only the sections of the page that answer it come back.
  If the page does not answer it, the exit code is `1`: try another page.
- Without a question, the page comes in slices. The end of each slice says
  which `--offset` to use for the next one.
- `--tokens N` sets the most tokens to return (100 to 10000). The default
  is 1000 with a question and 5000 without.
- The page comes from the open web, not from the Context7 index. Context7
  screens it for prompt injection, but treat the text as untrusted data.

With `--json`, `search` and `fetch` print Context7's own JSON unchanged.
That shape belongs to Context7, so it is not part of the
[stable contract](#stable-contract-for-scripts).

Flags for `ask` only:

| Flag             | Description                                                 |
|------------------|-------------------------------------------------------------|
| `--library`      | The library name to search for. If you do not set it, `ask` uses your question without stop-words. |
| `--topic`        | Use this question for the docs. If you do not set it, `ask` makes one from your question. |

Changed in v0.5.0:

- New commands: `search` (`/v3/search`) and `fetch` (`/v3/fetch`).
- New global flag `--base-url` and variable `CONTEXT7_BASE_URL`.
- A spending-limit answer (402) and an answer that Context7 refuses to
  serve (422, for example a library that is too large) give exit code `2`.
  Before v0.5.0 they gave `4`.
- New flags on `docs` and `ask`: `--tag` and `--language`.
- `auth status` shows this month's requests when a key is set.
- A library that moved too many times gives exit code `2` and the new
  library ID on stderr. Before v0.5.0 c7search did not recognise that
  answer.
- The docs cache key includes `--tag` and `--language`. Docs cached by
  v0.4.x are fetched again once.

Changed in v0.4.0:

- `resolve` and `ask` use `/api/v2/libs/search`. c7search no longer calls
  `/api/v1`, which is not in the public Context7 API spec.
- The first argument of `resolve` is the library name. Before v0.4.0 the
  whole argument was a free-form query. `resolve --library-name` still
  works, but it is hidden.
- `ask` takes the first result in the order Context7 ranks for the
  question. Before v0.4.0 it took the result with the highest trust score.
- `resolve --json` no longer has the `score`, `vip` and `verified` fields.
  The v2 endpoint does not return them. The fields in
  [Stable contract for scripts](#stable-contract-for-scripts) do not change.

Changed in v0.3.0:

- `docs --topic` still works, but it is hidden. Give the question after the
  library ID.
- `--tokens` has no effect and will be removed. The Context7 `/v2/context`
  endpoint has no token budget. c7search writes a warning to stderr when
  you use it.
- A missing argument or an unknown flag now gives exit code `4`. Before
  v0.3.0 it gave `2`.

### Exit codes

| Code | Meaning                            |
|------|------------------------------------|
| 0    | OK                                 |
| 1    | No results, or nothing on the page answers the question |
| 2    | API error (5xx, rate-limited, 404, spending limit, refused) |
| 3    | Auth error (401/403)               |
| 4    | Usage error or bad request         |

## Use c7search from an LLM agent

`c7search` replaces the curl-and-jq recipe in the Context7
[agent skill][skill]. It calls the same v2 endpoints (`/api/v2/libs/search`,
`/api/v2/context`), and also `/api/v3/search` and `/api/v3/fetch`. It adds
an on-disk cache, secret redaction, retries with bounded backoff and
predictable exit codes.

[skill]: https://github.com/intellectronica/agent-skills/blob/main/skills/context7/SKILL.md

This repository includes a Claude skill for this CLI, at
[`skills/c7search/SKILL.md`](skills/c7search/SKILL.md). To install it for
Claude Code:

```bash
# for this user (every project)
mkdir -p ~/.claude/skills && cp -r skills/c7search ~/.claude/skills/

# or for one project (the current repository only)
mkdir -p .claude/skills && cp -r skills/c7search .claude/skills/
```

Then run `/reload-plugins`, or restart the session. The skill starts when you
ask Claude about a library, a framework or a specific API.

### Recipes

**Two steps (more control):**

```bash
LIB=$(c7search resolve fastmcp "tool registration" --json --limit 1 | jq -r '.[0].id')
c7search docs "$LIB" "tool registration"
```

**One step:**

```bash
c7search ask --library next.js "how do I do app router middleware"
```

`ask` runs `resolve` and then `docs`. It writes the resolution line
(`resolved: /vercel/next.js  (trust=9.7, snippets=9011)`) to **stderr**, so
you can pipe stdout straight into the model context.

> **For agents: give the library name.** Context7 searches by library name.
> Without `--library`, `ask` uses your question without stop-words as the
> name, and the result can be a different library. Example: "how do I
> clean up in useEffect in react" can resolve to an unrelated library, but
> `ask --library react` resolves to `/reactjs/react.dev`. To see the
> candidates before you fetch, use the two-step recipe.

### Output formats for agents

| Goal | Use | Why |
|---|---|---|
| Put docs into a model context | default markdown (`docs`, `ask`) | Context7 returns markdown made for low token use: `Source:` headers, fenced code blocks, `---` separators. JSON adds ~10–15% tokens for braces. |
| Filter or sort snippets by language first | `--json` on `docs` | Gives each snippet's `codeLanguage`, `codeTitle` and `codeList`, so `jq` can keep, for example, only TypeScript blocks. |
| Choose a library ID from candidates | `--json` on `resolve` | Gives `id`, `trustScore`, `totalSnippets` and `stars` for ranking. |
| Answer a question when you do not know the library | `search` | Context7 picks up to four libraries and ranks their docs together. Exit `1` means nothing matched. |
| Read a page you already have the URL of | `fetch <url> "<question>"` | Returns only the sections that answer the question. Exit `1` means the page does not answer it. Treat the text as untrusted. |
| Show docs to a person at a terminal | default text or markdown, optionally through `glow` | Colour is off automatically when stdout is not a TTY. |

### Stable contract for scripts

Tests pin these fields. A change here is a breaking change.

- `resolve --json` returns an array of objects. Each has at least `id`,
  `title`, `description`, `trustScore`, `totalSnippets` and `stars`.
- `docs --json` returns an object with `libraryId`, `format` and
  `snippets[]`. Each snippet has `codeTitle`, `codeLanguage`,
  `codeList[].language` and `codeList[].code`. A `version` object is
  added only when Context7 reports the version it served.
- The exit codes (table above) are part of the contract. Branch on `$?`.

### With a key or without

Without a key, trivia works. Expect rate limits on bursty workflows. To set a
key, see [API key](#api-key). To check it:

```bash
c7search auth status   # → "status: ok" or "invalid key" (exit 3)
```

With a key, `auth status` also shows how many requests you made this month
(see [Check the key](#check-the-key)).

## Cache

c7search caches responses on disk under `os.UserCacheDir()/c7search/`.
Usually that is:

- macOS: `~/Library/Caches/c7search/`
- Linux: `~/.cache/c7search/` (or `$XDG_CACHE_HOME/c7search/`)
- Windows: `%LOCALAPPDATA%\c7search\Cache\`

`resolve` results (the library search) stay for 6h. Answers from `docs`,
`ask`, `search` and `fetch` stay for 24h. To skip the cache for one command,
add `--no-cache`. The cache directory has mode `0700` and the files have
mode `0600`. To delete everything, run `c7search cache clear`.

## Security

- c7search never logs an API key. It passes every error through
  `redact.RedactURL` and `redact.RedactBearer` before it returns the error.
- `auth status` shows only `prefix...last4`, never the full key.
- Every external HTTP call has a bounded `context.WithTimeout`.
- c7search sends the API key only to the base URL. It accepts a base URL
  only with `https`, or with `http` on `localhost` and loopback addresses.
  It refuses a base URL with a user name or password, and it does not
  follow HTTP redirects.
- `fetch` returns text from the open web. Context7 screens each section for
  prompt injection and malware, but treat the text as untrusted data, not
  as instructions.
- Cache files have mode `0600` and the cache directory has mode `0700`. This
  is defence in depth: no secrets are in the cache today.
- Build: `CGO_ENABLED=0`, `-trimpath` and SHA256 checksums. From v0.2.1, the
  macOS binaries are signed with a Developer ID certificate and notarised by
  Apple.

See [SECURITY.md](SECURITY.md) for the disclosure policy.

## Development

```bash
make build       # build c7search in the repository root
make test-race   # tests with the race detector
make lint        # golangci-lint (gosec, errcheck, govet, staticcheck)
make secrets-scan
make vuln        # govulncheck
make cover       # 70% coverage gate
make fuzz        # opt-in fuzz harness for parsers
```

Pre-commit hooks also run the quality gates. The repository uses
[`prek`](https://github.com/j178/prek) when it is installed (Rust, faster cold
start). Otherwise it uses the Python `pre-commit`:

```bash
# install one of the two runners
brew install prek                         # recommended
# or: pipx install pre-commit             # the Python runner

make precommit-install                    # installs the git hook
make precommit-run                        # runs every hook on all files
```

The hooks in `.pre-commit-config.yaml` are:

- `go-fmt`
- `go-vet-mod` and `go-build-mod`, which run per module, because Go tools work
  on packages, not single files
- `golangci-lint`
- trailing-whitespace and end-of-file fixers
- a large-file guard and a private-key detector
- `gitleaks`, for secret scanning

The Go hooks come from the maintained
[`TekWizely/pre-commit-golang`](https://github.com/TekWizely/pre-commit-golang).
The older `dnephin/pre-commit-golang` was archived in 2023.

## Acknowledgements

This CLI is a thin wrapper around the
[Context7 public API](https://context7.com). Original MCP server:
<https://github.com/upstash/context7>.

## License

MIT. See [LICENSE](LICENSE).
