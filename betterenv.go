// Package betterenv is a zero-dependency, high-performance .env file loader for
// Go. It reads variables from one or more .env files into the process
// environment and provides type-safe accessors for reading them back.
//
// # Features
//
//   - Loading from multiple files with deterministic precedence.
//   - Single, double and backtick quoting, including multiline values.
//   - Variable interpolation: $VAR, ${VAR} and ${VAR:-default}.
//   - Prefix filtering, required-key validation and override control.
//   - Type-safe getters for ints, floats, bools, durations, slices and maps.
//   - A polling-based hot-reload Watcher with no platform dependencies.
//
// # Loading
//
//	// Load .env without overwriting existing variables.
//	betterenv.Load()
//
//	// Load several files; later files win.
//	betterenv.Load(betterenv.WithFiles(".env", ".env.local"))
//
//	// Overwrite variables already present in the environment.
//	betterenv.Overload()
//
//	// Fail fast on a misconfigured environment.
//	betterenv.MustLoad(betterenv.WithRequired("DATABASE_URL"))
//
// # Reading
//
//	port    := betterenv.GetInt("PORT", 8080)
//	debug   := betterenv.GetBool("DEBUG", false)
//	timeout := betterenv.GetDuration("TIMEOUT", 30*time.Second)
//	dsn, err := betterenv.GetRequired("DATABASE_URL")
//
// # Watching
//
//	w := betterenv.NewWatcher(5 * time.Second)
//	if err := w.Start(); err != nil {
//	    log.Fatal(err)
//	}
//	defer w.Stop()
//
// All exported functions are safe for concurrent use.
package betterenv
