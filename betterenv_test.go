package betterenv

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// writeFile creates a file with the given content inside a temp dir and returns
// its path.
func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want map[string]string
	}{
		{
			name: "basic",
			src:  "FOO=bar\nBAZ=qux",
			want: map[string]string{"FOO": "bar", "BAZ": "qux"},
		},
		{
			name: "comments and blanks",
			src:  "# a comment\n\nFOO=bar\n   # indented comment\nBAZ=qux\n",
			want: map[string]string{"FOO": "bar", "BAZ": "qux"},
		},
		{
			name: "export prefix",
			src:  "export FOO=bar\nexport   BAZ=qux",
			want: map[string]string{"FOO": "bar", "BAZ": "qux"},
		},
		{
			name: "inline comment stripped",
			src:  "FOO=bar # trailing comment",
			want: map[string]string{"FOO": "bar"},
		},
		{
			name: "hash without space is literal",
			src:  "URL=http://host#frag",
			want: map[string]string{"URL": "http://host#frag"},
		},
		{
			name: "double quotes with escapes",
			src:  `FOO="a\tb\nc"`,
			want: map[string]string{"FOO": "a\tb\nc"},
		},
		{
			name: "single quotes literal",
			src:  `FOO='a\tb $BAR'`,
			want: map[string]string{"FOO": `a\tb $BAR`},
		},
		{
			name: "backtick quotes literal",
			src:  "FOO=`a 'b' c`",
			want: map[string]string{"FOO": "a 'b' c"},
		},
		{
			name: "bare key",
			src:  "FLAG\nFOO=bar",
			want: map[string]string{"FLAG": "", "FOO": "bar"},
		},
		{
			name: "whitespace around equals and value",
			src:  "FOO =   bar   ",
			want: map[string]string{"FOO": "bar"},
		},
		{
			name: "empty value",
			src:  "FOO=",
			want: map[string]string{"FOO": ""},
		},
		{
			name: "last duplicate wins",
			src:  "FOO=one\nFOO=two",
			want: map[string]string{"FOO": "two"},
		},
		{
			name: "escaped dollar is literal",
			src:  `FOO="\$NOT_EXPANDED"`,
			want: map[string]string{"FOO": "$NOT_EXPANDED"},
		},
		{
			name: "multiline double quoted",
			src:  "KEY=\"line1\nline2\nline3\"",
			want: map[string]string{"KEY": "line1\nline2\nline3"},
		},
		{
			name: "multiline single quoted",
			src:  "KEY='-----BEGIN-----\nbody\n-----END-----'",
			want: map[string]string{"KEY": "-----BEGIN-----\nbody\n-----END-----"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.src)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Parse(%q) = %#v, want %#v", tc.src, got, tc.want)
			}
		})
	}
}

