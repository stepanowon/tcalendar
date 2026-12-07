// 패키지 forbiddenfiles는 frontend/src에 정적 내보내기와 맞지 않는 Next.js 서버 기능 파일이 있는지 점검한다(DEP-10, Q-249).
// import·구문 금지(next/headers, "use server" 등)는 ESLint가 맡고, 이 패키지는 파일 이름과 경로만 본다.
package forbiddenfiles

import (
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Violation은 금지 파일 하나다. Path는 점검 루트 기준 슬래시 경로다.
type Violation struct {
	Path   string
	Reason string
}

// String은 "경로: 사유" 형식이다.
func (v Violation) String() string { return v.Path + ": " + v.Reason }

const (
	reasonRoute   = "Route Handler(route.*) 금지 (DEP-10)"
	reasonMiddle  = "미들웨어·프록시 파일 금지 (DEP-10)"
	reasonDynamic = "동적 라우트 세그먼트([...]) 금지, 검색 파라미터를 쓴다 (DEP-10, Q-166)"
)

var (
	routeNames = map[string]bool{
		"route.ts": true, "route.js": true, "route.tsx": true, "route.jsx": true,
	}
	middlewareNames = map[string]bool{
		"middleware.ts": true, "middleware.js": true, "middleware.mts": true, "middleware.mjs": true,
		"proxy.ts": true, "proxy.js": true, "proxy.mts": true, "proxy.mjs": true,
	}
)

// Check는 fsys(루트는 frontend/src)를 훑어 금지 파일을 경로 순으로 돌려준다.
func Check(fsys fs.FS) ([]Violation, error) {
	var out []Violation
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		name := d.Name()
		switch {
		case strings.Contains(name, "["):
			out = append(out, Violation{p, reasonDynamic})
			if d.IsDir() {
				return fs.SkipDir // 하위 파일까지 중복 보고하지 않는다
			}
		case d.IsDir():
		case routeNames[name]:
			out = append(out, Violation{p, reasonRoute})
		case middlewareNames[name] && isMiddlewareLocation(p):
			out = append(out, Violation{p, reasonMiddle})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// isMiddlewareLocation은 Next.js가 인식하는 위치(src 루트, app 아래)인지 본다.
func isMiddlewareLocation(p string) bool {
	dir := path.Dir(p)
	return dir == "." || dir == "app" || strings.HasPrefix(dir, "app/")
}
