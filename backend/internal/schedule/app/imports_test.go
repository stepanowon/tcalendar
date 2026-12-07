// DEP-03 import 검사(BE-25 완료 조건 2). member 조회 포트(OwnerProfiles)의 member/api 호출은
// schedule/adapter/member에만 있고, schedule/app은 member/api의 이벤트 타입만 쓴다.
// 이 시험은 소스를 go/parser로 읽으므로 DB가 필요 없다. depguard(golangci-lint)와 같은 규칙을 시험으로도 지킨다.
// 이 시험은 postgres 패키지가 아니라 검사 대상인 schedule/app 패키지에 둔다.
package app_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const impMemberAPI = "tcalendar/backend/internal/member/api"

// impRefs는 한 파일이 member/api를 어떻게 쓰는지다.
type impRefs struct {
	imported bool
	// dot은 점(.) import다. 쓰는 이름을 따질 수 없어 항상 위반이다.
	dot bool
	// blank는 빈(_) import다.
	blank bool
	// names는 member/api 패키지에서 가져다 쓴 이름이다(중복 없이 정렬).
	names []string
}

// impScan은 소스의 member/api 사용을 읽는다.
func impScan(t *testing.T, filename string, src any) impRefs {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		t.Fatalf("%s 해석 실패: %v", filename, err)
	}
	var r impRefs
	local := ""
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != impMemberAPI {
			continue
		}
		r.imported = true
		local = "api" // 패키지 이름
		if imp.Name != nil {
			switch imp.Name.Name {
			case ".":
				r.dot = true
			case "_":
				r.blank = true
			default:
				local = imp.Name.Name
			}
		}
	}
	if !r.imported || r.dot || r.blank {
		return r
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == local && id.Obj == nil {
			r.names = append(r.names, sel.Sel.Name)
		}
		return true
	})
	slices.Sort(r.names)
	r.names = slices.Compact(r.names)
	return r
}

// impEventTypes는 member/api/events.go가 선언한 이벤트 타입 이름이다.
func impEventTypes(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join("..", "..", "member", "api", "events.go"), nil, 0)
	if err != nil {
		t.Fatalf("events.go 해석 실패: %v", err)
	}
	var names []string
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, s := range gd.Specs {
			names = append(names, s.(*ast.TypeSpec).Name.Name)
		}
	}
	return names
}

// impProductionFiles는 root 아래 시험이 아닌 .go 파일을 root 기준 상대 경로(슬래시)로 모은다.
func impProductionFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("%s 순회 실패: %v", root, err)
	}
	return files
}

func TestImportScan_DEP03_DetectsViolations(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want impRefs
	}{
		{"가져오지 않음", "package p\nimport \"time\"\nvar _ = time.UTC\n", impRefs{}},
		{"조회 인터페이스 사용", "package p\nimport memberapi \"" + impMemberAPI + "\"\nvar _ memberapi.Lookup\nvar _ memberapi.TimeZoneInfo\n",
			impRefs{imported: true, names: []string{"Lookup", "TimeZoneInfo"}}},
		{"기본 이름(api)으로 이벤트 사용", "package p\nimport \"" + impMemberAPI + "\"\nvar _ api.MemberActivated\nvar _ api.MemberActivated\n",
			impRefs{imported: true, names: []string{"MemberActivated"}}},
		{"점 import", "package p\nimport . \"" + impMemberAPI + "\"\nvar _ Lookup\n", impRefs{imported: true, dot: true}},
		{"빈 import", "package p\nimport _ \"" + impMemberAPI + "\"\n", impRefs{imported: true, blank: true}},
		{"지역 변수 api는 패키지 사용이 아니다", "package p\nimport memberapi \"" + impMemberAPI + "\"\nvar _ memberapi.MemberWithdrawn\nfunc f(memberapi struct{ Lookup int }) int { return memberapi.Lookup }\n",
			impRefs{imported: true, names: []string{"MemberWithdrawn"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := impScan(t, "x.go", c.src)
			if got.imported != c.want.imported || got.dot != c.want.dot || got.blank != c.want.blank || !slices.Equal(got.names, c.want.names) {
				t.Errorf("검사 결과 = %+v, 기대 %+v", got, c.want)
			}
		})
	}
}

func TestImports_DEP03_AppUsesOnlyMemberEventTypes(t *testing.T) {
	events := impEventTypes(t)
	for _, want := range []string{"MemberActivated", "MemberWithdrawn", "MemberTimeZoneChanged"} {
		if !slices.Contains(events, want) {
			t.Fatalf("member/api 이벤트 타입 목록 %v에 %s가 없다", events, want)
		}
	}
	for _, notEvent := range []string{"Lookup", "TimeZoneInfo", "MemberName", "ActiveMember", "ErrMemberNotFound"} {
		if slices.Contains(events, notEvent) {
			t.Fatalf("%s는 이벤트 타입이 아니다(조회 파사드)", notEvent)
		}
	}

	files := impProductionFiles(t, ".")
	usesEvent := false
	for _, file := range files {
		if strings.Contains(file, "/") {
			t.Errorf("schedule/app 하위 패키지 %s는 검사 범위 밖이다. 검사를 넓히자", file)
			continue
		}
		r := impScan(t, file, nil)
		switch {
		case r.dot:
			t.Errorf("%s: member/api를 점(.)으로 가져온다. 쓰는 이름을 검사할 수 없다", file)
		case r.blank:
			t.Errorf("%s: member/api를 빈 import로 가져온다", file)
		}
		for _, name := range r.names {
			if !slices.Contains(events, name) {
				t.Errorf("%s: member/api의 %s를 쓴다. schedule/app은 이벤트 타입(%v)만 쓴다. 조회는 OwnerProfiles 포트를 거친다(DEP-03)", file, name, events)
				continue
			}
			usesEvent = true
		}
	}
	if !usesEvent {
		t.Errorf("schedule/app이 member/api 이벤트 타입을 하나도 쓰지 않는다. 검사 대상이 맞는지 확인한다(category_subscribers.go)")
	}
}

func TestImports_DEP03_OnlyAdapterMemberCallsMemberLookup(t *testing.T) {
	const root = ".." // internal/schedule
	files := impProductionFiles(t, root)
	if len(files) < 10 {
		t.Fatalf("schedule 아래 소스가 %d개뿐이다. 경로가 맞는지 확인한다", len(files))
	}

	lookupInAdapter := false
	for _, file := range files {
		r := impScan(t, filepath.Join(root, filepath.FromSlash(file)), nil)
		if !r.imported {
			continue
		}
		switch {
		case strings.HasPrefix(file, "adapter/member/"):
			if slices.Contains(r.names, "Lookup") {
				lookupInAdapter = true
			}
		case strings.HasPrefix(file, "app/"):
			// 이벤트 타입만 허용. TestImports_DEP03_AppUsesOnlyMemberEventTypes가 이름까지 검사한다.
		default:
			t.Errorf("%s: member/api를 가져온다. member/api 조회는 schedule/adapter/member에서만 호출한다(DEP-03, 이벤트 타입은 app만)", file)
		}
	}
	if !lookupInAdapter {
		t.Errorf("schedule/adapter/member가 memberapi.Lookup을 쓰지 않는다. 포트 구현 위치가 바뀌었는지 확인한다")
	}
}