func TestParseInterpolation(t *testing.T) {
	got, err := Parse("BASE=/opt\nLOG=${BASE}/logs\nDATA=$BASE/data\nREGION=${MISSING:-us-east-1}")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	want := map[string]string{
		"BASE":   "/opt",
		"LOG":    "/opt/logs",
		"DATA":   "/opt/data",
		"REGION": "us-east-1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"invalid key", "1FOO=bar"},
		{"key with space", "FOO BAR=baz"},
		{"empty key", "=value"},
		{"unterminated double quote", `FOO="unterminated`},
		{"unterminated single quote", `FOO='unterminated`},
		{"unterminated backtick", "FOO=`unterminated"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !errors.Is(err, ErrInvalidSyntax) {
				t.Errorf("error %v does not wrap ErrInvalidSyntax", err)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Errorf("error %v is not a *ParseError", err)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	path := writeFile(t, ".env", "LOAD_FOO=bar\nLOAD_NUM=42")
	if err := Load(WithFiles(path)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() {
		os.Unsetenv("LOAD_FOO")
		os.Unsetenv("LOAD_NUM")
	})

	if got := os.Getenv("LOAD_FOO"); got != "bar" {
		t.Errorf("LOAD_FOO = %q, want bar", got)
	}
}

func TestLoadDoesNotOverrideByDefault(t *testing.T) {
	t.Setenv("OVR_KEY", "original")
	path := writeFile(t, ".env", "OVR_KEY=fromfile")

	if err := Load(WithFiles(path)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := os.Getenv("OVR_KEY"); got != "original" {
		t.Errorf("OVR_KEY = %q, want original (should not override)", got)
	}
}

func TestOverloadOverrides(t *testing.T) {
	t.Setenv("OVR_KEY2", "original")
	path := writeFile(t, ".env", "OVR_KEY2=fromfile")

	if err := Overload(WithFiles(path)); err != nil {
		t.Fatalf("Overload: %v", err)
	}
	if got := os.Getenv("OVR_KEY2"); got != "fromfile" {
		t.Errorf("OVR_KEY2 = %q, want fromfile", got)
	}
}

func TestLoadMultipleFilesPrecedence(t *testing.T) {
	base := writeFile(t, ".env", "MF_KEY=base\nMF_ONLY_BASE=yes")
	local := writeFile(t, ".env.local", "MF_KEY=local")

	if err := Load(WithFiles(base, local)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() {
		os.Unsetenv("MF_KEY")
		os.Unsetenv("MF_ONLY_BASE")
	})

	if got := os.Getenv("MF_KEY"); got != "local" {
		t.Errorf("MF_KEY = %q, want local (later file wins)", got)
	}
	if got := os.Getenv("MF_ONLY_BASE"); got != "yes" {
		t.Errorf("MF_ONLY_BASE = %q, want yes", got)
	}
}

func TestLoadMissingFileIsSkipped(t *testing.T) {
	if err := Load(WithFiles(filepath.Join(t.TempDir(), "does-not-exist.env"))); err != nil {
		t.Errorf("missing file should be skipped, got error: %v", err)
	}
}

func TestWithPrefix(t *testing.T) {
	path := writeFile(t, ".env", "APP_PORT=8080\nAPP_NAME=svc\nOTHER=ignored")
	if err := Load(WithFiles(path), WithPrefix("APP_")); err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() {
		os.Unsetenv("PORT")
		os.Unsetenv("NAME")
	})

	if got := os.Getenv("PORT"); got != "8080" {
		t.Errorf("PORT = %q, want 8080", got)
	}
	if got := os.Getenv("NAME"); got != "svc" {
		t.Errorf("NAME = %q, want svc", got)
	}
	if _, present := os.LookupEnv("OTHER"); present {
		t.Errorf("OTHER should not be set when prefix filter is active")
	}
}

func TestWithRequired(t *testing.T) {
	path := writeFile(t, ".env", "REQ_PRESENT=ok")
	err := Load(WithFiles(path), WithRequired("REQ_PRESENT", "REQ_MISSING"))
	t.Cleanup(func() { os.Unsetenv("REQ_PRESENT") })

	if err == nil {
		t.Fatal("expected MissingError, got nil")
	}
	if !errors.Is(err, ErrRequiredMissing) {
		t.Errorf("error %v does not wrap ErrRequiredMissing", err)
	}
	var me *MissingError
	if !errors.As(err, &me) {
		t.Fatalf("error %v is not a *MissingError", err)
	}
	if !reflect.DeepEqual(me.Keys, []string{"REQ_MISSING"}) {
		t.Errorf("missing keys = %v, want [REQ_MISSING]", me.Keys)
	}
}

func TestWithNoExpand(t *testing.T) {
	path := writeFile(t, ".env", "NE_BASE=/opt\nNE_PATH=${NE_BASE}/x")
	if err := Load(WithFiles(path), WithNoExpand()); err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() {
		os.Unsetenv("NE_BASE")
		os.Unsetenv("NE_PATH")
	})

	if got := os.Getenv("NE_PATH"); got != "${NE_BASE}/x" {
		t.Errorf("NE_PATH = %q, want literal ${NE_BASE}/x", got)
	}
}

func TestWithErrorHandler(t *testing.T) {
	path := writeFile(t, ".env", "1BAD=key\nGOOD_KEY=value")
	var captured error
	err := Load(WithFiles(path), WithErrorHandler(func(e error) { captured = e }))
	if err != nil {
		t.Fatalf("Load should not fail with an error handler: %v", err)
	}
	if captured == nil {
		t.Error("expected error handler to be invoked")
	}
}

func TestInterpolationFromOSEnv(t *testing.T) {
	t.Setenv("INTERP_HOST", "db.internal")
	got, err := Parse("URL=postgres://$INTERP_HOST/app")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got["URL"] != "postgres://db.internal/app" {
		t.Errorf("URL = %q, want postgres://db.internal/app", got["URL"])
	}
}

func TestMustLoadPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustLoad should panic on a missing required key")
		}
	}()
	MustLoad(WithFiles(filepath.Join(t.TempDir(), "nope.env")), WithRequired("DEFINITELY_MISSING_KEY"))
}

