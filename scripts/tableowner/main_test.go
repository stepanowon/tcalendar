package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupRepo는 임시 저장소 루트를 만들고 그곳으로 이동한다(run은 작업 디렉터리 기준 상대 경로를 쓴다).
func setupRepo(t *testing.T, files map[string]string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(queriesDir))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
}

func TestRun_DEP04_Violation(t *testing.T) {
	setupRepo(t, map[string]string{
		"schedule.sql": "-- name: Bad :one\nSELECT * FROM members;\n",
	})
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if !strings.Contains(out.String(), "schedule.sql:Bad: members (not owned)") {
		t.Errorf("stdout = %q", out.String())
	}
	if !strings.Contains(errb.String(), "1 violation") {
		t.Errorf("stderr = %q", errb.String())
	}
}

func TestRun_DEP04_Clean(t *testing.T) {
	setupRepo(t, map[string]string{
		"member.sql":      "-- name: Get :one\nSELECT * FROM members;\n",
		"consistency.sql": "-- name: C2 :many\nSELECT 1 FROM members JOIN categories ON true;\n",
	})
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 0 {
		t.Fatalf("code = %d, out=%q err=%q", code, out.String(), errb.String())
	}
	if out.Len() != 0 || errb.Len() != 0 {
		t.Errorf("출력이 있다: %q %q", out.String(), errb.String())
	}
}

func TestRun_DEP04_MissingDir(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if !strings.Contains(errb.String(), "tableowner:") {
		t.Errorf("stderr = %q", errb.String())
	}
}

func TestRun_DEP04_RealRepository(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(wd, "..", ".."))
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 0 {
		t.Fatalf("code = %d, out=%q err=%q", code, out.String(), errb.String())
	}
}
