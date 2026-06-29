package betterenv

import (
	"errors"
	"os"
	"sync"
	"time"
)

// ErrWatcherStarted is returned by Watcher.Start when the watcher is already
// running.
var ErrWatcherStarted = errors.New("betterenv: watcher already started")

// Watcher reloads env files automatically when they change on disk. It detects
// changes by polling modification times, so it has no platform-specific
// dependencies and works identically everywhere.
//
// A Watcher is safe for concurrent use. The zero value is not usable; create
// one with NewWatcher.
type Watcher struct {
	opts     Options
	interval time.Duration

	mu       sync.Mutex
	started  bool
	mtimes   map[string]time.Time
	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{}
}

// NewWatcher returns a Watcher that reloads the configured files (".env" by
// default) every interval. It accepts the same options as Load.
func NewWatcher(interval time.Duration, opts ...Option) *Watcher {
	return &Watcher{
		opts:     newOptions(opts...),
		interval: interval,
		mtimes:   make(map[string]time.Time),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// Start performs an initial synchronous load and then begins polling in a
// background goroutine. It returns ErrWatcherStarted if called more than once,
// or the load error if the initial load fails (in which case no goroutine is
// started and the watcher may be started again).
func (w *Watcher) Start() error {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return ErrWatcherStarted
	}
	w.started = true
	w.mu.Unlock()

	l := &loader{opts: w.opts}
	if err := l.load(); err != nil {
		w.mu.Lock()
		w.started = false
		w.mu.Unlock()
		return err
	}
	w.snapshotMtimes()

	go w.poll(l)
	return nil
}

// Stop shuts down the background goroutine and blocks until it has exited. It
// is safe to call multiple times and is a no-op if Start was never called.
func (w *Watcher) Stop() {
	w.mu.Lock()
	started := w.started
	w.mu.Unlock()
	if !started {
		return
	}
	w.stopOnce.Do(func() { close(w.stop) })
	<-w.done
}

// poll runs the change-detection loop until Stop is called.
func (w *Watcher) poll(l *loader) {
	defer close(w.done)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			if w.changed() {
				_ = l.load()
				w.snapshotMtimes()
			}
		}
	}
}

// snapshotMtimes records the current modification time of every watched file.
func (w *Watcher) snapshotMtimes() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, f := range w.opts.Files {
		if info, err := os.Stat(f); err == nil {
			w.mtimes[f] = info.ModTime()
		}
	}
}

// changed reports whether any watched file has a newer modification time than
// the last snapshot (or has appeared since).
func (w *Watcher) changed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, f := range w.opts.Files {
		info, err := os.Stat(f)
		if err != nil {
			continue
		}
		if prev, ok := w.mtimes[f]; !ok || info.ModTime().After(prev) {
			return true
		}
	}
	return false
}