func TestGetters(t *testing.T) {
	t.Setenv("G_STR", "hello")
	t.Setenv("G_INT", "42")
	t.Setenv("G_INT64", "9000000000")
	t.Setenv("G_FLOAT", "3.14")
	t.Setenv("G_BOOL", "yes")
	t.Setenv("G_DUR", "1h30m")
	t.Setenv("G_SLICE", "a, b ,c")
	t.Setenv("G_MAP", "x=1,y=2")
	t.Setenv("G_BAD_INT", "notanumber")

	if got := Get("G_STR", "fallback"); got != "hello" {
		t.Errorf("Get = %q", got)
	}
	if got := Get("G_ABSENT", "fallback"); got != "fallback" {
		t.Errorf("Get fallback = %q", got)
	}
	if got := GetInt("G_INT", 0); got != 42 {
		t.Errorf("GetInt = %d", got)
	}
	if got := GetInt("G_BAD_INT", 7); got != 7 {
		t.Errorf("GetInt bad value = %d, want fallback 7", got)
	}
	if got := GetInt64("G_INT64", 0); got != 9000000000 {
		t.Errorf("GetInt64 = %d", got)
	}
	if got := GetFloat64("G_FLOAT", 0); got != 3.14 {
		t.Errorf("GetFloat64 = %v", got)
	}
	if got := GetBool("G_BOOL", false); got != true {
		t.Errorf("GetBool = %v", got)
	}
	if got := GetBool("G_ABSENT", true); got != true {
		t.Errorf("GetBool fallback = %v", got)
	}
	if got := GetDuration("G_DUR", 0); got != 90*time.Minute {
		t.Errorf("GetDuration = %v", got)
	}
	if got := GetSlice("G_SLICE", ",", nil); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("GetSlice = %#v", got)
	}
	if got := GetMap("G_MAP", ",", "=", nil); !reflect.DeepEqual(got, map[string]string{"x": "1", "y": "2"}) {
		t.Errorf("GetMap = %#v", got)
	}
}

func TestGetRequired(t *testing.T) {
	t.Setenv("GR_PRESENT", "value")
	if v, err := GetRequired("GR_PRESENT"); err != nil || v != "value" {
		t.Errorf("GetRequired present = %q, %v", v, err)
	}
	if _, err := GetRequired("GR_ABSENT"); !errors.Is(err, ErrRequiredMissing) {
		t.Errorf("GetRequired absent error = %v, want ErrRequiredMissing", err)
	}
}

