package ui

// Порядок выпадашки «Selector group» (решение владельца 12.12.2026: «сначала
// должны быть направления, потом папки / порядок направлений как в
// направлениях, у папок тоже»).
//
// Ядро и config.json отдают группы в своём порядке, перемешанными. Порядок
// берётся из состояния той же цели, что и группы (Local — свой state.json,
// Remote — состояние машины): сперва Направления в порядке списка
// Направлений, затем папки в порядке источников, затем прочие группы
// источников (подписка со свёрткой, корневая авто-группа) в порядке
// источников; группы, которых состояние не знает, — в конце, в порядке ядра.

import (
	"encoding/json"
	"os"
	"strings"

	"singbox-launcher/core/state"
)

// selectorOrderState — то из state.json, что нужно для порядка: теги
// Направлений и группы источников. Разбор лёгкий, без миграций: файл пишет
// сам лаунчер, и ключи directions/sources у него стабильны.
type selectorOrderState struct {
	Directions []struct {
		Tag string `json:"tag"`
	} `json:"directions"`
	Sources []struct {
		Kind    state.SourceKind `json:"kind"`
		Tag     string           `json:"tag"`
		Name    string           `json:"name"`
		Replace *struct {
			Tag string `json:"tag"`
		} `json:"replace"`
	} `json:"sources"`
}

// loadSelectorOrderState читает состояние; нет файла или он не читается —
// nil (порядок ядра остаётся как есть).
func loadSelectorOrderState(path string) *selectorOrderState {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var st selectorOrderState
	if json.Unmarshal(data, &st) != nil {
		return nil
	}
	return &st
}

// orderSelectorSnapshot — снимок групп в порядке состояния цели. У Remote
// группа по умолчанию — первая в списке: после перестановки она та же
// первая.
func orderSelectorSnapshot(snap selectorGroupsSnapshot, statePath string) selectorGroupsSnapshot {
	if len(snap.options) < 2 {
		return snap
	}
	wasFirst := snap.defaultGroup != "" && snap.defaultGroup == snap.options[0]
	snap.options = orderSelectorGroups(snap.options, loadSelectorOrderState(statePath))
	if wasFirst {
		snap.defaultGroup = snap.options[0]
	}
	return snap
}

// orderSelectorGroups — группы в порядке «Направления, папки, прочие группы
// источников, неизвестные». Состав не меняется, только порядок.
func orderSelectorGroups(groups []string, st *selectorOrderState) []string {
	if st == nil || len(groups) < 2 {
		return groups
	}
	rank := map[string]int{}
	next := 0
	put := func(tag string) {
		if tag == "" {
			return
		}
		if _, seen := rank[tag]; !seen {
			rank[tag] = next
			next++
		}
	}
	for _, d := range st.Directions {
		put(d.Tag)
	}
	sourceTag := func(i int) string {
		s := st.Sources[i]
		// Папка и подписка становятся группой только свёрткой (replace.tag);
		// корневая авто-группа — своим тегом.
		if s.Kind == state.SourceKindFolder || s.Kind == state.SourceKindSubscription {
			if s.Replace != nil {
				return s.Replace.Tag
			}
			return ""
		}
		return s.Tag
	}
	for i, s := range st.Sources {
		if s.Kind == state.SourceKindFolder {
			put(sourceTag(i))
		}
	}
	for i, s := range st.Sources {
		if s.Kind != state.SourceKindFolder {
			put(sourceTag(i))
		}
	}
	known := make([]string, 0, len(groups))
	var unknown []string
	for _, g := range groups {
		if _, ok := rank[g]; ok {
			known = append(known, g)
		} else {
			unknown = append(unknown, g)
		}
	}
	// Вставками: групп единицы, а порядок неизвестных и равных сохраняется
	// (sort.SliceStable не тянем ради десятка строк).
	for i := 1; i < len(known); i++ {
		for j := i; j > 0 && rank[known[j]] < rank[known[j-1]]; j-- {
			known[j], known[j-1] = known[j-1], known[j]
		}
	}
	return append(known, unknown...)
}
