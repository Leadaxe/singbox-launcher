package stateedit

// Подписки (kind=subscription): список, чтение, добавить, включить и
// выключить, удалить. Узлы подписки ведёт провайдер: добавляет и убирает их
// обновление, здесь узел можно только выключить (SetNodeEnabled).

import (
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
)

// SubscriptionView — строка списка подписок.
type SubscriptionView struct {
	ID string `json:"id"`
	// Name — своё имя, а без него имя, которое прислал провайдер.
	Name         string `json:"name"`
	URL          string `json:"url"`
	Enabled      bool   `json:"enabled"`
	Nodes        int    `json:"nodes"`
	NodesEnabled int    `json:"nodes_enabled"`
	TagPrefix    string `json:"tag_prefix,omitempty"`
	// Replace — тег свёртки; "" — подписка не свёрнута.
	Replace string `json:"replace,omitempty"`
	// UpdateIntervalHours — свой период обновления; 0 — общий.
	UpdateIntervalHours int    `json:"update_interval_hours,omitempty"`
	LastStatus          string `json:"last_status,omitempty"`
	LastSuccessAt       string `json:"last_success_at,omitempty"`
	LastError           string `json:"last_error,omitempty"`
}

// SubscriptionName — своё имя подписки, а без него имя от провайдера.
func SubscriptionName(src *state.Source) string {
	if name := strings.TrimSpace(src.Name); name != "" || src.Meta == nil {
		return name
	}
	return strings.TrimSpace(src.Meta.ProfileTitle)
}

func subscriptionView(src *state.Source) SubscriptionView {
	v := SubscriptionView{ID: src.ID, Name: SubscriptionName(src), URL: src.URL, Enabled: src.Enabled, Nodes: len(src.Nodes)}
	for i := range src.Nodes {
		if src.Nodes[i].Enabled {
			v.NodesEnabled++
		}
	}
	if src.TagPolicy != nil {
		v.TagPrefix = src.TagPolicy.Prefix
	}
	if src.Replace != nil {
		v.Replace = strings.TrimSpace(src.Replace.Tag)
	}
	if src.Update != nil {
		v.UpdateIntervalHours = src.Update.IntervalHours
	}
	if up := src.UpdateStatus; up != nil {
		v.LastStatus, v.LastSuccessAt, v.LastError = up.LastStatus, up.LastSuccessAt, up.LastErrorMsg
	}
	return v
}

// ListSubscriptions — подписки в порядке состояния.
func ListSubscriptions(st *state.State) []SubscriptionView {
	out := []SubscriptionView{}
	for i := range st.Sources {
		if st.Sources[i].Kind == state.SourceKindSubscription {
			out = append(out, subscriptionView(&st.Sources[i]))
		}
	}
	return out
}

// findSubscription — подписка по ULID, затем по имени (SubscriptionName).
func findSubscription(st *state.State, ref string) (int, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1, fieldErr("subscription", "subscription is required")
	}
	named := -1
	for i := range st.Sources {
		src := &st.Sources[i]
		if src.Kind != state.SourceKindSubscription {
			continue
		}
		if src.ID == ref {
			return i, nil
		}
		if SubscriptionName(src) == ref {
			if named >= 0 {
				return -1, &AmbiguousError{Msg: fmt.Sprintf("several subscriptions are named %q; repeat with the id", ref)}
			}
			named = i
		}
	}
	if named < 0 {
		return -1, fmt.Errorf("subscription %q: %w", ref, ErrNotFound)
	}
	return named, nil
}

// GetSubscription — подписка, её узлы строками и запись состояния без узлов.
func GetSubscription(st *state.State, ref string) (SubscriptionView, []ServerView, state.Source, error) {
	i, err := findSubscription(st, ref)
	if err != nil {
		return SubscriptionView{}, nil, state.Source{}, err
	}
	src := &st.Sources[i]
	record := *src
	record.Nodes = nil
	return subscriptionView(src), memberViews(src), record, nil
}

// AddSubscriptionRequest — новая подписка.
type AddSubscriptionRequest struct {
	URL  string
	Name string
	// TagPrefix — nil: из `#имя` адреса, иначе по номеру, как у Конфигуратора.
	TagPrefix           *string
	UpdateIntervalHours int
	Enabled             bool
}

// AddSubscription заводит подписку в конце списка, как поле добавления
// Конфигуратора. Узлов у неё нет до первого обновления.
func AddSubscription(st *state.State, req AddSubscriptionRequest) (SubscriptionView, error) {
	url := strings.TrimSpace(req.URL)
	if !subscription.IsSubscriptionURL(url) || strings.ContainsAny(url, " \t\r\n") {
		return SubscriptionView{}, fieldErr("url", "url must be one http:// or https:// address")
	}
	if req.UpdateIntervalHours < 0 {
		return SubscriptionView{}, fieldErr("update_interval_hours", "update_interval_hours must not be negative")
	}
	name := strings.TrimSpace(req.Name)
	for i := range st.Sources {
		src := &st.Sources[i]
		if src.Kind == state.SourceKindSubscription && src.URL == url {
			return SubscriptionView{}, fieldErr("url", "this address is already subscription %q (%s)", SubscriptionName(src), src.ID)
		}
		if k := src.Kind; name != "" && (k == state.SourceKindFolder || k == state.SourceKindSubscription) && strings.TrimSpace(src.Name) == name {
			return SubscriptionView{}, fieldErr("name", "%q already names a %s", name, k)
		}
	}
	src := state.NewSubscriptionSource(name, url)
	src.Enabled = req.Enabled
	prefix := subscription.TagPrefixFromURL(url)
	if prefix == "" {
		prefix = strconv.Itoa(len(st.Sources)+1) + ":"
	}
	if req.TagPrefix != nil {
		prefix = *req.TagPrefix
	}
	if prefix != "" {
		src.TagPolicy = &state.TagPolicy{Prefix: prefix}
	}
	if req.UpdateIntervalHours > 0 {
		src.Update = &state.UpdateSpec{IntervalHours: req.UpdateIntervalHours}
	}
	st.Sources = append(st.Sources, src)
	return subscriptionView(&st.Sources[len(st.Sources)-1]), nil
}

// SetSubscriptionEnabled включает или выключает подписку целиком.
func SetSubscriptionEnabled(st *state.State, ref string, enabled bool) (SubscriptionView, bool, error) {
	i, err := findSubscription(st, ref)
	if err != nil {
		return SubscriptionView{}, false, err
	}
	src := &st.Sources[i]
	changed := src.Enabled != enabled && src.SetNodeEnabled(enabled)
	return subscriptionView(src), changed, nil
}

// SetFolderEnabled включает или выключает папку целиком.
func SetFolderEnabled(st *state.State, ref string, enabled bool) (FolderView, bool, error) {
	i, err := findFolder(st, ref)
	if err != nil {
		return FolderView{}, false, err
	}
	src := &st.Sources[i]
	changed := src.Enabled != enabled && src.SetNodeEnabled(enabled)
	return folderView(src), changed, nil
}

// DeleteSubscription удаляет подписку вместе с узлами; ссылки на них снимаются,
// как при DeleteFolder.
func DeleteSubscription(st *state.State, ref string) (*DeleteFolderResult, error) {
	i, err := findSubscription(st, ref)
	if err != nil {
		return nil, err
	}
	return deleteContainer(st, i), nil
}
