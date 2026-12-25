package aichat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

const (
	foldersPath       = "/state/folders"
	subscriptionsPath = "/state/subscriptions"
)

// DeleteLoss — a folder or a subscription a waiting card deletes and how many
// servers go with it. Counted by the launcher: the model may not mention them.
type DeleteLoss struct {
	Subscription bool   `json:"subscription,omitempty"`
	Name         string `json:"name"`
	Servers      int    `json:"servers"`
}

// countLoss reads again what goes with the deletions of a card.
func (c *Controller) countLoss(e *entry) {
	var deletions []Call
	for _, call := range e.calls {
		if p := call.path(); call.Method == http.MethodDelete && (p == foldersPath || p == subscriptionsPath) {
			deletions = append(deletions, call)
		}
	}
	if len(deletions) == 0 {
		return
	}
	runner := c.runner
	var loss []DeleteLoss
	c.outside(func() {
		for _, call := range deletions {
			if l, ok := runner.lossOf(call); ok {
				loss = append(loss, l)
			}
		}
	})
	e.loss = loss
	c.changed()
}

// lossOf — false: the call deletes no servers, will be refused, or it is not known.
func (r *batchRunner) lossOf(call Call) (DeleteLoss, bool) {
	none := DeleteLoss{}
	type node struct {
		Kind     string `json:"kind"`
		FolderID string `json:"folder_id"`
	}
	// Groups and chains of a folder are not servers.
	count := func(nodes []node, folder string) (n int) {
		for _, x := range nodes {
			if x.Kind != "auto" && x.Kind != "chain" && (folder == "" || x.FolderID == folder) {
				n++
			}
		}
		return n
	}
	ask := func(q Call, out any) bool {
		status, raw := r.call(q, true)
		return status == http.StatusOK && json.Unmarshal(raw, out) == nil
	}

	if call.path() == subscriptionsPath {
		q, ok := r.deleteParams(call, "subscription")
		if !ok || q.Get("subscription") == "" {
			return none, false
		}
		var res struct {
			Subscription struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			} `json:"subscription"`
			Nodes []node `json:"nodes"`
		}
		if !ask(Call{Method: http.MethodGet, API: subscriptionsPath + "?" + q.Encode(), class: ClassRead}, &res) {
			return none, false
		}
		loss := DeleteLoss{Subscription: true, Name: res.Subscription.Name, Servers: count(res.Nodes, "")}
		if u, err := url.Parse(res.Subscription.URL); loss.Name == "" && err == nil {
			loss.Name = u.Host // the rest of the address is a key
		}
		return loss, loss.Servers > 0
	}

	q, ok := r.deleteParams(call, "folder", "with_nodes")
	if with := q.Get("with_nodes"); !ok || with != "1" && with != "true" {
		return none, false // a folder with servers is not deleted without it
	}
	// The command that looks for the folder as the deletion does; nothing is
	// written.
	var found struct {
		DryRun bool `json:"dry_run"`
		Folder struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"folder"`
	}
	try := url.Values{"folder": {q.Get("folder")}, "dry_run": {"1"}}
	if !ask(Call{Method: http.MethodPatch, API: enabledAPI(foldersPath) + "?" + try.Encode(),
		Body: map[string]any{"enabled": false}, class: ClassChange}, &found) || !found.DryRun || found.Folder.ID == "" {
		return none, false
	}
	var all struct {
		Servers []node `json:"servers"`
	}
	if !ask(Call{Method: http.MethodGet, API: "/state/servers", class: ClassRead}, &all) {
		return none, false
	}
	loss := DeleteLoss{Name: found.Folder.Name, Servers: count(all.Servers, found.Folder.ID)}
	return loss, loss.Servers > 0
}

// deleteParams — the parameters of a deletion, with the keys: the API takes them
// in the address and in the body, the address counts more. false — the call will
// be refused.
func (r *batchRunner) deleteParams(call Call, names ...string) (url.Values, bool) {
	api, err := r.labels.restoreAPI(call.API)
	if err != nil {
		return nil, false
	}
	u, err := url.Parse(api)
	if err != nil {
		return nil, false
	}
	q := u.Query()
	if emptyBody(call.Body) {
		return q, true
	}
	body, err := r.labels.restoreBody(call.Body)
	if err != nil {
		return nil, false
	}
	fields, ok := body.(map[string]any)
	if text, isText := body.(string); isText {
		ok = unmarshalNumbers([]byte(text), &fields) == nil
	}
	if !ok {
		return nil, false
	}
	for name, value := range fields {
		known := false
		for _, n := range names {
			known = known || n == name
		}
		switch value.(type) {
		case string, bool, float64, json.Number:
		default:
			known = false
		}
		if !known {
			return nil, false
		}
		if !q.Has(name) {
			q.Set(name, fmt.Sprint(value))
		}
	}
	return q, true
}
