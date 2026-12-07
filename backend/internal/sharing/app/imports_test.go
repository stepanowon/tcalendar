// DEP-01·DEP-03 import 검사(BE-34 완료 조건 1). sharing은 다른 컨텍스트를 api로만 가져오고, 조회 파사드 호출은
// sharing/adapter/member(member/api)와 sharing/adapter/schedule(schedule/api)에만 있다. sharing/app은 파사드 인터페이스를 쓰지 않고
// 자기 포트만 쓴다. 소스를 go/parser로 읽으므로 DB가 필요 없다. depguard(golangci-lint)와 같은 규칙을 시험으로도 지킨다.
// 이 시험은 검사 대상인 sharing/app 패키지에 둔다.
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

const (
	impRoot      = "tcalendar/backend/internal/"
	impMemberAPI = impRoot + "member/api"
	impSchedAPI  = impRoot + "schedule/api"
)

// impFile은 시험이 아닌 소스 1개의 import 정보다.
type impFile struct {
	rel     string            // internal/sharing 기준 슬래시 경로
	imports map[string]string // import 경로 → 지역 이름("" = 기본)
	// used는 import 경로별로 가져다 쓴 패키지 이름(selector)이다.
	used map[string][]string
}

func impParse(t *testing.T, filename string, src any) impFile {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, 0)
	if err != nil {
		t.Fatalf("%s 해석 실패: %v", filename, err)
	}
	out := impFile{rel: filename, imports: map[string]string{}, used: map[string][]string{}}
	local := map[string]string{} // 지역 이름 → import 경로
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatalf("%s: import 경로 해석 실패: %v", filename, err)
		}
		name := ""
		if imp.Name != nil {
			name = imp.Name.Name
		}
		out.imports[path] = name
		if name == "" {
			name = path[strings.LastIndex(path, "/")+1:]
		}
		local[name] = path
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
			if path, ok := local[id.Name]; ok {
				out.used[path] = append(out.used[path], sel.Sel.Name)
			}
		}
		return true
	})
	return out
}

// impSharingFiles는 internal/sharing 아래 시험이 아닌 .go 파일을 읽는다.
func impSharingFiles(t *testing.T) []impFile {
	t.Helper()
	const root = ".." // internal/sharing
	var files []impFile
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
		f := impParse(t, path, nil)
		f.rel = filepath.ToSlash(rel)
		files = append(files, f)
		return nil
	})
	if err != nil {
		t.Fatalf("%s 순회 실패: %v", root, err)
	}
	return files
}

// impOtherContext는 다른 컨텍스트(member, schedule) 패키지 경로인지 본다. 컨텍스트 이름과 하위 경로를 돌려준다.
func impOtherContext(path string) (ctxName, sub string, ok bool) {
	rest, found := strings.CutPrefix(path, impRoot)
	if !found {
		return "", "", false
	}
	ctxName, sub, _ = strings.Cut(rest, "/")
	if ctxName != "member" && ctxName != "schedule" {
		return "", "", false
	}
	return ctxName, sub, true
}

func TestImports_DEP01_SharingImportsOtherContextsOnlyThroughAPI(t *testing.T) {
	files := impSharingFiles(t)
	if len(files) < 15 {
		t.Fatalf("sharing 아래 소스가 %d개뿐이다. 경로가 맞는지 확인한다", len(files))
	}
	for _, f := range files {
		for path := range f.imports {
			ctxName, sub, ok := impOtherContext(path)
			if !ok {
				continue
			}
			if sub != "api" {
				t.Errorf("%s: %s/%s를 가져온다. 다른 컨텍스트는 api로만 가져온다(DEP-01, DEP-03)", f.rel, ctxName, sub)
			}
		}
	}
}

func TestImports_DEP03_OnlyAdaptersCallProviderFacades(t *testing.T) {
	// 파사드 인터페이스·조회 타입. sharing/app은 이것을 쓰지 않고 자기 포트와 타입을 선언한다.
	facadeNames := map[string][]string{
		impMemberAPI: {"Lookup", "ActiveLocker", "ActiveMember", "MemberName", "TimeZoneInfo", "ErrMemberNotFound"},
		impSchedAPI:  {"Categories", "CategoryInfo"},
	}
	// 파사드를 호출해도 되는 위치.
	home := map[string]string{impMemberAPI: "adapter/member/", impSchedAPI: "adapter/schedule/"}
	called := map[string]bool{}

	for _, f := range impSharingFiles(t) {
		for apiPath, names := range facadeNames {
			uses := f.used[apiPath]
			for _, name := range names {
				if !slices.Contains(uses, name) {
					continue
				}
				if strings.HasPrefix(f.rel, home[apiPath]) {
					called[apiPath] = true
					continue
				}
				t.Errorf("%s: %s의 %s를 쓴다. 파사드 호출은 sharing/%s에서만 한다(DEP-03)", f.rel, apiPath, name, home[apiPath])
			}
		}
	}
	for apiPath, ok := range map[string]bool{impMemberAPI: called[impMemberAPI], impSchedAPI: called[impSchedAPI]} {
		if !ok {
			t.Errorf("%s 파사드를 호출하는 어댑터(%s)를 찾지 못했다. 포트 구현 위치가 바뀌었는지 확인한다", apiPath, home[apiPath])
		}
	}
}

func TestImports_DEP02_AppAndDomainStayInsideTheirLayers(t *testing.T) {
	for _, f := range impSharingFiles(t) {
		switch {
		case strings.HasPrefix(f.rel, "app/"):
			for path := range f.imports {
				if strings.HasPrefix(path, impRoot+"platform") || strings.Contains(path, "/sharing/adapter") ||
					strings.HasPrefix(path, "github.com/") {
					t.Errorf("%s: app이 %s를 가져온다(DEP-02). 포트를 선언하고 조립 루트에서 주입한다", f.rel, path)
				}
			}
		case strings.HasPrefix(f.rel, "domain/"):
			for path := range f.imports {
				if strings.HasPrefix(path, impRoot) || strings.HasPrefix(path, "github.com/") {
					t.Errorf("%s: domain이 %s를 가져온다(DEP-02)", f.rel, path)
				}
			}
		}
	}
}

func TestImportScan_DEP03_DetectsFacadeUse(t *testing.T) {
	src := "package p\nimport memberapi \"" + impMemberAPI + "\"\nvar _ memberapi.Lookup\nvar _ memberapi.MemberWithdrawn\n"
	got := impParse(t, "x.go", src)
	if !slices.Equal(got.used[impMemberAPI], []string{"Lookup", "MemberWithdrawn"}) {
		t.Errorf("사용 이름 = %v", got.used[impMemberAPI])
	}
	if name := got.imports[impMemberAPI]; name != "memberapi" {
		t.Errorf("지역 이름 = %q", name)
	}
	shadow := impParse(t, "y.go", "package p\nimport memberapi \""+impMemberAPI+"\"\nfunc f(memberapi struct{ Lookup int }) int { return memberapi.Lookup }\n")
	if len(shadow.used[impMemberAPI]) != 0 {
		t.Errorf("지역 변수를 패키지 사용으로 셌다: %v", shadow.used[impMemberAPI])
	}
}
