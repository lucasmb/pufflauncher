package library

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// OpenLog sends slog output to <cache>/pufflauncher.log. The previous log is kept as
// pufflauncher.log.1 once it passes 5 MB. PUFFLAUNCHER_LOG=debug logs more detail.
func OpenLog(cache string, mirror io.Writer) (*os.File, error) {
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, err
	}
	p := filepath.Join(cache, "pufflauncher.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 5<<20 {
		os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("PUFFLAUNCHER_LOG"), "debug") {
		level = slog.LevelDebug
	}
	var w io.Writer = f
	if mirror != nil {
		w = io.MultiWriter(f, mirror)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level})))
	return f, nil
}
