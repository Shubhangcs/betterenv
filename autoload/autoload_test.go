package autoload_test

import (
	"os"
	"testing"

	// Importing for its side effect runs the package init, which calls
	// betterenv.Load on the default .env before the test binary starts.
	_ "github.com/Shubhangcs/betterenv/autoload"
)

// TestAutoloadInit confirms that importing the autoload package runs its init
// without panicking. There is no .env in the package directory during testing,
// so Load is a no-op, but the import path (and the init statement) is exercised.
// End-to-end loading from a real .env is covered separately.
func TestAutoloadInit(t *testing.T) {
	// The process environment must remain usable after autoload's init.
	if _, ok := os.LookupEnv("PATH"); !ok {
		t.Skip("PATH not set in this environment")
	}
}
