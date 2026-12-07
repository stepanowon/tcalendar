// schedule/api 경계 시험(BE-34, DEP-01, DEP-03, 원칙 3.1절 Q-302). schedule/api는 schedule/app을 가져오지 않고
// (schedule에서는 app이 api를 가져온다) 다른 컨텍스트와 platform도 가져오지 않는다. 카테고리 파사드의 구현은
// schedule/adapter에 있고 api에는 인터페이스와 타입만 있다. 소스를 go/parser로 읽으므로 DB가 필요 없다.
package api_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestImports_Q302_DEP01_ScheduleAPIImportsNoAppNoOtherContext(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(".", e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case strings.Contains(path, "/internal/schedule/app"):
				t.Errorf("%s: schedule/app을 가져온다. app이 api를 가져오므로 순환이다(Q-302)", e.Name())
			case strings.Contains(path, "/internal/member"), strings.Contains(path, "/internal/sharing"),
				strings.Contains(path, "/internal/platform"), strings.Contains(path, "/internal/schedule/adapter"):
				t.Errorf("%s: %s를 가져온다. schedule/api는 표준 라이브러리, uuid, 자기 domain만 쓴다(DEP-01, DEP-03)", e.Name(), path)
			}
		}
	}
	if checked < 3 {
		t.Errorf("검사한 소스가 %d개뿐이다(categories.go, events.go, sharescope.go 기대)", checked)
	}
}

func TestCategoriesFacade_DEP03_DeclaredAsInterfaceOnlyInAPI(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "categories.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var iface *ast.InterfaceType
	var hasInfo bool
	for _, d := range f.Decls {
		switch decl := d.(type) {
		case *ast.FuncDecl:
			t.Errorf("api에 함수 %s가 있다. 구현은 schedule/adapter에 둔다", decl.Name.Name)
		case *ast.GenDecl:
			for _, s := range decl.Specs {
				ts, ok := s.(*ast.TypeSpec)
				if !ok {
					continue
				}
				switch ts.Name.Name {
				case "Categories":
					iface, _ = ts.Type.(*ast.InterfaceType)
				case "CategoryInfo":
					hasInfo = true
				}
			}
		}
	}
	if iface == nil || !hasInfo {
		t.Fatalf("Categories 인터페이스(%v)와 CategoryInfo 타입(%v)이 필요하다", iface != nil, hasInfo)
	}
	var methods []string
	for _, m := range iface.Methods.List {
		for _, n := range m.Names {
			methods = append(methods, n.Name)
		}
	}
	want := []string{"LockSharedOwned", "LockAllOwnedForUpdate", "ListOwned"}
	if strings.Join(methods, ",") != strings.Join(want, ",") {
		t.Errorf("Categories 메서드 = %v, 기대 %v", methods, want)
	}
}
