// Сканер хардкод-литералов в display-позициях (SPEC 111, этап 5).
// Чистая логика без ввода-вывода — покрыта self-тестом scan_test.go.
// Ограничение: только stdlib и синтаксис go1.20 (win7-джоба гоняет
// `go get ./...` по всем пакетам модуля).
package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Positions: имя функции → позиции display-аргументов (display_positions.json).
type Positions map[string][]int

// Site — один хардкод-литерал в display-позиции.
type Site struct {
	File string
	Line int
	Text string
}

// ScanFile находит строковые литералы в display-позициях, не обёрнутые в
// locale.*, в том числе внутри склейки и fmt.Sprintf, и не исключённые комментарием l10n-exempt (на строке литерала
// или строкой выше).
//
// Литералы без единой буквы (глифы "?", "→", "···", пустые строки) не
// считаются: символам перевод не нужен. Значение из locale.* легально:
// NewLabel(locale.T("…")) — литерал аргумент локализатора, не виджета.
//
// Одна переменная, показанная в нескольких местах, даёт одну находку.
func ScanFile(fset *token.FileSet, filename string, src []byte, pos Positions) ([]Site, error) {
	f, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	exempt := map[int]bool{}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if strings.Contains(c.Text, "l10n-exempt") {
				line := fset.Position(c.Pos()).Line
				exempt[line] = true
				exempt[line+1] = true
			}
		}
	}

	var sites []Site
	seen := map[token.Pos]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := calleeName(call)
		positions, watched := pos[name]
		if !watched {
			return true
		}
		for _, p := range positions {
			if p >= len(call.Args) {
				continue
			}
			for _, l := range (resolver{body: enclosing(f, call)}).literals(call.Args[p], 0) {
				line := fset.Position(l.pos).Line
				if !exempt[line] && !seen[l.pos] {
					seen[l.pos] = true
					sites = append(sites, Site{File: filename, Line: line, Text: l.text})
				}
			}
		}
		return true
	})
	return sites, nil
}

type literal struct {
	pos  token.Pos
	text string
}

// formatVerb — плейсхолдер fmt: его буква текстом не считается.
var formatVerb = regexp.MustCompile(`%[-+# 0]*(\[\d+\])?[\d*]*(\.[\d*]+)?[a-zA-Z%]`)

// maxDepth — сколько переменных подряд раскрывать: «text = label; label = "…"».
const maxDepth = 3

// resolver раскрывает текст display-аргумента внутри одной функции.
type resolver struct {
	body ast.Node // функция верхнего уровня, где стоит вызов; nil — нет
}

// literals — строковые литералы с буквами, из которых собран текст: сам
// литерал, слагаемые склейки `+`, аргументы fmt.Sprintf/Sprint/Sprintln и
// значения, которые в той же функции кладут в переменную с этим именем.
// Внутрь остальных вызовов (locale.T, strings.Join…) не заходит.
//
// Переменные сверяются по имени, без областей видимости: лишняя находка
// видна сразу и снимается l10n-exempt, а пропущенная — нет.
func (r resolver) literals(e ast.Expr, depth int) []literal {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return r.literals(x.X, depth)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return append(r.literals(x.X, depth), r.literals(x.Y, depth)...)
		}
	case *ast.CallExpr:
		return r.sprintf(x, depth)
	case *ast.Ident:
		if depth == maxDepth || r.body == nil {
			return nil
		}
		var out []literal
		for _, v := range r.assigned(x.Name) {
			out = append(out, r.literals(v, depth+1)...)
		}
		return out
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return nil
		}
		if text, err := strconv.Unquote(x.Value); err == nil && hasLetter(text) {
			return []literal{{pos: x.Pos(), text: text}}
		}
	}
	return nil
}

// sprintf — литералы вызова fmt.Sprintf и родни; у прочих вызовов — ничего.
func (r resolver) sprintf(call *ast.CallExpr, depth int) []literal {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "fmt" {
		return nil
	}
	switch sel.Sel.Name {
	case "Sprintf", "Sprint", "Sprintln":
	default:
		return nil
	}
	var out []literal
	for i, arg := range call.Args {
		for _, l := range r.literals(arg, depth) {
			if i == 0 && sel.Sel.Name == "Sprintf" && !hasLetter(formatVerb.ReplaceAllString(l.text, "")) {
				continue
			}
			out = append(out, l)
		}
	}
	return out
}

// assigned — выражения, которые функция присваивает переменной name.
func (r resolver) assigned(name string) []ast.Expr {
	var out []ast.Expr
	ast.Inspect(r.body, func(n ast.Node) bool {
		switch a := n.(type) {
		case *ast.AssignStmt:
			if len(a.Lhs) != len(a.Rhs) {
				return true
			}
			for i, l := range a.Lhs {
				if id, ok := l.(*ast.Ident); ok && id.Name == name {
					out = append(out, a.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			for i, id := range a.Names {
				if id.Name == name && i < len(a.Values) {
					out = append(out, a.Values[i])
				}
			}
		}
		return true
	})
	return out
}

// enclosing — функция верхнего уровня, внутри которой стоит n.
func enclosing(f *ast.File, n ast.Node) ast.Node {
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Pos() <= n.Pos() && n.End() <= fn.End() {
			return fn
		}
	}
	return nil
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func calleeName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}
