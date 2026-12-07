package postgres_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 다른 컨텍스트의 패키지 경로 접두사. 컨텍스트 방향은 sharing → schedule → member 한 방향이다(DEP-01).
var otherContexts = []string{
	"tcalendar/backend/internal/schedule",
	"tcalendar/backend/internal/sharing",
}

func TestMemberAdapterPostgres_DEP04_DEP06_DoesNotImportOtherContexts(t *testing.T) {
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			for _, banned := range otherContexts {
				if imp == banned || strings.HasPrefix(imp, banned+"/") {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("DEP-04: %s가 다른 컨텍스트 %q를 가져온다", filepath.ToSlash(rel), imp)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("검사한 비시험 .go 파일이 없다")
	}
}
