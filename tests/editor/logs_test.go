package editor_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	. "github.com/Hi-kue/nordo/internal/editor"
)

func TestParseKeep(t *testing.T) {
	for in, want := range map[string]time.Duration{"1d": 24 * time.Hour, "30d": 720 * time.Hour, "12h": 12 * time.Hour} {
		d, forever, err := ParseKeep(in)
		eq(t, err, nil)
		eq(t, forever, false)
		eq(t, d, want)
	}
	_, forever, err := ParseKeep("forever")
	eq(t, err, nil)
	eq(t, forever, true)
	for _, bad := range []string{"", "bogus", "-1d", "0d", "d", "1.5d", "999999999999d"} {
		if _, _, err := ParseKeep(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

func TestCleanLogs(t *testing.T) {
	now := time.Now()
	for keep, wantOld := range map[string]bool{"1d": false, "7d": true, "forever": true} {
		dir := t.TempDir()
		add := func(name string, age time.Duration) string {
			p := filepath.Join(dir, name)
			os.WriteFile(p, nil, 0o644)
			os.Chtimes(p, now.Add(-age), now.Add(-age))
			return p
		}
		exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
		old, fresh, other := add("old.log", 48*time.Hour), add("new.log", time.Hour), add("notes.txt", 480*time.Hour)
		if err := CleanLogsIfDue(dir, keep, now); err != nil {
			t.Fatal(err)
		}
		eq(t, exists(old), wantOld)
		eq(t, exists(fresh), true)
		eq(t, exists(other), true)

		// Not due again until a day has passed.
		again := add("again.log", 48*time.Hour)
		CleanLogsIfDue(dir, keep, now.Add(time.Hour))
		eq(t, exists(again), true)
		CleanLogsIfDue(dir, keep, now.Add(25*time.Hour))
		eq(t, exists(again), wantOld)
	}
	eq(t, CleanLogsIfDue(filepath.Join(t.TempDir(), "none"), "1d", now), nil)
}
