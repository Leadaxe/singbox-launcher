package linkmap

// Пространство `directives` (контракт 1.1.251): текст, где строка — имя
// директивы и её аргументы, а материал лежит в блоках `<имя>…</имя>`.
//
// Лексер складывает текст в дерево JSON, и дальше таблица адресует его
// обычными источниками `json.<директива>.<ключ>`. Имён директив и протоколов
// здесь нет: всё, что отличает один такой формат от другого, объявляет
// `directive_dialect` секции.
//
// Узел директивы:
//
//	set         true — директива или блок встретились
//	args        аргументы ПОСЛЕДНЕГО вхождения строкой
//	text        они же одной строкой через пробел
//	all, texts  то же по всем вхождениям, в порядке файла
//	block       строки последнего блока `<имя>` как в файле
//	block_text  они же одной строкой через \n
//	nested      разобранные блоки (`nested_blocks`), каждый — такое же дерево
//	keyed       у директив `keyed`: первый аргумент → второй
//
// go1.20-совместимо: без slices/maps/min/max.

import (
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/usererr"
)

// directiveDoc — разобранный текст и имена, о незнакомости которых молчат.
type directiveDoc struct {
	tree map[string]interface{}
	// optional — имена, встреченные ТОЛЬКО под `optional_prefix`: формат сам
	// говорит, что их можно не знать.
	optional map[string]bool
}

// directiveSyntaxError — текст не читается: номер строки с 1.
type directiveSyntaxError struct {
	line int
	what error
}

func (e *directiveSyntaxError) Error() string {
	return e.shown().Error()
}

func (e *directiveSyntaxError) shown() error { return usererr.Userf("line %d: %s", e.line, e.what) }

// parseDirectives разбирает текст по диалекту секции.
func parseDirectives(text string, d *registry.DirectiveDialect) (*directiveDoc, error) {
	if d == nil {
		d = &registry.DirectiveDialect{}
	}
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	doc, err := parseDirectiveLines(strings.Split(text, "\n"), 0, d)
	if err != nil {
		if se, ok := err.(*directiveSyntaxError); ok {
			if d.SyntaxCode != "" {
				return nil, NewReject(d.SyntaxCode, map[string]string{"line": strconv.Itoa(se.line)}, se.shown())
			}
			return nil, se.shown()
		}
		return nil, err
	}
	if len(doc.tree) == 0 {
		return nil, usererr.Userf("the profile has no directives")
	}
	return doc, nil
}

func parseDirectiveLines(lines []string, base int, d *registry.DirectiveDialect) (*directiveDoc, error) {
	doc := &directiveDoc{tree: map[string]interface{}{}, optional: map[string]bool{}}
	plain := map[string]bool{}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || hasAnyPrefix(line, d.CommentPrefixes) {
			continue
		}
		if name, ok := blockTagName(line); ok {
			end := -1
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j]) == "</"+name+">" {
					end = j
					break
				}
			}
			if end < 0 {
				return nil, &directiveSyntaxError{line: base + i + 1, what: usererr.Userf("block <%s> is not closed", name)}
			}
			inner := lines[i+1 : end]
			node := directiveNode(doc.tree, name)
			plain[name] = true
			if containsExact(d.NestedBlocks, name) {
				sub, err := parseDirectiveLines(inner, base+i+1, d)
				if err != nil {
					return nil, err
				}
				list, _ := node["nested"].([]interface{})
				node["nested"] = append(list, sub.tree)
			} else {
				block := make([]interface{}, 0, len(inner))
				for _, l := range inner {
					block = append(block, l)
				}
				node["block"] = block
				node["block_text"] = strings.Join(inner, "\n")
			}
			i = end
			continue
		}
		words, err := splitDirective(line, d.CommentPrefixes)
		if err != nil {
			return nil, &directiveSyntaxError{line: base + i + 1, what: err}
		}
		if len(words) == 0 {
			continue
		}
		optional := false
		if n := len(d.OptionalPrefix); n > 0 && len(words) > n && equalWords(words[:n], d.OptionalPrefix) {
			words, optional = words[n:], true
		}
		name := words[0]
		if d.StripPrefix != "" {
			name = strings.TrimPrefix(name, d.StripPrefix)
		}
		if name == "" {
			continue
		}
		if !optional {
			plain[name] = true
		}
		addDirective(directiveNode(doc.tree, name), words[1:], containsExact(d.Keyed, name))
	}
	for name := range doc.tree {
		if !plain[name] {
			doc.optional[name] = true
		}
	}
	return doc, nil
}

func directiveNode(tree map[string]interface{}, name string) map[string]interface{} {
	node, ok := tree[name].(map[string]interface{})
	if !ok {
		node = map[string]interface{}{"set": true}
		tree[name] = node
	}
	return node
}

func addDirective(node map[string]interface{}, args []string, keyed bool) {
	list := make([]interface{}, 0, len(args))
	for _, a := range args {
		list = append(list, a)
	}
	text := strings.Join(args, " ")
	all, _ := node["all"].([]interface{})
	texts, _ := node["texts"].([]interface{})
	node["args"], node["text"] = list, text
	node["all"], node["texts"] = append(all, list), append(texts, text)
	if keyed && len(args) > 1 {
		m, ok := node["keyed"].(map[string]interface{})
		if !ok {
			m = map[string]interface{}{}
			node["keyed"] = m
		}
		m[args[0]] = args[1]
	}
}

// blockTagName — имя открывающего тега `<имя>`, занимающего строку целиком.
func blockTagName(line string) (string, bool) {
	if len(line) < 3 || line[0] != '<' || line[1] == '/' || line[len(line)-1] != '>' {
		return "", false
	}
	name := line[1 : len(line)-1]
	if strings.ContainsAny(name, " \t<>") {
		return "", false
	}
	return name, true
}

// splitDirective режет строку на слова: кавычки двойные (с `\\` и `\"`) и
// одинарные, вне кавычек `\` экранирует следующий знак, комментарий — в
// начале слова.
func splitDirective(line string, comments []string) ([]string, error) {
	var words []string
	var cur strings.Builder
	open := false // слово начато (в том числе пустое в кавычках)
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
				continue
			}
			cur.WriteByte(c)
		case c == '\\' && i+1 < len(line):
			i++
			open = true
			cur.WriteByte(line[i])
		case quote == '"':
			if c == '"' {
				quote = 0
				continue
			}
			cur.WriteByte(c)
		case c == '"' || c == '\'':
			quote, open = c, true
		case c == ' ' || c == '\t':
			if open {
				words = append(words, cur.String())
				cur.Reset()
				open = false
			}
		case !open && hasAnyPrefix(line[i:], comments):
			return words, nil
		default:
			open = true
			cur.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, usererr.Userf("a quotation mark is not closed")
	}
	if open {
		words = append(words, cur.String())
	}
	return words, nil
}

func equalWords(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsExact(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
