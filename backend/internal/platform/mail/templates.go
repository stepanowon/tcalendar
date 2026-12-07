package mail

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"text/template"
)

// Templates는 이름으로 찾는 텍스트 메일 템플릿 모음이다.
// 파일 형식: 첫 줄 "Subject: ...", 빈 줄, 본문(text/template). 이름은 확장자 .txt를 뗀 파일 이름이다.
type Templates struct {
	subjects map[string]*template.Template
	bodies   map[string]*template.Template
}

// ParseTemplates는 fsys 최상위의 *.txt 파일을 모두 읽는다.
func ParseTemplates(fsys fs.FS) (*Templates, error) {
	files, err := fs.Glob(fsys, "*.txt")
	if err != nil {
		return nil, fmt.Errorf("mail: list templates: %w", err)
	}
	t := &Templates{subjects: map[string]*template.Template{}, bodies: map[string]*template.Template{}}
	for _, f := range files {
		raw, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, fmt.Errorf("mail: read template %s: %w", f, err)
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		head, body, ok := strings.Cut(text, "\n\n")
		subject, hasPrefix := strings.CutPrefix(head, "Subject:")
		if !ok || !hasPrefix || strings.Contains(subject, "\n") {
			return nil, fmt.Errorf("mail: template %s: want a first line %q, a blank line, then the body", f, "Subject: ...")
		}
		name := strings.TrimSuffix(path.Base(f), ".txt")
		st, err := template.New(name + ".subject").Option("missingkey=error").Parse(strings.TrimSpace(subject))
		if err != nil {
			return nil, fmt.Errorf("mail: template %s subject: %w", f, err)
		}
		bt, err := template.New(name).Option("missingkey=error").Parse(body)
		if err != nil {
			return nil, fmt.Errorf("mail: template %s body: %w", f, err)
		}
		t.subjects[name], t.bodies[name] = st, bt
	}
	return t, nil
}

// Render는 이름의 템플릿에 data를 채워 제목과 본문을 돌려준다. 없는 이름은 오류다.
func (t *Templates) Render(name string, data any) (subject, body string, err error) {
	st, ok := t.subjects[name]
	if !ok {
		return "", "", fmt.Errorf("mail: template %q not found", name)
	}
	var sb, bb bytes.Buffer
	if err := st.Execute(&sb, data); err != nil {
		return "", "", fmt.Errorf("mail: render %s subject: %w", name, err)
	}
	if err := t.bodies[name].Execute(&bb, data); err != nil {
		return "", "", fmt.Errorf("mail: render %s body: %w", name, err)
	}
	subject = sb.String()
	if strings.ContainsAny(subject, "\r\n") {
		return "", "", fmt.Errorf("mail: render %s: subject must be a single line", name)
	}
	return subject, bb.String(), nil
}
