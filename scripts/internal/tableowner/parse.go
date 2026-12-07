package tableowner

import (
	"regexp"
	"strings"
)

// token은 SQL 조각이다. 단어(식별자·키워드·숫자)와 문장 부호 한 글자만 구분한다.
type token struct {
	text  string // 단어는 소문자, 따옴표 식별자는 따옴표를 벗긴 원문
	word  bool
	quote bool // 따옴표 식별자(키워드로 취급하지 않는다)
}

var (
	// 단어: 따옴표 식별자 | 점으로 이은 식별자(스키마 접두사, sqlc.arg) | 숫자
	tokenRE      = regexp.MustCompile(`"[^"]+"|[A-Za-z_][A-Za-z0-9_$]*(?:\.[A-Za-z_][A-Za-z0-9_$]*)*|\d+`)
	dollarTagRE  = regexp.MustCompile(`^\$[A-Za-z_]*\$`)
	reservedNext = map[string]bool{
		"select": true, "values": true, "with": true, "where": true, "set": true, "on": true,
		"using": true, "group": true, "order": true, "limit": true, "offset": true, "union": true,
		"intersect": true, "except": true, "returning": true, "window": true, "having": true,
		"for": true, "join": true, "left": true, "right": true, "inner": true, "full": true,
		"cross": true, "natural": true, "lateral": true, "only": true,
	}
	// FROM 뒤가 아닌 함수형 구문 안의 FROM(extract(dow FROM x) 등)을 가려내는 여는 괄호 앞 이름이다.
	fromFuncs = map[string]bool{"extract": true, "substring": true, "trim": true, "overlay": true, "position": true}
)

// ReferencedTables는 SQL이 FROM, JOIN, INTO, UPDATE, DELETE FROM(그리고 USING) 뒤에서 참조하는
// 테이블 이름을 등장 순서대로 중복 없이 돌려준다. 이름은 소문자이고 스키마 접두사는 뗀다.
// 주석과 문자열 리터럴 안의 단어, CTE 이름, FOR UPDATE·DO UPDATE·IS DISTINCT FROM,
// extract(x FROM y) 같은 함수형 구문은 참조로 세지 않는다.
func ReferencedTables(sql string) []string {
	toks := tokenize(sql)
	ctes := cteNames(toks)

	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		if name == "" || ctes[name] || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}

	// openers는 열린 괄호마다 그 앞 토큰을 쌓는다.
	var openers []string
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if !t.word {
			switch t.text {
			case "(":
				openers = append(openers, prevText(toks, i))
			case ")":
				if len(openers) > 0 {
					openers = openers[:len(openers)-1]
				}
			}
			continue
		}
		if t.quote {
			continue
		}
		prev := prevText(toks, i)
		switch t.text {
		case "from":
			if prev == "distinct" {
				continue // IS [NOT] DISTINCT FROM
			}
			if n := len(openers); n > 0 && fromFuncs[openers[n-1]] {
				continue
			}
			i = readTables(toks, i+1, true, add)
		case "join", "into", "using":
			i = readTables(toks, i+1, false, add)
		case "update":
			if prev == "for" || prev == "key" || prev == "do" || prev == "on" {
				continue // FOR [NO KEY] UPDATE, DO UPDATE, ON UPDATE
			}
			i = readTables(toks, i+1, false, add)
		}
	}
	return out
}