func TestWatcherReloads(t *testing.T) {
	path := writeFile(t, ".env", "WATCH_KEY=initial")

	w := NewWatcher(20*time.Millisecond, WithFiles(path), WithOverride())
	if err := w.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer w.Stop()
	t.Cleanup(func() { os.Unsetenv("WATCH_KEY") })

	if got := os.Getenv("WATCH_KEY"); got != "initial" {
		t.Fatalf("initial WATCH_KEY = %q, want initial", got)
	}

	// Ensure a strictly newer mtime, then rewrite the file.
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte("WATCH_KEY=updated"), 0o600); err != nil {
		t.Fatalf("rewrite: %v", err)
	}

	deadline := time.After(2 * time.Second)
	for {
		if os.Getenv("WATCH_KEY") == "updated" {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("watcher did not reload; WATCH_KEY = %q", os.Getenv("WATCH_KEY"))
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestWatcherDoubleStartAndStop(t *testing.T) {
	path := writeFile(t, ".env", "WS_KEY=v")
	w := NewWatcher(50*time.Millisecond, WithFiles(path))
	if err := w.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := w.Start(); !errors.Is(err, ErrWatcherStarted) {
		t.Errorf("second Start error = %v, want ErrWatcherStarted", err)
	}
	w.Stop()
	w.Stop() // must not panic
}

func TestWatcherStopWithoutStart(t *testing.T) {
	w := NewWatcher(time.Second)
	w.Stop() // must be a no-op, not a deadlock or panic
}

func TestWatcherStartLoadError(t *testing.T) {
	// A directory cannot be read as an env file, so the initial load fails.
	w := NewWatcher(time.Second, WithFiles(t.TempDir()))
	if err := w.Start(); err == nil {
		t.Fatal("expected Start to fail on an unreadable env file")
	}
	// started must have been reset, so Stop is a safe no-op and Start can retry.
	w.Stop()
}

func TestLoadIOError(t *testing.T) {
	// Passing a directory path triggers a read error (not a missing-file skip).
	if err := Load(WithFiles(t.TempDir())); err == nil {
		t.Fatal("expected an I/O error when reading a directory as an env file")
	}
}

func TestRequiredAllPresent(t *testing.T) {
	path := writeFile(t, ".env", "RAP_A=1\nRAP_B=2")
	err := Load(WithFiles(path), WithRequired("RAP_A", "RAP_B"))
	t.Cleanup(func() {
		os.Unsetenv("RAP_A")
		os.Unsetenv("RAP_B")
	})
	if err != nil {
		t.Errorf("expected no error when all required keys present, got %v", err)
	}
}

func TestDoubleQuoteEscapes(t *testing.T) {
	// Exercises every escape arm including an unknown escape (\q kept verbatim).
	got, err := Parse(`K="a\nb\r\t\\\"\$x\q"`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := "a\nb\r\t\\\"$x\\q"
	if got["K"] != want {
		t.Errorf("K = %q, want %q", got["K"], want)
	}
}

func TestInterpolationInsideDoubleQuotes(t *testing.T) {
	got, err := Parse("BASE=/opt\n" + `VAL="${BASE}/data"`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got["VAL"] != "/opt/data" {
		t.Errorf("VAL = %q, want /opt/data", got["VAL"])
	}
}

func TestExpandEdgeCases(t *testing.T) {
	tests := []struct {
		name string
		src  string
		key  string
		want string
	}{
		{"lone dollar at end", "A=foo$", "A", "foo$"},
		{"dollar not a name", "A=$ x", "A", "$ x"},
		{"unclosed brace", "A=${UNCLOSED", "A", "${UNCLOSED"},
		{"default not used", "BASE=/o\nA=${BASE:-fb}", "A", "/o"},
		{"empty default", "A=${MISSING:-}", "A", ""},
		{"bare ref", "B=v\nA=$B", "A", "v"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.src)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got[tc.key] != tc.want {
				t.Errorf("%s = %q, want %q", tc.key, got[tc.key], tc.want)
			}
		})
	}
}

func TestGetterFallbacks(t *testing.T) {
	// Unset keys fall back.
	if GetInt("GF_ABSENT", 9) != 9 {
		t.Error("GetInt unset")
	}
	if GetInt64("GF_ABSENT", 9) != 9 {
		t.Error("GetInt64 unset")
	}
	if GetFloat64("GF_ABSENT", 1.5) != 1.5 {
		t.Error("GetFloat64 unset")
	}
	if GetDuration("GF_ABSENT", time.Second) != time.Second {
		t.Error("GetDuration unset")
	}
	if !reflect.DeepEqual(GetSlice("GF_ABSENT", ",", []string{"d"}), []string{"d"}) {
		t.Error("GetSlice unset")
	}
	if !reflect.DeepEqual(GetMap("GF_ABSENT", ",", "=", map[string]string{"d": "1"}), map[string]string{"d": "1"}) {
		t.Error("GetMap unset")
	}

	// Unparseable values fall back.
	t.Setenv("GF_BAD_I64", "x")
	t.Setenv("GF_BAD_F", "x")
	t.Setenv("GF_BAD_D", "x")
	t.Setenv("GF_BAD_BOOL", "maybe")
	t.Setenv("GF_NOPAIRS", "abc")
	t.Setenv("GF_EMPTY_PARTS", ",,")

	if GetInt64("GF_BAD_I64", 7) != 7 {
		t.Error("GetInt64 bad")
	}
	if GetFloat64("GF_BAD_F", 2.5) != 2.5 {
		t.Error("GetFloat64 bad")
	}
	if GetDuration("GF_BAD_D", time.Minute) != time.Minute {
		t.Error("GetDuration bad")
	}
	if GetBool("GF_BAD_BOOL", true) != true {
		t.Error("GetBool unrecognized -> fallback")
	}
	t.Setenv("GF_FALSE", "off")
	if GetBool("GF_FALSE", true) != false {
		t.Error("GetBool 'off' -> false")
	}
	if !reflect.DeepEqual(GetMap("GF_NOPAIRS", ",", "=", map[string]string{"d": "1"}), map[string]string{"d": "1"}) {
		t.Error("GetMap with no valid pairs -> fallback")
	}
	if got := GetSlice("GF_EMPTY_PARTS", ",", []string{"d"}); len(got) != 0 {
		t.Errorf("GetSlice all-empty parts = %#v, want empty slice", got)
	}
}

func TestExportEmptyKeyError(t *testing.T) {
	// With prefix "APP_", the key "APP_" strips to "" — os.Setenv rejects an
	// empty key, exercising the export error path.
	path := writeFile(t, ".env", "APP_=value")
	if err := Load(WithFiles(path), WithPrefix("APP_")); err == nil {
		t.Fatal("expected an error setting an empty environment key")
	}
}

func TestLoadOpenPermissionError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file permissions not enforced the same way on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permission checks")
	}
	path := writeFile(t, ".env", "X=1")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

	if err := Load(WithFiles(path)); err == nil {
		t.Fatal("expected a permission error opening an unreadable file")
	}
}

