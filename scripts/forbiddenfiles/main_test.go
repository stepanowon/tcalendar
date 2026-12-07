package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkfile(t *testing.T, root, rel string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRun_DEP10_Violation(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "frontend/src/app/zz/route.ts")
	mkfile(t, root, "frontend/src/app/layout.tsx")
	t.Chdir(root)
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 1 {
		t.Fatalf("code=%d", code)
	}
	if !strings.HasPrefix(out.String(), "frontend/src/app/zz/route.ts: ") {
		t.Fatalf("out=%q", out.String())
	}
	if !strings.Contains(errb.String(), "1 violation") {
		t.Fatalf("err=%q", errb.String())
	}
}

func TestRun_DEP10_Clean(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "frontend/src/app/layout.tsx")
	t.Chdir(root)
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 0 || out.Len() != 0 {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
}

func TestRun_DEP10_MissingSrc(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 2 || errb.Len() == 0 {
		t.Fatalf("code=%d err=%q", code, errb.String())
	}
}

func TestRun_DEP10_RealRepository(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	var out, errb bytes.Buffer
	if code := run(&out, &errb); code != 0 {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}