// readTables는 start부터 테이블 이름 하나(commaList면 쉼표로 이은 여러 개)를 읽고 마지막으로 소비한
// 토큰 위치를 돌려준다.
func readTables(toks []token, start int, commaList bool, add func(string)) int {
	i := start
	for {
		for i < len(toks) && toks[i].word && !toks[i].quote && (toks[i].text == "only" || toks[i].text == "lateral") {
			i++
		}
		if i >= len(toks) || !toks[i].word {
			return i - 1 // 하위 쿼리 "(" 등은 바깥 루프가 다시 처리한다.
		}
		t := toks[i]
		if !t.quote && reservedNext[t.text] {
			return i - 1
		}
		// 함수 호출(FROM generate_series(...))은 테이블이 아니다. INSERT INTO t (cols)와 USING (col)은 구분한다.
		isCall := i+1 < len(toks) && toks[i+1].text == "(" && commaList
		if !isCall && !isNumber(t.text) {
			add(t.text)
		}
		last := i
		i++
		if isCall {
			return last
		}
		if !commaList {
			return last
		}
		// 별칭을 건너뛴다: [AS] alias
		if i < len(toks) && toks[i].word && !toks[i].quote && toks[i].text == "as" {
			i++
		}
		if i < len(toks) && toks[i].word && (toks[i].quote || !reservedNext[toks[i].text] && !clauseKeyword(toks[i].text)) {
			i++
		}
		if i < len(toks) && !toks[i].word && toks[i].text == "," {
			i++
			continue
		}
		return i - 1
	}
}

func clauseKeyword(s string) bool {
	switch s {
	case "where", "group", "order", "limit", "offset", "union", "intersect", "except", "returning",
		"window", "having", "for", "join", "left", "right", "inner", "full", "cross", "natural",
		"on", "using", "set", "fetch", "and", "or":
		return true
	}
	return false
}

func isNumber(s string) bool {
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

func prevText(toks []token, i int) string {
	if i == 0 {
		return ""
	}
	if p := toks[i-1]; !p.quote {
		return p.text
	}
	return ""
}

// cteNames는 WITH 절에서 선언된 이름(`name [(cols)] AS [NOT] [MATERIALIZED] (`)을 모은다.
func cteNames(toks []token) map[string]bool {
	names := map[string]bool{}
	for i, t := range toks {
		if !t.word || t.quote || t.text != "as" {
			continue
		}
		j := i + 1
		for j < len(toks) && toks[j].word && (toks[j].text == "not" || toks[j].text == "materialized") {
			j++
		}
		if j >= len(toks) || toks[j].text != "(" || toks[j].word {
			continue
		}
		k := i - 1
		if k >= 0 && !toks[k].word && toks[k].text == ")" { // 열 이름 목록을 거슬러 올라간다.
			depth := 0
			for ; k >= 0; k-- {
				if toks[k].word {
					continue
				}
				if toks[k].text == ")" {
					depth++
				} else if toks[k].text == "(" {
					depth--
					if depth == 0 {
						k--
						break
					}
				}
			}
		}
		if k >= 0 && toks[k].word {
			names[toks[k].text] = true
		}
	}
	return names
}

// tokenize는 주석과 문자열 리터럴을 건너뛰고 토큰을 만든다.
func tokenize(sql string) []token {
	s := stripNoise(sql)
	var toks []token
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '"' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			loc := tokenRE.FindStringIndex(s[i:])
			if loc == nil || loc[0] != 0 {
				toks = append(toks, token{text: string(c)})
				i++
				continue
			}
			w := s[i : i+loc[1]]
			if w[0] == '"' {
				toks = append(toks, token{text: strings.ToLower(strings.Trim(w, `"`)), word: true, quote: true})
			} else {
				toks = append(toks, token{text: strings.ToLower(w), word: true})
			}
			i += loc[1]
		default:
			toks = append(toks, token{text: string(c)})
			i++
		}
	}
	return toks
}

// stripNoise는 줄 주석, 블록 주석, 작은따옴표·달러 따옴표 문자열 리터럴을 공백이나 빈 문자열로 바꾼다.
func stripNoise(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "--"):
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = len(s)
			} else {
				i += end + 4
			}
			b.WriteByte(' ')
		case s[i] == '\'':
			i++
			for i < len(s) {
				if s[i] == '\'' {
					if i+1 < len(s) && s[i+1] == '\'' { // '' 이스케이프
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString("''")
		case s[i] == '$' && dollarTagRE.MatchString(s[i:]):
			tag := dollarTagRE.FindString(s[i:])
			end := strings.Index(s[i+len(tag):], tag)
			if end < 0 {
				i = len(s)
			} else {
				i += len(tag) + end + len(tag)
			}
			b.WriteString("''")
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}