func TestWatcherChangeDetection(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.env")
	b := filepath.Join(dir, "b.env") // created later
	if err := os.WriteFile(a, []byte("A=1"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Long interval: we drive change detection directly, no background polling.
	w := NewWatcher(time.Hour, WithFiles(a, b))
	w.snapshotMtimes() // records a; b does not exist yet (os.Stat error -> skipped)

	if w.changed() {
		t.Fatal("changed() should be false before anything is modified")
	}

	// b appearing is a change (no prior mtime recorded for it).
	if err := os.WriteFile(b, []byte("B=2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !w.changed() {
		t.Fatal("changed() should be true after a new watched file appears")
	}
}

func TestErrorTypes(t *testing.T) {
	pe := &ParseError{File: "f.env", Line: 3, Msg: "bad"}
	if got, want := pe.Error(), "betterenv: parse error in f.env at line 3: bad"; got != want {
		t.Errorf("ParseError.Error() = %q, want %q", got, want)
	}
	if !errors.Is(pe, ErrInvalidSyntax) {
		t.Error("ParseError should wrap ErrInvalidSyntax")
	}

	peNoFile := &ParseError{Line: 5, Msg: "oops"}
	if got, want := peNoFile.Error(), "betterenv: parse error at line 5: oops"; got != want {
		t.Errorf("ParseError.Error() (no file) = %q, want %q", got, want)
	}

	me := &MissingError{Keys: []string{"A", "B"}}
	if !strings.Contains(me.Error(), "A") || !strings.Contains(me.Error(), "B") {
		t.Errorf("MissingError.Error() = %q, want it to list the keys", me.Error())
	}
	if !errors.Is(me, ErrRequiredMissing) {
		t.Error("MissingError should wrap ErrRequiredMissing")
	}
}
