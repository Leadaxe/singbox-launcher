package nettools

// SiteAnswer — what the HTTP status of a site means for the person: it opens, it
// refuses this address or its own server fails. The same rule in the L×Box app.
type SiteAnswer int

const (
	SiteOpens SiteAnswer = iota
	SiteRefuses
	SiteFails
)

// SiteAnswerOf — 401 opens: the site asks to sign in. 0, the status is not known, counts as opened: the classic engine
// tells only that the site has answered.
func SiteAnswerOf(status int) SiteAnswer {
	switch {
	case status == 403 || status == 407 || status == 429 || status == 451:
		return SiteRefuses
	case status >= 500 && status <= 599:
		return SiteFails
	}
	return SiteOpens
}

// Answer — of a way the site has answered through; false — it has not.
func (r ExitResult) Answer() (SiteAnswer, bool) {
	if r.Outcome != OutcomeOK {
		return SiteOpens, false
	}
	if r.HTTPStatus == nil {
		return SiteOpens, true
	}
	return SiteAnswerOf(*r.HTTPStatus), true
}

// Opens — the site has opened this way.
func (r ExitResult) Opens() bool {
	answer, ok := r.Answer()
	return ok && answer == SiteOpens
}
