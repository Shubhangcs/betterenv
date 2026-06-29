package betterenv

// Options controls the behavior of a load. Construct it indirectly with the
// With* functional options rather than by hand, so future fields keep sensible
// zero-value defaults.
type Options struct {
	// Files is the ordered list of .env files to load. Files listed later take
	// precedence over earlier ones. Missing files are skipped silently.
	Files []string

	// OverrideExisting, when true, replaces variables already present in the OS
	// environment. By default existing variables are left untouched.
	OverrideExisting bool

	// RequiredKeys lists variable names that must be set once loading finishes.
	// If any is missing, the load returns a *MissingError.
	RequiredKeys []string

	// Prefix, when non-empty, restricts loading to variables whose names begin
	// with it. The prefix is stripped from each name before it is exported.
	Prefix string

	// Expand enables ${VAR}, ${VAR:-default} and $VAR interpolation inside
	// values. It defaults to true.
	Expand bool

	// OnError, when set, receives non-fatal parse errors. With a handler
	// installed a malformed file is reported and skipped instead of aborting
	// the load; without one, parse errors are returned.
	OnError func(err error)
}

// newOptions builds an Options from the package defaults and the supplied
// functional options. It is the single source of default values shared by the
// loader and the watcher.
func newOptions(opts ...Option) Options {
	o := Options{
		Files:  []string{".env"},
		Expand: true,
	}
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

// Option configures an Options. Options are accepted by Load, Overload,
// MustLoad and NewWatcher.
type Option func(*Options)

// WithFiles sets the ordered list of env files to load. Later files win.
func WithFiles(files ...string) Option {
	return func(o *Options) { o.Files = files }
}

// WithOverride makes the loader overwrite variables already set in the OS
// environment. It is equivalent to calling Overload.
func WithOverride() Option {
	return func(o *Options) { o.OverrideExisting = true }
}

// WithRequired registers keys that must be present once loading completes.
// It may be called multiple times; keys accumulate.
func WithRequired(keys ...string) Option {
	return func(o *Options) { o.RequiredKeys = append(o.RequiredKeys, keys...) }
}

// WithPrefix loads only variables whose names start with prefix and strips that
// prefix from each name before exporting it.
func WithPrefix(prefix string) Option {
	return func(o *Options) { o.Prefix = prefix }
}

// WithNoExpand disables ${VAR} and $VAR interpolation inside values.
func WithNoExpand() Option {
	return func(o *Options) { o.Expand = false }
}

// WithErrorHandler installs a callback for non-fatal parse errors. When set,
// files that fail to parse are reported to fn and skipped rather than failing
// the load.
func WithErrorHandler(fn func(error)) Option {
	return func(o *Options) { o.OnError = fn }
}
