// File subscription_refresh_endpoint.go — POST /state/subscriptions/refresh:
// загрузить одну подписку, как кнопка Refresh её строки (по образцу L×Box —
// POST /subs/{id}/refresh).
package debugapi

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/constants"
)

// ErrSubscriptionGone — пока подписка грузилась, её удалили, выключили или
// сменили ей адрес; ответ провайдера не взят.
var ErrSubscriptionGone = errors.New("the subscription was deleted, switched off or got another address while it was loading: the answer was dropped, nothing was changed")

// SubscriptionRefresh — исход загрузки одной подписки.
type SubscriptionRefresh struct {
	Changed        bool     // состав или содержимое узлов сменились
	Added, Removed []string // теги узлов
	Failure        string   // не загрузилась: причина; узлы прежние
}

// apiAnswer — ответ команды, готовый к записи.
type apiAnswer struct {
	status int
	out    map[string]any
}

func (s *Server) subscriptionRefresh(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	wait, ok := coreCommand(w, r)
	if !ok || !guardStateSchema(w, acc) {
		return
	}
	if s.launcher.RefreshSubscription == nil {
		writeNoAction(w)
		return
	}
	st, err := acc.load()
	if err != nil {
		writeJSON(w, stateErrStatus(err), map[string]any{"error": err.Error()})
		return
	}
	sub, _, err := stateedit.GetSubscription(st, r.URL.Query().Get("subscription"))
	if err == nil && sub.URL == "" {
		err = &stateedit.FieldError{Field: "url", Msg: "the subscription has no address: set it with PATCH /state/subscriptions. Nothing was changed"}
	}
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	if wait == 0 {
		res := s.refreshSubscription(acc, sub.ID)
		writeJSON(w, res.status, res.out)
		return
	}
	done := make(chan apiAnswer, 1)
	go func() { done <- s.refreshSubscription(acc, sub.ID) }()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case res := <-done:
		writeJSON(w, res.status, res.out)
	case <-timer.C:
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{"error": map[string]any{
			"code": "still_loading",
			"message": fmt.Sprintf("the subscription is still loading after %d s, the download goes on: its nodes are the previous ones, read GET /state/subscriptions?subscription= later",
				int(wait/time.Second)),
		}})
	}
}

// refreshSubscription — загрузка, извещение открытого окна и сборка.
func (s *Server) refreshSubscription(acc stateAccess, id string) apiAnswer {
	res, err := s.launcher.RefreshSubscription(acc.owner, id)
	switch {
	case errors.Is(err, ErrSubscriptionGone):
		return apiAnswer{http.StatusConflict, map[string]any{"error": err.Error()}}
	case err != nil:
		return apiAnswer{stateErrStatus(err), map[string]any{"error": err.Error()}}
	}
	out := map[string]any{}
	s.subscriptionNow(acc, id, out)
	if res.Failure != "" {
		out["error"] = "the subscription was not downloaded, its previous nodes stay: " + res.Failure
		return apiAnswer{http.StatusBadGateway, out}
	}
	out["changed"] = res.Changed
	out["added"], out["removed"] = append([]string{}, res.Added...), append([]string{}, res.Removed...)
	if !res.Changed {
		out["ok"], out["config_rebuilt"] = true, false
		return apiAnswer{http.StatusOK, out}
	}
	target := constants.ConfigTargetLocal
	if acc.owner != "" {
		target = constants.ConfigTargetRemote
	}
	s.facade.NotifyStateChanged(target, acc.owner)
	s.finishStateEdit(acc, out)
	return apiAnswer{http.StatusOK, out}
}

// subscriptionNow кладёт в ответ подписку, как она лежит сейчас.
func (s *Server) subscriptionNow(acc stateAccess, id string, out map[string]any) {
	st, err := acc.load()
	if err != nil {
		return
	}
	if view, _, err := stateedit.GetSubscription(st, id); err == nil {
		out["subscription"] = view
		s.fillSourceTargets(acc, st, out)
	}
}
