package logging_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/config"
	"tcalendar/backend/internal/platform/logging"
)

var day = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func touch(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNew_Q272_Development_WritesJSONToStdout(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	lg, closer, err := logging.New(logging.Options{Env: config.EnvDevelopment, Dir: dir, RetentionDays: 30}, clock.NewFixed(day), &out)
	if err != nil {
		t.Fatal(err)
	}
	lg.Info("hello dev", "request_id", "r-1")
	if err := closer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &rec); err != nil {
		t.Fatalf("stdout is not one JSON line: %q: %v", out.String(), err)
	}
	if rec["msg"] != "hello dev" || rec["level"] != "INFO" || rec["request_id"] != "r-1" {
		t.Fatalf("unexpected record: %v", rec)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("development must not create log files, got %d", len(entries))
	}
}

func TestNew_OPS06_Production_WritesDailyFile(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	lg, closer, err := logging.New(logging.Options{Env: config.EnvProduction, Dir: dir, RetentionDays: 30}, clock.NewFixed(day), &out)
	if err != nil {
		t.Fatal(err)
	}
	lg.Warn("hello prod", "k", "v")
	if err := closer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("production must not write to stdout: %q", out.String())
	}
	content := readFile(t, filepath.Join(dir, "tcalendar-2026-12-06.log"))
	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace([]byte(content)), &rec); err != nil {
		t.Fatalf("file line is not JSON: %q: %v", content, err)
	}
	if rec["msg"] != "hello prod" || rec["level"] != "WARN" || rec["k"] != "v" {
		t.Fatalf("unexpected record: %v", rec)
	}
}

func TestNew_OPS06_Production_DirIsFile_Error(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := logging.New(logging.Options{Env: config.EnvProduction, Dir: filepath.Join(blocker, "logs"), RetentionDays: 30}, clock.NewFixed(day), &bytes.Buffer{})
	if err == nil {
		t.Fatal("want error when log dir cannot be created")
	}
}

func TestDailyFileWriter_OPS06_CreatesDirAndFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b", "logs")
	w, err := logging.NewDailyFileWriter(dir, 30, clock.NewFixed(day))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	want := filepath.Join(dir, "tcalendar-2026-12-06.log")
	if w.CurrentPath() != want {
		t.Fatalf("CurrentPath = %q, want %q", w.CurrentPath(), want)
	}
	if !exists(dir, "tcalendar-2026-12-06.log") {
		t.Fatal("log file not created")
	}
}

func TestDailyFileWriter_OPS06_AppendsToExistingFile(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "tcalendar-2026-12-06.log")
	w, err := logging.NewDailyFileWriter(dir, 30, clock.NewFixed(day))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, w.CurrentPath()); got != "old\nnew\n" {
		t.Fatalf("content = %q", got)
	}
}

func TestDailyFileWriter_Q272_FileNameUsesUTCDate(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		seoul = time.FixedZone("KST", 9*3600)
	}
	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		{"KST 2027-01-01 08:00은 UTC 2026-12-31", time.Date(2027, 1, 1, 8, 0, 0, 0, seoul), "tcalendar-2026-12-31.log"},
		{"KST 2027-01-01 09:00은 UTC 2027-01-01 00:00", time.Date(2027, 1, 1, 9, 0, 0, 0, seoul), "tcalendar-2027-01-01.log"},
		{"UTC 그대로", time.Date(2026, 12, 6, 23, 59, 59, 0, time.UTC), "tcalendar-2026-12-06.log"},
		{"음수 오프셋 -05:00 2026-12-31 20:00은 UTC 2027-01-01", time.Date(2026, 12, 31, 20, 0, 0, 0, time.FixedZone("EST", -5*3600)), "tcalendar-2027-01-01.log"},
	}
	for _, tt := range tests {
		t.Run("Q-272 "+tt.name, func(t *testing.T) {
			dir := t.TempDir()
			w, err := logging.NewDailyFileWriter(dir, 30, clock.NewFixed(tt.now))
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if got := filepath.Base(w.CurrentPath()); got != tt.want {
				t.Fatalf("file = %q, want %q", got, tt.want)
			}
			if _, err := w.Write([]byte("x\n")); err != nil {
				t.Fatal(err)
			}
			if !exists(dir, tt.want) {
				t.Fatalf("%s not on disk", tt.want)
			}
		})
	}
}

