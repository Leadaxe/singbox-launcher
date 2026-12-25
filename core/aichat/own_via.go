package aichat

import "time"

// ─── "Go through the L×Box server" ───

// serverService — a service the chat server can ask by itself; ID — its name in
// the protocol.
type serverService struct{ ID, Name string }

// serverServices — by the exact clean address typed by the person. The list is
// in the code of the server, it takes no address: a similar one is a foreign one.
var serverServices = map[string]serverService{
	"https://api.openai.com/v1":    {"openai", "OpenAI"},
	"https://openrouter.ai/api/v1": {"openrouter", "OpenRouter"},
	"https://api.deepseek.com":     {"deepseek", "DeepSeek"},
	"https://api.deepseek.com/v1":  {"deepseek", "DeepSeek"},
}

func (o ownModel) onServer() (serverService, bool) {
	s := o.service()
	if !s.Custom {
		return serverService{s.ID, s.Name}, s.ID == ServiceGoogle
	}
	x, ok := serverServices[o.Address]
	return x, ok
}

// serverAsks — the requests to the model are sent by the L×Box server and not by
// this computer.
func (o ownModel) serverAsks() bool {
	_, ok := o.onServer()
	return ok && o.Via
}

// offersServer — the name of the service that refused by country, when the
// server may be asked in its place; "" — there is nothing to offer.
func (o ownModel) offersServer(r *reply) string {
	if s, ok := o.onServer(); ok && !o.Via && (r.placeRefused || r.region) {
		return s.Name
	}
	return ""
}

// ServerName — what the texts call the service the L×Box server can ask; "" —
// it cannot.
func (i OwnInput) ServerName() string {
	s, _ := i.model(false).onServer()
	return s.Name
}

// GoViaServer — "Through the L×Box server" on the card of a refusal by country:
// the setting is turned on and the same step goes again. false — the card is
// gone or is about another service.
func (c *Controller) GoViaServer(id int64) bool {
	c.mu.Lock()
	e, own := c.find(id, EntryNotice), c.device.Own
	ok := e != nil && own != nil && !c.busy && e.askServer != ""
	if ok {
		s, _ := own.onServer()
		ok = s.Name == e.askServer
	}
	if ok {
		e.askServer = ""
		copied := *own
		copied.Via = true
		c.device.Own = &copied
		c.store.writeDevice(c.device)
		c.keep()
		c.changed()
	}
	c.mu.Unlock()
	if ok {
		c.Retry()
	}
	return ok
}

// NotViaServer — "Not now": an ordinary refusal with "Try again" is left.
func (c *Controller) NotViaServer(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.find(id, EntryNotice); e != nil && e.askServer != "" {
		e.askServer = ""
		c.keep()
		c.changed()
	}
}

// ─── the usage the server tells ───

// countedStep — what is counted already of a step the server asked the model for.
type countedStep struct {
	conversation string
	seq          int
	models       map[string]Used
}

// countedSteps — a step is not repeated after the next one, a check goes beside
// the conversation.
const countedSteps = 20

// countServer — the server names all that was spent on the step so far, a repeat
// has the same numbers in it: the difference is added.
func (c *Controller) countServer(conversation string, seq int, used map[string]Used) {
	if len(used) == 0 {
		return
	}
	var step *countedStep
	for i := range c.counted {
		if c.counted[i].conversation == conversation && c.counted[i].seq == seq {
			step = &c.counted[i]
		}
	}
	if step == nil {
		if len(c.counted) >= countedSteps {
			c.counted = append([]countedStep(nil), c.counted[1:]...)
		}
		c.counted = append(c.counted, countedStep{conversation, seq, map[string]Used{}})
		step = &c.counted[len(c.counted)-1]
	}
	for model, all := range used {
		was := step.models[model]
		more := Used{positive(all.Requests - was.Requests), positive(all.Tokens - was.Tokens)}
		if more == (Used{}) {
			continue
		}
		step.models[model] = was.plus(more)
		c.addUsage(model, more, conversation)
	}
}

func positive(n int) int {
	if n < 0 {
		return 0
	}
	return n
}

// addUsage — requests that reached the provider.
func (c *Controller) addUsage(model string, used Used, conversation string) {
	if c.device.Token == "" {
		return // the chat is off already, the usage is erased
	}
	u := c.usage().plus(model, used, time.Now(), conversation, c.id)
	c.device.OwnUsage = &u
	c.store.writeDevice(c.device)
	c.changed()
}

// usedIn — `own_used` of an answer.
func usedIn(v any) map[string]Used {
	list, _ := v.(map[string]any)
	out := map[string]Used{}
	for model, x := range list {
		if m, ok := x.(map[string]any); ok {
			requests, _ := number(m["requests"])
			tokens, _ := number(m["tokens"])
			out[model] = Used{positive(int(requests)), positive(int(tokens))}
		}
	}
	return out
}
