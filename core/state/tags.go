// File tags.go — занятость корневого пространства финальных тегов.
//
// Корневое имя — тег верхнего узла (server / chain / auto), тег Направления
// и его `-auto`, тег замены свёрнутой папки/подписки и его `-auto`. Узел,
// вставший в корень именем, которое уже носит другая сущность, дал бы двух
// владельцев одного имени, и в сборке они спорили бы за него. Поэтому все,
// кто кладёт узел в корень вне UI (импорт бэкапа, правка состояния через
// Debug API), считают занятость здесь. Системные теги шаблона (`direct-out`,
// тег блокировки, outbound'ы `config`) состояние не знает — их добавляет
// вызывающий, у которого есть шаблон.
package state

import (
	"regexp"
	"strconv"
	"strings"
)

// TakenRootTags — занятые имена КОРНЕВОГО пространства, известные из самого
// состояния: теги верхних узлов, Направлений и их `-auto`-двойников, теги
// замен свёрток и их `-auto`.
//
// `-auto` у свёртки ставится при любом режиме, а не только у both: режим
// меняется одной галкой, и имя, выданное узлу при режиме select, стало бы
// чужим при переключении.
func TakenRootTags(s *State) map[string]bool {
	taken := map[string]bool{}
	if s == nil {
		return taken
	}
	add := func(tag string) {
		if tag = strings.TrimSpace(tag); tag != "" {
			taken[tag] = true
		}
	}
	for i := range s.Sources {
		src := &s.Sources[i]
		switch src.Kind {
		case SourceKindServer, SourceKindChain, SourceKindAuto:
			add(src.NodeTagOrLabel())
		}
		if src.Replace != nil && strings.TrimSpace(src.Replace.Tag) != "" {
			add(src.Replace.Tag)
			add(src.Replace.Tag + "-auto")
		}
	}
	for i := range s.Directions {
		d := &s.Directions[i]
		add(d.Tag)
		if d.Auto != nil {
			add(d.AutoTag())
		}
	}
	return taken
}

// numberedNameRe — имя, уже несущее номер повтора «X #4». Пробел перед «#»
// необязателен: «X#4» тоже номер.
var numberedNameRe = regexp.MustCompile(`^(.*?)\s*#(\d+)$`)

// NumberedNameBase — основа имени и первый номер для повтора по единому
// правилу (решение владельца 21.12.2026: «X или X #NN => X #NN+1», и для
// копий, и для совпавших имён): «X» → («X», 2), «X #4» → («X», 5).
func NumberedNameBase(raw string) (string, int) {
	base := strings.TrimSpace(raw)
	if mm := numberedNameRe.FindStringSubmatch(base); mm != nil {
		if v, err := strconv.Atoi(mm[2]); err == nil {
			return strings.TrimSpace(mm[1]), v + 1
		}
	}
	return base, 2
}

// NumberedName — «base #n»; у пустой основы — «#n».
func NumberedName(base string, n int) string {
	if base == "" {
		return "#" + strconv.Itoa(n)
	}
	return base + " #" + strconv.Itoa(n)
}

// FreeName — raw, а если оно занято — первое свободное «raw #2», «raw #3»…
// Пустое имя возвращается как есть.
func FreeName(raw string, taken func(name string) bool) string {
	if raw == "" || !taken(raw) {
		return raw
	}
	base, n := NumberedNameBase(raw)
	for ; ; n++ {
		if name := NumberedName(base, n); !taken(name) {
			return name
		}
	}
}

// UniqueTag подбирает свободное имя: `X`, занято — `X #2`, `X #3`… (то же
// правило, что у добавления сервера и у копии). Пустой тег возвращается как
// есть.
func UniqueTag(taken map[string]bool, tag string) string {
	return FreeName(tag, func(name string) bool { return taken[name] })
}
