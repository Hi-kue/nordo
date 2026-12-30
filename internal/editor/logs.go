package editor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const day = 24 * time.Hour

// DefaultStateDir is where Nordo keeps what it writes for itself:
// ~/.local/state/nordo.
func DefaultStateDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}
	return filepath.Join(home, ".local", "state", "nordo")
}

// createLog makes a new log file named after the macro and the time.
func createLog(dir, macro string, now time.Time) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	safe := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return '_'
		}
		return r
	}, macro)
	base := filepath.Join(dir, safe+"-"+now.Format("20060102-150405"))
	for i := 1; ; i++ {
		name := base + ".log"
		if i > 1 { // more than one run in the same second
			name = fmt.Sprintf("%s-%d.log", base, i)
		}
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if !errors.Is(err, fs.ErrExist) {
			return f, err
		}
	}
}

// ParseKeep reads the log_keep option: a number of days such as "7d", a Go
// duration such as "12h", or "forever".
func ParseKeep(s string) (keep time.Duration, forever bool, err error) {
	if s == "forever" {
		return 0, true, nil
	}
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, aerr := strconv.Atoi(days)
		if err = aerr; n > 36500 {
			err = strconv.ErrRange
		}
		keep = time.Duration(n) * day
	} else {
		keep, err = time.ParseDuration(s)
	}
	if err != nil || keep <= 0 {
		return 0, false, fmt.Errorf(`log_keep is %q; use a time like "7d", or "forever"`, s)
	}
	return keep, false, nil
}

// CleanLogsIfDue deletes logs older than keep, at most once a day.
func CleanLogsIfDue(dir, keep string, now time.Time) error {
	age, forever, err := ParseKeep(keep)
	if err != nil || forever {
		return err
	}
	marker := filepath.Join(dir, ".last-clean")
	if st, err := os.Stat(marker); err == nil && now.Sub(st.ModTime()) < day {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || filepath.Ext(entry.Name()) != ".log" {
			continue
		}
		if now.Sub(info.ModTime()) > age {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		return err
	}
	return os.Chtimes(marker, now, now)
}
