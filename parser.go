package betterenv

import (
	"bufio"
	"io"
	"strings"
	"unicode"
)

// maxLineSize is the largest single logical line (or accumulated multiline
// value) the scanner will buffer. The bufio default of 64 KiB is too small for
// values such as PEM-encoded certificates or private keys.
const maxLineSize = 4 * 1024 * 1024 // 4 MiB

// valueMode records how a raw value must be finalized once parsing is done.
// Quoting style determines whether escape sequences and variable interpolation
// apply, so it must be carried alongside the raw text.
type valueMode uint8

const (
	// modeLiteral is a single- or backtick-quoted value: used verbatim, with
	// neither escape decoding nor interpolation.
	modeLiteral valueMode = iota
	// modeUnquoted is a bare value: interpolated but with no escape sequences.
	modeUnquoted
	// modeDouble is a double-quoted value: escape sequences are decoded and
	// interpolation is applied (a \$ escape suppresses interpolation).
	modeDouble
)

// entry is a single parsed key/value pair. The value is stored raw; escape and
// interpolation handling is deferred until after all files are merged so that
// cross-references resolve correctly.
type entry struct {
	key  string
	val  string
	mode valueMode
}

// parse reads env definitions from r and returns the parsed entries in the
// order they appear. filename is used only to annotate error messages.
//
// Values quoted with ", ' or ` may span multiple physical lines; parsing
// continues until the matching closing quote is found.
func parse(r io.Reader, filename string) ([]entry, error) {
	var entries []entry

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineSize)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimLeftFunc(scanner.Text(), unicode.IsSpace)

		// Skip blank lines and whole-line comments.
		if line == "" || line[0] == '#' {
			continue
		}

		// Drop an optional leading "export " (POSIX-style) prefix.
		if rest, ok := strings.CutPrefix(line, "export "); ok {
			line = strings.TrimLeftFunc(rest, unicode.IsSpace)
		}

		startLine := lineNum
		key, rawVal, err := splitKeyValue(line, startLine, filename)
		if err != nil {
			return entries, err
		}

		// If the value opens a quote that is not closed on this line, keep
		// consuming subsequent lines (joined by '\n') until it closes.
		if q := openingQuote(rawVal); q != 0 && !quoteClosed(rawVal, q) {
			var b strings.Builder
			b.WriteString(rawVal)
			for scanner.Scan() {
				lineNum++
				b.WriteByte('\n')
				b.WriteString(scanner.Text())
				if quoteClosed(b.String(), q) {
					break
				}
			}
			rawVal = b.String()
		}

		val, mode, err := unquote(rawVal, startLine, filename)
		if err != nil {
			return entries, err
		}

		entries = append(entries, entry{key: key, val: val, mode: mode})
	}

	if err := scanner.Err(); err != nil {
		return entries, err
	}
	return entries, nil
}

// splitKeyValue splits a "KEY=value" line into its key and raw (still-quoted)
// value. A line with no '=' is treated as a bare key with an empty value.
func splitKeyValue(line string, lineNum int, file string) (key, rawVal string, err error) {
	before, after, found := strings.Cut(line, "=")

	key = strings.TrimRightFunc(before, unicode.IsSpace)
	if !validKey(key) {
		return "", "", &ParseError{File: file, Line: lineNum, Msg: "invalid key: " + key}
	}
	if !found {
		return key, "", nil
	}

	return key, strings.TrimLeftFunc(after, unicode.IsSpace), nil
}

// openingQuote reports the quote byte that s begins with, or 0 if s is not
// quoted.
func openingQuote(s string) byte {
	if s == "" {
		return 0
	}
	switch s[0] {
	case '"', '\'', '`':
		return s[0]
	}
	return 0
}

// quoteClosed reports whether the quoted value s (which begins with quote byte
// q) contains its matching closing quote. For double quotes a backslash escapes
// the following byte, so an escaped quote does not terminate the value.
func quoteClosed(s string, q byte) bool {
	if q == '"' {
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '\\':
				i++ // skip the escaped byte
			case '"':
				return true
			}
		}
		return false
	}
	// Single and backtick quotes have no escape mechanism.
	return strings.IndexByte(s[1:], q) >= 0
}

// unquote strips the surrounding quotes (if any) from a raw value and reports
// the mode that determines how it must be finalized. Escape decoding and
// interpolation are intentionally deferred to the finalize step.
func unquote(s string, lineNum int, file string) (string, valueMode, error) {
	if s == "" {
		return "", modeUnquoted, nil
	}

	switch s[0] {
	case '"':
		inner, ok := extractDoubleQuoted(s[1:])
		if !ok {
			return "", modeDouble, &ParseError{File: file, Line: lineNum, Msg: "unterminated double-quoted value"}
		}
		return inner, modeDouble, nil
	case '\'':
		inner, _, ok := strings.Cut(s[1:], "'")
		if !ok {
			return "", modeLiteral, &ParseError{File: file, Line: lineNum, Msg: "unterminated single-quoted value"}
		}
		return inner, modeLiteral, nil
	case '`':
		inner, _, ok := strings.Cut(s[1:], "`")
		if !ok {
			return "", modeLiteral, &ParseError{File: file, Line: lineNum, Msg: "unterminated backtick value"}
		}
		return inner, modeLiteral, nil
	default:
		return stripInlineComment(s), modeUnquoted, nil
	}
}

// extractDoubleQuoted returns the body of a double-quoted value (the text after
// the opening quote) up to the first unescaped closing quote. Escape sequences
// are left intact for the finalize step. Any text after the closing quote is
// discarded.
func extractDoubleQuoted(s string) (string, bool) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++ // skip the escaped byte
		case '"':
			return s[:i], true
		}
	}
	return "", false
}

// stripInlineComment removes a trailing inline comment from an unquoted value.
// A '#' only starts a comment when preceded by whitespace, so values like
// "http://host#frag" are preserved. Surrounding trailing whitespace is trimmed.
func stripInlineComment(s string) string {
	for i := 1; i < len(s); i++ {
		if s[i] == '#' && (s[i-1] == ' ' || s[i-1] == '\t') {
			s = s[:i]
			break
		}
	}
	return strings.TrimRightFunc(s, unicode.IsSpace)
}

// validKey reports whether k is a valid variable name: a leading letter or
// underscore followed by letters, digits, underscores or dots.
func validKey(k string) bool {
	if k == "" {
		return false
	}
	for i, ch := range k {
		if i == 0 {
			if !unicode.IsLetter(ch) && ch != '_' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(ch) && !unicode.IsDigit(ch) && ch != '_' && ch != '.' {
			return false
		}
	}
	return true
}
