# betterenv

A zero-dependency, high-performance `.env` file loader for Go.

> Import path: `github.com/Shubhangcs/betterenv` · Package: `betterenv`

[![CI](https://github.com/Shubhangcs/betterenv/actions/workflows/ci.yml/badge.svg)](https://github.com/Shubhangcs/betterenv/actions/workflows/ci.yml)
[![CodeQL](https://github.com/Shubhangcs/betterenv/actions/workflows/codeql.yml/badge.svg)](https://github.com/Shubhangcs/betterenv/actions/workflows/codeql.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Shubhangcs/betterenv.svg)](https://pkg.go.dev/github.com/Shubhangcs/betterenv)
[![Go Report Card](https://goreportcard.com/badge/github.com/Shubhangcs/betterenv)](https://goreportcard.com/report/github.com/Shubhangcs/betterenv)
[![Go Version](https://img.shields.io/badge/go-1.21+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/license-MIT-blue)](#license)
[![Zero Dependencies](https://img.shields.io/badge/dependencies-zero-brightgreen)](#)

---

## Why betterenv?

- **Zero dependencies** — pure standard library, nothing to audit or update.
- **Fast** — single-pass scanner, a zero-allocation fast path for plain values, and no reflection.
- **Full `.env` syntax** — single/double/backtick quoting, escape sequences, `export` prefix, inline comments, and multiline values (for keys and certificates).
- **Variable interpolation** — `$VAR`, `${VAR}` and `${VAR:-default}`, resolved against the file and the OS environment.
- **Multi-file loading** — layer `.env`, `.env.local`, `.env.<env>` with deterministic precedence.
- **Prefix filtering** — load and strip a namespace such as `APP_`.
- **Type-safe getters** — ints, floats, bools, durations, slices and maps with fallbacks.
- **Required-key validation** — fail fast at start-up when configuration is incomplete.
- **Hot reload** — an optional `Watcher` reloads files when they change, with no platform-specific dependencies.
- **Structured errors** — `*ParseError` and `*MissingError`, both usable with `errors.Is` / `errors.As`.

---

## Installation

```bash
go get github.com/Shubhangcs/betterenv
```

Requires **Go 1.21+**. No other dependencies.

---

## Quick Start

```go
package main

import (
    "fmt"
    "time"

    // No import alias needed — the package is named betterenv.
    "github.com/Shubhangcs/betterenv"
)

func main() {
    // Load .env — never overwrites existing OS env vars
    if err := betterenv.Load(); err != nil {
        panic(err)
    }

    port    := betterenv.GetInt("PORT", 8080)
    debug   := betterenv.GetBool("DEBUG", false)
    timeout := betterenv.GetDuration("TIMEOUT", 30*time.Second)
    dsn, _  := betterenv.GetRequired("DATABASE_URL")

    fmt.Println(port, debug, timeout, dsn)
}
```

> You import the path `github.com/Shubhangcs/betterenv` and call everything on
> the `betterenv` identifier — no import alias required.

### Autoload (zero-config)

If you just want the default `.env` loaded automatically with no code, import
the `autoload` subpackage for its side effect. Its `init` calls `Load` before
`main` runs:

```go
package main

import (
    "fmt"
    "os"

    _ "github.com/Shubhangcs/betterenv/autoload" // loads .env on import
)

func main() {
    fmt.Println(os.Getenv("PORT"))
}
```

Autoload loads only the default `.env`, ignores a missing file, and does not
overwrite existing variables. When you need custom files, options, or error
handling, call `betterenv.Load` directly instead.

---

## .env File Syntax

`betterenv` is a strict but forgiving parser. Every feature below works out of the box.

### Basic key=value

```dotenv
PORT=8080
APP_NAME=my-service
```

### Comments

Lines starting with `#` are ignored. Inline comments require a space before `#`.

```dotenv
# This is a full-line comment
PORT=8080          # this is an inline comment
URL=http://x.com#fragment   # no space before #, so fragment is part of the value
```

### Quoting styles

| Style | Escape sequences | Variable expansion |
|---|:---:|:---:|
| Unquoted | No | Yes |
| `"double"` | Yes (`\n \r \t \\ \" \$`) | Yes |
| `'single'` | No | No |
| `` `backtick` `` | No | No |

```dotenv
# Unquoted — trailing spaces and inline comments stripped
GREETING=hello world

# Double-quoted — escape sequences and $VAR expansion active
MESSAGE="Hello,\n${APP_NAME}!"

# Single-quoted — literal, no escaping or expansion
REGEX='^\d{3}-\d{4}$'

# Backtick — literal, useful for values with single quotes
QUERY=`SELECT * FROM users WHERE name = 'alice'`
```

### Escape sequences (double-quoted only)

| Sequence | Meaning |
|---|---|
| `\n` | newline |
| `\r` | carriage return |
| `\t` | tab |
| `\\` | backslash |
| `\"` | double quote |
| `\$` | literal dollar sign (no expansion) |

### Variable interpolation

Interpolation is applied to unquoted and double-quoted values. References resolve against other variables in the file first, then fall back to OS env.

```dotenv
BASE_DIR=/opt/app
LOG_DIR=${BASE_DIR}/logs        # → /opt/app/logs
DATA_DIR=$BASE_DIR/data         # → /opt/app/data

# Default value when var is unset or empty
REGION=${AWS_REGION:-us-east-1}
```

### export keyword

The optional `export` prefix is stripped before parsing:

```dotenv
export PORT=8080
export DATABASE_URL="postgres://localhost/mydb"
```

### Bare keys (no value)

A key with no `=` is treated as `KEY=""`:

```dotenv
FEATURE_FLAG_ENABLED
```

### Multiline values

Any quoted value may span multiple physical lines — parsing continues until the
matching closing quote. This is ideal for PEM keys and certificates.

```dotenv
PRIVATE_KEY="-----BEGIN PRIVATE KEY-----
MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSj...
-----END PRIVATE KEY-----"
```

### Key rules

Keys must match `[A-Za-z_][A-Za-z0-9_.]*`. Invalid keys produce a `ParseError`.

---

## Loading API

### `Load(opts ...Option) error`

Loads `.env` (default) or the files specified by `WithFiles`. **Does not overwrite** existing OS environment variables. Missing files are silently skipped.

```go
err := betterenv.Load()

// custom files
err = betterenv.Load(betterenv.WithFiles(".env", ".env.local"))
```

### `Overload(opts ...Option) error`

Same as `Load` but **does overwrite** existing OS environment variables.

```go
err := betterenv.Overload()
err = betterenv.Overload(betterenv.WithFiles(".env.test"))
```

### `MustLoad(opts ...Option)`

Calls `Load` and panics on any error. Useful in `main()` when a missing env file is unrecoverable.

```go
betterenv.MustLoad()
betterenv.MustLoad(betterenv.WithFiles(".env", ".env.local"))
```

### `Parse(src string) (map[string]string, error)`

Parses an env-formatted string and returns a map **without** touching `os.Environ`. Useful for testing or parsing env content from a remote source.

```go
m, err := betterenv.Parse(`
PORT=9090
DEBUG=true
`)
// m == map[string]string{"PORT": "9090", "DEBUG": "true"}
```

---

## Options

All options are composable and passed to `Load`, `Overload`, `MustLoad`, or `NewWatcher`.

### `WithFiles(files ...string) Option`

Sets the ordered list of env files to load. **Later files win** — they overwrite values from earlier files.

```go
betterenv.Load(
    betterenv.WithFiles(".env", ".env.local", ".env.production"),
)
```

### `WithOverride() Option`

Makes the loader overwrite env vars that are already set in the OS environment. Equivalent to using `Overload`.

```go
betterenv.Load(betterenv.WithOverride())
```

### `WithRequired(keys ...string) Option`

Returns a `*MissingError` if any of the given keys are unset after loading.

```go
err := betterenv.Load(
    betterenv.WithRequired("DATABASE_URL", "SECRET_KEY", "PORT"),
)
if err != nil {
    log.Fatal(err) // "required variables not set: [SECRET_KEY]"
}
```

### `WithPrefix(prefix string) Option`

Only variables whose names start with `prefix` are written to `os.Environ`. The prefix is **stripped** from the key name before setting it.

```go
// .env contains: APP_PORT=8080, APP_SECRET=abc, OTHER=xyz
betterenv.Load(betterenv.WithPrefix("APP_"))
// sets PORT=8080 and SECRET=abc; OTHER is ignored
```

### `WithNoExpand() Option`

Disables `$VAR` / `${VAR}` interpolation inside values. All values are treated as raw literals.

```go
betterenv.Load(betterenv.WithNoExpand())
```

### `WithErrorHandler(fn func(error)) Option`

Registers a callback for non-fatal parse errors. When set, a malformed line is reported to the callback and skipped rather than aborting the load.

```go
betterenv.Load(
    betterenv.WithErrorHandler(func(err error) {
        log.Printf("warning: %v", err)
    }),
)
```

---

## Type-safe Getters

All getters read directly from `os.Environ` and never return an error — they return the `fallback` value when the key is missing or the value cannot be parsed. Call these **after** `Load`.

### `Get(key, fallback string) string`

Returns the raw string value of `key`, or `fallback` if unset or empty.

```go
host := betterenv.Get("HOST", "localhost")
```

### `GetRequired(key string) (string, error)`

Returns the string value of `key`, or a `*MissingError` if the key is unset or empty.

```go
dsn, err := betterenv.GetRequired("DATABASE_URL")
if err != nil {
    log.Fatal(err)
}
```

### `GetInt(key string, fallback int) int`

```go
port    := betterenv.GetInt("PORT", 8080)
workers := betterenv.GetInt("WORKER_COUNT", 4)
```

### `GetInt64(key string, fallback int64) int64`

```go
maxSize := betterenv.GetInt64("MAX_SIZE_BYTES", 1<<30)
```

### `GetFloat64(key string, fallback float64) float64`

```go
rate := betterenv.GetFloat64("RATE_LIMIT", 100.0)
```

### `GetBool(key string, fallback bool) bool`

Accepts `1`, `true`, `yes`, `on` (true) and `0`, `false`, `no`, `off` (false), case-insensitively.

```go
debug   := betterenv.GetBool("DEBUG", false)
verbose := betterenv.GetBool("VERBOSE", false)
```

```dotenv
DEBUG=true       # or: 1, yes, on
VERBOSE=false    # or: 0, no, off
```

### `GetDuration(key string, fallback time.Duration) time.Duration`

Parses Go duration strings (`1h30m`, `500ms`, `2s`).

```go
timeout  := betterenv.GetDuration("HTTP_TIMEOUT", 30*time.Second)
cacheTTL := betterenv.GetDuration("CACHE_TTL", 5*time.Minute)
```

```dotenv
HTTP_TIMEOUT=30s
CACHE_TTL=1h
```

### `GetSlice(key, sep string, fallback []string) []string`

Splits the value by `sep`, trims whitespace from each element, and drops empty parts.

```go
hosts := betterenv.GetSlice("ALLOWED_HOSTS", ",", []string{"localhost"})
tags  := betterenv.GetSlice("TAGS", ":", nil)
```

```dotenv
ALLOWED_HOSTS=localhost, 127.0.0.1, ::1
TAGS=web:api:worker
```

### `GetMap(key, sep, kvSep string, fallback map[string]string) map[string]string`

Splits the value by `sep` into pairs, then splits each pair by `kvSep` into key/value.

```go
labels := betterenv.GetMap("LABELS", ",", "=", nil)
// LABELS=env=prod,region=us-east-1,team=platform
// → map[string]string{"env": "prod", "region": "us-east-1", "team": "platform"}
```

```dotenv
LABELS=env=prod,region=us-east-1,team=platform
```

---

## Hot-Reload Watcher

`Watcher` polls env files for changes on a configurable interval and automatically reloads them. It uses `os.Stat` mtime checks — no OS-specific syscalls, no external dependencies.

### `NewWatcher(interval time.Duration, opts ...Option) *Watcher`

Creates a new watcher. Accepts all the same options as `Load`.

### `(*Watcher).Start() error`

Performs an **initial synchronous load**, then starts a background goroutine that polls for changes. Returns `ErrWatcherStarted` if the watcher is already running, or the load error if the initial load fails (in which case nothing is started and `Start` may be called again).

### `(*Watcher).Stop()`

Shuts down the background goroutine and blocks until it has fully exited. It is **idempotent** (safe to call multiple times) and a **no-op** if `Start` was never called.

```go
w := betterenv.NewWatcher(
    5*time.Second,
    betterenv.WithFiles(".env", ".env.local"),
    betterenv.WithOverride(),
)

if err := w.Start(); err != nil {
    log.Fatal(err)
}
defer w.Stop()

// The watcher reloads all files every 5 seconds if any mtime changed.
// Updated values are immediately available via os.Getenv or any getter.
```

---

## Error Handling

### Sentinel errors

Use `errors.Is` to check the category of an error:

```go
err := betterenv.Load(betterenv.WithFiles("missing.env"))
// missing files are silently skipped — not an error

err = betterenv.Load(betterenv.WithRequired("SECRET"))
if errors.Is(err, betterenv.ErrRequiredMissing) {
    log.Fatal("required env var not set")
}
```

| Sentinel | Meaning |
|---|---|
| `ErrRequiredMissing` | One or more required keys were not set after loading (wrapped by `*MissingError`) |
| `ErrInvalidSyntax` | A file contained a syntax error (wrapped by `*ParseError`) |
| `ErrWatcherStarted` | `Watcher.Start` was called on an already-running watcher |

> Missing files are **not** an error — they are skipped silently. Only an
> actual I/O failure (for example, a permissions error) opening a file is
> returned.

### `ParseError`

Carries the file path, line number, and message. Unwraps to `ErrInvalidSyntax`.

```go
var pe *betterenv.ParseError
if errors.As(err, &pe) {
    fmt.Printf("syntax error in %s line %d: %s\n", pe.File, pe.Line, pe.Msg)
}
```

### `MissingError`

Carries the list of all missing keys. Unwraps to `ErrRequiredMissing`.

```go
var me *betterenv.MissingError
if errors.As(err, &me) {
    fmt.Printf("missing variables: %v\n", me.Keys)
}
```

---

## Patterns & Recipes

### Multi-environment files

```go
env := betterenv.Get("APP_ENV", "development")

betterenv.MustLoad(
    betterenv.WithFiles(
        ".env",                        // base defaults
        ".env."+env,                   // environment-specific overrides
        ".env.local",                  // local developer overrides (gitignored)
    ),
)
```

```
.env             ← committed, base defaults
.env.production  ← committed, production overrides
.env.development ← committed, dev overrides
.env.local       ← gitignored, personal overrides
```

### Namespaced configuration with prefix

```dotenv
# .env
DB_HOST=localhost
DB_PORT=5432
DB_NAME=myapp
REDIS_HOST=localhost
```

```go
// Load only DB_ vars, strip the prefix
betterenv.Load(betterenv.WithPrefix("DB_"))

host := betterenv.Get("HOST", "localhost")  // "localhost" (from DB_HOST)
port := betterenv.GetInt("PORT", 5432)       // 5432       (from DB_PORT)
```

### Startup validation

```go
betterenv.MustLoad(
    betterenv.WithFiles(".env", ".env.local"),
    betterenv.WithRequired(
        "DATABASE_URL",
        "SECRET_KEY",
        "SMTP_PASSWORD",
    ),
)
// panics immediately with a clear message listing every missing key
```

### Graceful parse errors in development

```go
betterenv.Load(
    betterenv.WithErrorHandler(func(err error) {
        log.Printf("[betterenv] skipping bad line: %v", err)
    }),
)
```

### Parse without touching the environment

```go
raw := `
HOST=db.internal
PORT=5432
`
cfg, err := betterenv.Parse(raw)
if err != nil {
    log.Fatal(err)
}
fmt.Println(cfg["HOST"]) // "db.internal"
```

---

## Precedence

When the same key appears in multiple places, the order of precedence (highest → lowest) is:

```
OS environment variable   (highest — never overwritten unless WithOverride is set)
  └── last file in WithFiles list
        └── ...
          └── first file in WithFiles list  (lowest)
```

Within a single file, a key that appears more than once takes the value of its **last** occurrence.

---

## Performance Notes

- **Zero allocations** for values that contain no `$` (the fast path in `expandVars`).
- **Single-pass scanner** — the parser reads each file line-by-line with `bufio.Scanner`; no regex, no full-file buffering.
- **No reflection** — all type conversions use `strconv` directly.
- **Watcher** uses `os.Stat` (a single syscall per file per tick) rather than inotify or kqueue, keeping it portable and lightweight.
- The package has **no `init()` functions** — nothing runs at import time.

---

## License

MIT — see [LICENSE](LICENSE).