func TestDailyFileWriter_Q272_RollsOnUTCDateChange(t *testing.T) {
	dir := t.TempDir()
	clk := clock.NewFixed(time.Date(2026, 12, 6, 23, 0, 0, 0, time.UTC))
	w, err := logging.NewDailyFileWriter(dir, 30, clk)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	first := w.CurrentPath()
	if _, err := w.Write([]byte("day1\n")); err != nil {
		t.Fatal(err)
	}

	// 같은 날: 롤링 없음
	clk.Advance(30 * time.Minute)
	if _, err := w.Write([]byte("day1-b\n")); err != nil {
		t.Fatal(err)
	}
	if w.CurrentPath() != first {
		t.Fatalf("rolled within same day: %q", w.CurrentPath())
	}

	// 다음 날: 새 파일
	clk.Advance(time.Hour)
	if _, err := w.Write([]byte("day2\n")); err != nil {
		t.Fatal(err)
	}
	second := w.CurrentPath()
	if filepath.Base(second) != "tcalendar-2026-12-07.log" {
		t.Fatalf("second = %q", second)
	}
	if got := readFile(t, first); got != "day1\nday1-b\n" {
		t.Fatalf("first file = %q", got)
	}
	if got := readFile(t, second); got != "day2\n" {
		t.Fatalf("second file = %q", got)
	}
}

func TestDailyFileWriter_OPS06_RetentionOnCreate(t *testing.T) {
	today := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	// today-30d = 2026-11-06
	tests := []struct {
		name     string
		file     string
		wantKept bool
	}{
		{"31일 전은 삭제", "tcalendar-2026-11-05.log", false},
		{"훨씬 오래된 파일은 삭제", "tcalendar-2020-01-01.log", false},
		{"정확히 30일 전은 유지", "tcalendar-2026-11-06.log", true},
		{"29일 전은 유지", "tcalendar-2026-11-07.log", true},
		{"어제는 유지", "tcalendar-2026-12-05.log", true},
		{"미래 날짜는 유지", "tcalendar-2027-01-01.log", true},
		{"패턴이 다른 오래된 파일은 유지", "other-2020-01-01.log", true},
		{"확장자가 다른 파일은 유지", "tcalendar-2020-01-01.log.bak", true},
		{"날짜 형식이 아닌 파일은 유지", "tcalendar-old.log", true},
		{"자릿수가 다른 날짜는 유지", "tcalendar-2020-1-1.log", true},
		{"없는 날짜는 유지", "tcalendar-2020-13-45.log", true},
	}
	dir := t.TempDir()
	for _, tt := range tests {
		touch(t, dir, tt.file)
	}
	if err := os.Mkdir(filepath.Join(dir, "tcalendar-2020-02-02.log"), 0o700); err != nil {
		t.Fatal(err)
	}
	w, err := logging.NewDailyFileWriter(dir, 30, clock.NewFixed(today))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, tt := range tests {
		t.Run("OPS-06 "+tt.name, func(t *testing.T) {
			if got := exists(dir, tt.file); got != tt.wantKept {
				t.Fatalf("exists(%s) = %v, want %v", tt.file, got, tt.wantKept)
			}
		})
	}
}

func TestDailyFileWriter_OPS06_RetentionConfigurable(t *testing.T) {
	tests := []struct {
		retention int
		file      string
		wantKept  bool
	}{
		{7, "tcalendar-2026-11-28.log", false}, // 8일 전
		{7, "tcalendar-2026-11-29.log", true},  // 7일 전
		{1, "tcalendar-2026-12-04.log", false}, // 2일 전
		{1, "tcalendar-2026-12-05.log", true},  // 1일 전
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("OPS-06 보존 %d일 %s", tt.retention, tt.file), func(t *testing.T) {
			dir := t.TempDir()
			touch(t, dir, tt.file)
			w, err := logging.NewDailyFileWriter(dir, tt.retention, clock.NewFixed(day))
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if got := exists(dir, tt.file); got != tt.wantKept {
				t.Fatalf("kept = %v, want %v", got, tt.wantKept)
			}
		})
	}
}

