// Package autoload loads the default .env file automatically when imported,
// so callers do not have to invoke betterenv.Load themselves.
//
// Import it for its side effect only, with the blank identifier:
//
//	import _ "github.com/Shubhangcs/betterenv/autoload"
//
// The default .env file is loaded once, at program start-up, before main runs.
// Existing environment variables are not overwritten and a missing .env file is
// not an error. If you need to load custom files, handle the load error, or use
// any options, call betterenv.Load directly instead of importing this package.
package autoload

import "github.com/Shubhangcs/betterenv"

func init() {
	// Errors (such as a malformed .env) are intentionally ignored here: the
	// whole point of autoload is zero-configuration start-up. Use
	// betterenv.Load directly when you need to inspect the error.
	_ = betterenv.Load()
}
