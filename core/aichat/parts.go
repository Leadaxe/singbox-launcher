package aichat

import (
	"encoding/json"
	"net/http"
	"strings"
)

const enabledSuffix = "/enabled"

// batchParts divides a batch into the parts that are asked about one by one:
// ordinary actions in a row are one part, deletions and other dangerous calls in
// a row — another. The window shows them on one card. The order of
// the calls stays; a read goes with its neighbours.
//
// From a call that stops a core to the one that starts it again is one piece:
// the computer must not wait for an answer to a card without a connection.
func batchParts(calls []Call) [][]Call {
	if !needsCard(calls) {
		return [][]Call{calls}
	}
	var out [][]Call
	var kind CallClass // of the part being collected; ClassRead — reads so far
	for i := 0; i < len(calls); {
		end := outageEnd(calls, i)
		block := calls[i:end]
		i = end
		k := ClassRead
		switch {
		case isDangerous(block):
			k = ClassDangerous
		case needsCard(block):
			k = ClassChange
		}
		if len(out) == 0 || k != ClassRead && kind != ClassRead && k != kind {
			out = append(out, nil)
			kind = ClassRead
		}
		last := len(out) - 1
		out[last] = append(out[last], block...)
		if kind == ClassRead {
			kind = k
		}
	}
	return out
}

// outageEnd — where the piece that begins with the call i ends: after the start
// of the core this call stops, otherwise right after the call.
func outageEnd(calls []Call, i int) int {
	path := strings.TrimSuffix(calls[i].path(), "/")
	if s := segments(path); calls[i].Method == http.MethodPost &&
		(path == stopPath || len(s) == 5 && s[0] == "remote" && s[3] == "core" && s[4] == "stop") {
		start := strings.TrimSuffix(path, "stop") + "start"
		for k := i + 1; k < len(calls); k++ {
			if calls[k].Method != http.MethodPost {
				continue
			}
			if p := strings.TrimSuffix(calls[k].path(), "/"); p == start || path == stopPath && p == reconnectPath {
				return k + 1
			}
		}
	}
	return i + 1
}

// enabledAPI — the switch of the thing a deletion names: its path with
// "/enabled" at the end and the same query.
func enabledAPI(api string) string {
	path, rest := api, ""
	if i := strings.IndexAny(api, "?#"); i >= 0 {
		path, rest = api[:i], api[i:]
	}
	return strings.TrimSuffix(path, "/") + enabledSuffix + rest
}

// switchOff — the call that switches off what c deletes; false — the API of
// this build has no such command.
func (c *classifier) switchOff(call Call) (Call, bool) {
	// The API takes the parameters of a deletion in the body too: without them
	// the switch would go to another thing.
	if call.Method != http.MethodDelete || !emptyBody(call.Body) {
		return Call{}, false
	}
	off := c.classified(Call{
		Label: call.Label, Method: http.MethodPatch, API: enabledAPI(call.API), Body: map[string]any{"enabled": false},
	})
	parts := segments(off.path())
	for _, r := range c.routes {
		if r.Method == off.Method && strings.HasSuffix(r.Path, enabledSuffix) && matchRoute(r.Path, parts) >= 0 {
			return off, true
		}
	}
	return Call{}, false
}

func emptyBody(body any) bool {
	switch b := body.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(b) == ""
	case map[string]any:
		return len(b) == 0
	}
	return false
}

// canDisable — what the call deletes is on now and can be switched off: the
// launcher tries the command without writing anything.
func (r *batchRunner) canDisable(call Call) bool {
	off, ok := r.switchOff(call)
	if !ok {
		return false
	}
	sep := "?"
	if strings.Contains(off.API, "?") {
		sep = "&"
	}
	off.API += sep + "dry_run=1"
	status, raw := r.call(off, true)
	var res struct {
		DryRun  bool `json:"dry_run"`
		Changed bool `json:"changed"`
	}
	return status == http.StatusOK && json.Unmarshal(raw, &res) == nil && res.DryRun && res.Changed
}