func TestDailyFileWriter_OPS06_RetentionOnRoll(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "tcalendar-2026-11-06.log") // 오늘(12-06) 기준 정확히 30일 전
	touch(t, dir, "tcalendar-2026-11-07.log")
	touch(t, dir, "notes.txt")
	clk := clock.NewFixed(day)
	w, err := logging.NewDailyFileWriter(dir, 30, clk)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if !exists(dir, "tcalendar-2026-11-06.log") {
		t.Fatal("30일 전 파일은 생성 시점에 유지되어야 한다")
	}
	clk.Advance(24 * time.Hour)
	if _, err := w.Write([]byte("x\n")); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "tcalendar-2026-11-06.log") {
		t.Fatal("롤링 후 31일 전이 된 파일은 삭제되어야 한다")
	}
	if !exists(dir, "tcalendar-2026-11-07.log") {
		t.Fatal("30일 전 파일은 유지되어야 한다")
	}
	if !exists(dir, "notes.txt") {
		t.Fatal("다른 이름의 파일은 유지되어야 한다")
	}
	if !exists(dir, "tcalendar-2026-12-06.log") || !exists(dir, "tcalendar-2026-12-07.log") {
		t.Fatal("현재·이전 날짜 파일은 유지되어야 한다")
	}
}

func TestDailyFileWriter_OPS06_DirIsFile_Error(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := logging.NewDailyFileWriter(blocker, 30, clock.NewFixed(day)); err == nil {
		t.Fatal("want error when dir is a regular file")
	}
}

func TestDailyFileWriter_OPS06_RollFailureReturnsError(t *testing.T) {
	dir := t.TempDir()
	clk := clock.NewFixed(day)
	w, err := logging.NewDailyFileWriter(dir, 30, clk)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	// 다음 날 파일 이름을 디렉터리로 선점해 열기를 실패시킨다.
	if err := os.Mkdir(filepath.Join(dir, "tcalendar-2026-12-07.log"), 0o700); err != nil {
		t.Fatal(err)
	}
	clk.Advance(24 * time.Hour)
	if _, err := w.Write([]byte("x\n")); err == nil {
		t.Fatal("want error when rolled file cannot be opened")
	}
}

func TestDailyFileWriter_OPS06_Close(t *testing.T) {
	dir := t.TempDir()
	w, err := logging.NewDailyFileWriter(dir, 30, clock.NewFixed(day))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("before\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := readFile(t, w.CurrentPath()); got != "before\n" {
		t.Fatalf("content = %q", got)
	}
	t.Run("OPS-06 Close 후 Write는 패닉하지 않고 이전 내용을 훼손하지 않는다", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic: %v", r)
			}
		}()
		_, _ = w.Write([]byte("after\n")) // 오류 반환 또는 다시 열기 모두 허용
		if got := readFile(t, w.CurrentPath()); !strings.HasPrefix(got, "before\n") {
			t.Fatalf("earlier content damaged: %q", got)
		}
	})
	t.Run("OPS-06 Close 두 번은 패닉하지 않는다", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic: %v", r)
			}
		}()
		_ = w.Close()
	})
}

func TestDailyFileWriter_OPS06_ConcurrentWritesKeepEveryLine(t *testing.T) {
	dir := t.TempDir()
	w, err := logging.NewDailyFileWriter(dir, 30, clock.NewFixed(day))
	if err != nil {
		t.Fatal(err)
	}
	const goroutines, perG = 20, 50
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perG; i++ {
				line := fmt.Sprintf("g%02d-i%03d-%s\n", g, i, strings.Repeat("x", 64))
				if n, err := w.Write([]byte(line)); err != nil || n != len(line) {
					t.Errorf("write: n=%d err=%v", n, err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(w.CurrentPath())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := sc.Text()
		if len(l) != len("g00-i000-")+64 {
			t.Fatalf("interleaved/corrupt line: %q", l)
		}
		seen[l] = true
	}
	if len(seen) != goroutines*perG {
		t.Fatalf("lines = %d, want %d", len(seen), goroutines*perG)
	}
}
