package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"tcalendar/backend/internal/platform/clock"
)

const (
	fileDateLayout = "2006-01-02"
	dirMode        = 0o750
	fileMode       = 0o640
)

var fileNamePattern = regexp.MustCompile(`^tcalendar-(\d{4}-\d{2}-\d{2})\.log$`)

// DailyFileWriter는 UTC 날짜별 파일에 덧붙여 쓰고 날짜가 바뀌면 새 파일로 롤링한다(Q-272).
// 파일을 열 때마다 보존 기간이 지난 로그 파일을 지운다.
type DailyFileWriter struct {
	mu            sync.Mutex
	dir           string
	retentionDays int
	clk           clock.Clock
	file          *os.File
	date          string
	path          string
}

// NewDailyFileWriter는 dir을 만들고 오늘 파일을 열어 writer를 만든다.
func NewDailyFileWriter(dir string, retentionDays int, clk clock.Clock) (*DailyFileWriter, error) {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	w := &DailyFileWriter{dir: dir, retentionDays: retentionDays, clk: clk}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.rotateLocked(clk.Now().UTC()); err != nil {
		return nil, err
	}
	return w, nil
}

// Write는 p를 현재 UTC 날짜의 파일에 쓴다.
func (w *DailyFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clk.Now().UTC()
	if w.file == nil || now.Format(fileDateLayout) != w.date {
		if err := w.rotateLocked(now); err != nil {
			return 0, err
		}
	}
	return w.file.Write(p)
}

// CurrentPath는 현재 열린 파일 경로를 돌려준다.
func (w *DailyFileWriter) CurrentPath() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.path
}

// Close는 열린 파일을 닫는다.
func (w *DailyFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *DailyFileWriter) rotateLocked(now time.Time) error {
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.file = nil
			return fmt.Errorf("close log file: %w", err)
		}
		w.file = nil
	}
	date := now.Format(fileDateLayout)
	path := filepath.Join(w.dir, "tcalendar-"+date+".log")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	w.file, w.date, w.path = f, date, path
	w.purgeLocked(now)
	return nil
}

// purgeLocked는 파일명 날짜가 (오늘 - 보존 일수)보다 이른 로그 파일을 지운다.
// 지우기 실패는 로그 기록을 막지 않도록 무시한다.
func (w *DailyFileWriter) purgeLocked(now time.Time) {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return
	}
	today, _ := time.Parse(fileDateLayout, now.Format(fileDateLayout))
	cutoff := today.AddDate(0, 0, -w.retentionDays)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := fileNamePattern.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		d, err := time.Parse(fileDateLayout, m[1])
		if err != nil || !d.Before(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(w.dir, e.Name()))
	}
}
