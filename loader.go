package betterenv

import (
	"os"
	"strings"
)

// Load reads the configured env files (".env" by default) and exports their
// variables into the process environment via os.Setenv. Variables already set
// in the OS environment are left untouched; use Overload or WithOverride to
// replace them. Missing files are skipped silently.
func Load(opts ...Option) error {
	return newLoader(opts...).load()
}

// Overload behaves like Load but overwrites variables that already exist in the
// OS environment.
func Overload(opts ...Option) error {
	return newLoader(append([]Option{WithOverride()}, opts...)...).load()
}

// MustLoad calls Load and panics if it returns an error. It is intended for use
// during program start-up where a misconfigured environment is unrecoverable.
func MustLoad(opts ...Option) {
	if err := Load(opts...); err != nil {
		panic(err)
	}
}

// Parse reads env definitions from src and returns them as a map without
// modifying the process environment. Variable interpolation is applied using
// the values found in src, falling back to the current OS environment.
func Parse(src string) (map[string]string, error) {
	entries, err := parse(strings.NewReader(src), "<string>")
	if err != nil {
		return nil, err
	}
	collected, order := collect(entries)
	return finalize(collected, order, true), nil
}

// loader holds resolved options and performs a single load.
type loader struct {
	opts Options
}

func newLoader(opts ...Option) *loader {
	return &loader{opts: newOptions(opts...)}
}

// load parses every configured file, merges the results, resolves escapes and
// variable references, exports the values and finally validates required keys.
func (l *loader) load() error {
	var all []entry
	for _, file := range l.opts.Files {
		entries, err := l.parseFile(file)
		if err != nil {
			return err
		}
		all = append(all, entries...)
	}

	collected, order := collect(all)
	final := finalize(collected, order, l.opts.Expand)

	if err := l.export(order, final); err != nil {
		return err
	}
	return l.checkRequired()
}

// collect merges entries into a keyed map, recording first-seen order. Later
// entries (from later lines or later files) overwrite earlier ones.
func collect(entries []entry) (map[string]entry, []string) {
	collected := make(map[string]entry, len(entries))
	order := make([]string, 0, len(entries))
	for _, e := range entries {
		if _, exists := collected[e.key]; !exists {
			order = append(order, e.key)
		}
		collected[e.key] = e
	}
	return collected, order
}

// finalize renders every collected value to its final string, applying escape
// decoding and interpolation according to each value's mode. Values are
// resolved in declaration order; a reference to an already-resolved variable
// uses its final value, otherwise it falls back to the OS environment.
func finalize(collected map[string]entry, order []string, expand bool) map[string]string {
	final := make(map[string]string, len(collected))
	lookup := func(ref string) string {
		if v, ok := final[ref]; ok {
			return v
		}
		return os.Getenv(ref)
	}
	for _, k := range order {
		final[k] = render(collected[k], expand, lookup)
	}
	return final
}

// render produces the final value for a single entry.
func render(e entry, expand bool, lookup func(string) string) string {
	switch e.mode {
	case modeLiteral:
		return e.val
	case modeDouble:
		return decodeDoubleQuoted(e.val, expand, lookup)
	default: // modeUnquoted
		if expand {
			return expandVars(e.val, lookup)
		}
		return e.val
	}
}

// export writes the finalized values into the OS environment, honoring the
// prefix filter and the override policy.
func (l *loader) export(order []string, final map[string]string) error {
	prefix := l.opts.Prefix
	for _, k := range order {
		exportKey := k
		if prefix != "" {
			stripped, ok := strings.CutPrefix(k, prefix)
			if !ok {
				continue
			}
			exportKey = stripped
		}

		// Treat an empty value as unset, consistent with the getters.
		if !l.opts.OverrideExisting && os.Getenv(exportKey) != "" {
			continue
		}
		if err := os.Setenv(exportKey, final[k]); err != nil {
			return err
		}
	}
	return nil
}

// checkRequired returns a *MissingError listing every required key that is not
// set in the OS environment.
func (l *loader) checkRequired() error {
	if len(l.opts.RequiredKeys) == 0 {
		return nil
	}
	var missing []string
	for _, k := range l.opts.RequiredKeys {
		if os.Getenv(k) == "" { // empty counts as missing
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return &MissingError{Keys: missing}
	}
	return nil
}

// parseFile parses a single file. A non-existent file yields no entries and no
// error. When an OnError handler is configured, parse failures are reported to
// it and the file is skipped; otherwise the error is returned.
func (l *loader) parseFile(path string) ([]entry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	entries, err := parse(f, path)
	if err != nil {
		if l.opts.OnError != nil {
			l.opts.OnError(err)
			return nil, nil
		}
		return nil, err
	}
	return entries, nil
}

// decodeDoubleQuoted finalizes a double-quoted body: it decodes escape
// sequences and, when expand is true, interpolates variable references in the
// same left-to-right pass. A \$ escape always yields a literal '$' and is never
// interpolated.
func decodeDoubleQuoted(s string, expand bool, lookup func(string) string) string {
	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); {
		c := s[i]

		if c == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '\\':
				b.WriteByte('\\')
			case '"':
				b.WriteByte('"')
			case '$':
				b.WriteByte('$') // literal dollar, never interpolated
			default:
				// Unknown escape: keep the backslash and the byte verbatim.
				b.WriteByte('\\')
				b.WriteByte(s[i])
			}
			i++
			continue
		}

		if expand && c == '$' {
			rep, n := expandRef(s[i:], lookup)
			b.WriteString(rep)
			i += n
			continue
		}

		b.WriteByte(c)
		i++
	}
	return b.String()
}

// expandVars interpolates ${VAR}, ${VAR:-default} and $VAR references in an
// unquoted value using lookup.
func expandVars(s string, lookup func(string) string) string {
	// Fast path: nothing to do when there are no references.
	if !strings.ContainsRune(s, '$') {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '$' {
			b.WriteByte(s[i])
			i++
			continue
		}
		rep, n := expandRef(s[i:], lookup)
		b.WriteString(rep)
		i += n
	}
	return b.String()
}

// expandRef resolves a single reference at the start of s (which begins with
// '$') and returns the replacement text along with the number of input bytes
// consumed. A '$' that does not introduce a valid reference is emitted
// literally and consumes a single byte.
func expandRef(s string, lookup func(string) string) (string, int) {
	if len(s) < 2 {
		return "$", 1
	}

	if s[1] == '{' {
		// ${VAR} or ${VAR:-default}
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return "$", 1 // no closing brace: treat '$' literally
		}
		name, def, hasDefault := strings.Cut(s[2:end], ":-")
		val := lookup(name)
		if val == "" && hasDefault {
			val = def
		}
		return val, end + 1
	}

	// $VAR (bare): consume the longest valid name.
	j := 1
	for j < len(s) && isVarChar(s[j]) {
		j++
	}
	if j == 1 {
		return "$", 1 // lone '$' not starting a name
	}
	return lookup(s[1:j]), j
}

func isVarChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') ||
		(c >= 'a' && c <= 'z') ||
		(c >= '0' && c <= '9') ||
		c == '_'
}
