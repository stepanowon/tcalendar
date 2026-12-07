package forbiddenfiles_test

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"

	"tcalendar/scripts/internal/forbiddenfiles"
)

func paths(vs []forbiddenfiles.Violation) []string {
	out := []string{}
	for _, v := range vs {
		out = append(out, v.Path)
	}
	return out
}

func file() *fstest.MapFile { return &fstest.MapFile{Data: []byte("x")} }

func TestCheck_DEP10_Forbidden(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{"루트 route.ts", []string{"route.ts"}, []string{"route.ts"}},
		{"route.js·tsx", []string{"app/a/route.js", "app/b/route.tsx"}, []string{"app/a/route.js", "app/b/route.tsx"}},
		{"app/api/x/route.ts", []string{"app/api/x/route.ts"}, []string{"app/api/x/route.ts"}},
		{"middleware.ts", []string{"middleware.ts"}, []string{"middleware.ts"}},
		{"proxy.ts", []string{"proxy.ts"}, []string{"proxy.ts"}},
		{"app 아래 middleware.js", []string{"app/middleware.js"}, []string{"app/middleware.js"}},
		{"동적 세그먼트", []string{"app/[id]/page.tsx"}, []string{"app/[id]"}},
		{"catch-all", []string{"app/[...slug]/page.tsx"}, []string{"app/[...slug]"}},
		{"선택적 catch-all", []string{"app/[[...slug]]/page.tsx"}, []string{"app/[[...slug]]"}},
		{"[ 가 들어간 파일", []string{"app/x/[id].tsx"}, []string{"app/x/[id].tsx"}},
		{"동적 디렉터리 하위는 한 번만", []string{"app/[id]/edit/[tab]/page.tsx", "app/[id]/page.tsx"}, []string{"app/[id]"}},
		{"정상 트리", []string{
			"app/layout.tsx", "app/(member)/schedules/page.tsx", "app/(public)/login/page.tsx",
			"features/schedule/index.ts", "shared/api/generated/schema.d.ts",
			"features/x/proxy.ts", "shared/route-utils.ts", "shared/routes.ts", "middleware-notes.md",
		}, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := fstest.MapFS{}
			for _, f := range tc.files {
				m[f] = file()
			}
			got, err := forbiddenfiles.Check(m)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(paths(got), tc.want) {
				t.Fatalf("got %v, want %v", paths(got), tc.want)
			}
			for _, v := range got {
				if v.Reason == "" || v.String() != v.Path+": "+v.Reason {
					t.Errorf("사유·문자열 형식 오류: %+v", v)
				}
			}
		})
	}
}

func TestCheck_DEP10_SortedByPath(t *testing.T) {
	m := fstest.MapFS{
		"proxy.ts":          file(),
		"app/z/route.ts":    file(),
		"app/[id]/page.tsx": file(),
		"app/a/route.ts":    file(),
		"app/layout.tsx":    file(),
	}
	got, err := forbiddenfiles.Check(m)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"app/[id]", "app/a/route.ts", "app/z/route.ts", "proxy.ts"}
	if !reflect.DeepEqual(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
}

type errFS struct{ fs.FS }

func (errFS) Open(string) (fs.File, error) { return nil, errors.New("boom") }

func TestCheck_DEP10_IOError(t *testing.T) {
	if _, err := forbiddenfiles.Check(errFS{}); err == nil {
		t.Fatal("오류가 와야 한다")
	}
}
