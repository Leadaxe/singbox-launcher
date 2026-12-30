package aichat

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
)

// Long texts: the key is the English text itself (SPEC 111).
const (
	introText = "Describe a problem or what you want to set up. The assistant reads the app settings and logs and makes the changes itself. Keys, passwords and the secret part of subscription links are cut out of the settings; a list of more than 500 servers goes with an open link. What it does without asking is set in the chat settings." // l10n-key
	// Said before Activate, about everything the chat sends.
	activateConsentText = "By activating I agree that this data is sent to and processed on the servers of L×Box and AI services." // l10n-key
	dataConsentText     = "I agree that this data is sent to and processed on the servers of L×Box and AI services."               // l10n-key

	configKindText  = "Servers with addresses, rules, subscriptions. Keys, passwords and the secret part of subscription links are cut out; a list of more than 500 servers goes with an open link." // l10n-key
	deviceKindText  = "Operating system and its version, launcher and core versions, how the core is started."                                                                                       // l10n-key
	networkKindText = "Network interfaces with addresses, default routes, DNS, VPN on or off. Of a public address only the beginning is sent."                                                       // l10n-key

	deleteChatText = "It will disappear from this computer. On the server the conversation is kept for up to 30 days after the last message."                                                                                                                                             // l10n-key
	turnOffText    = "All conversations are removed from this device. On the server the conversations and the assistant's short notes about them are kept for up to 30 days. Your promo code can be entered again on any device, but the assistant will not remember past conversations." // l10n-key

	lxBoxStaysText       = "The L×Box chat stays."                                                                                                                                           // l10n-key
	lxBoxAboutText       = "News come here. Write if you have a question, an idea or something does not work."                                                                               // l10n-key
	writeConsentText     = "Your messages will be sent to the L×Box server."                                                                                                                 // l10n-key
	stopLettersText      = "No more answers will come. The messages stay on this computer; on the server they are kept for up to 30 days. To write again, you will need to agree once more." // l10n-key
	turnOffOwnText       = "All conversations are removed from this device. On the server the conversations and the assistant's short notes about them are kept for up to 30 days."          // l10n-key
	removeKeyOffText     = "Without the key the AI chat turns off and all conversations are erased from this device. On the server they are kept for up to 30 days."                         // l10n-key
	removeAddressOffText = "Without this address the AI chat turns off and all conversations are erased from this device. On the server they are kept for up to 30 days."                    // l10n-key
	noLinkOutsideText    = "No connection to %s directly, without the VPN. The VPN does not carry the launcher now: turn on “Enable TUN” in the Configurator settings."                      // l10n-key
	outsideAdviceText    = "The VPN does not carry the launcher now: turn on “Enable TUN” in the Configurator settings."                                                                     // l10n-key
	asksFirstText        = "Your own model will ask before every change. You can change this in the chat settings."                                                                          // l10n-key

	bypassOnText   = "The assistant does everything below without asking. It still asks before deleting data, stopping the VPN, changing a remote machine, sending a key to a new address or adding a server that opens this computer to others." // l10n-key
	bypassOffText  = "The assistant does what is on below without asking. It asks in the chat about the rest."                                                                                                                                    // l10n-key
	compressText   = "The assistant will remember the main things: your task, the settings and the changes made. It will forget the details of earlier messages and may ask again."                                                               // l10n-key
	undoAllText    = "The settings will return to how they were before the assistant's first change at %s. What you changed yourself after that will be undone too. The VPN may drop for a moment."                                               // l10n-key
	noRollbackText = "If the connection to the assistant is lost after this, the changes will not be undone automatically."                                                                                                                       // l10n-key

	supportIDText = "Your ID in the chat. If something is wrong, send it to the developer to find your conversations." // l10n-key

	resumedText = "Reading was interrupted when the app closed. It goes on now." // l10n-key

	emptyBypassText = "The assistant reads your settings and makes the changes itself. It asks before dangerous actions, such as deleting data." // l10n-key
	emptyAskText    = "The assistant asks before what you have not allowed in the chat settings."                                                // l10n-key
)

func levelName(l chatcore.Level) string {
	switch l {
	case chatcore.LevelLow:
		return locale.T("Low")
	case chatcore.LevelMedium:
		return locale.T("Medium")
	default:
		return locale.T("High")
	}
}

// activateError — why the code was not taken.
func activateError(r chatcore.ActivateResult) string {
	if r.Offline {
		return locale.T("No connection to the chat server.")
	}
	switch r.Code {
	case "code_invalid":
		return locale.T("This code does not exist. Check the letters and numbers.")
	case "code_used":
		return locale.T("This code is already taken by another device. Look for another one.")
	case "code_revoked":
		return locale.T("This code was revoked.")
	case "too_many_attempts":
		return locale.T("Too many attempts. Try again in an hour.")
	}
	if r.Message != "" {
		return r.Message
	}
	return r.Code
}

// keyName — whose key it is.
func keyName(k chatcore.KeyRef) string {
	switch k.Created {
	case "":
	case "uuid":
		return locale.T("the UUID made in this chat")
	default:
		return locale.T("the key made in this chat")
	}
	switch k.Origin {
	case chatcore.OriginNamed:
		if k.KeyNo > 0 {
			return locale.Tf("%s, key %d", k.Owner, k.KeyNo)
		}
		return k.Owner
	case chatcore.OriginWarp:
		return "WARP"
	case chatcore.OriginDebugAPI:
		return locale.T("Debug API")
	case chatcore.OriginLocalProxy:
		return locale.T("local proxy")
	case chatcore.OriginMessage:
		return locale.T("from your message")
	default:
		return locale.T("saved in the app")
	}
}

// present — a text of the server or of the model with the names of the keys in
// place of their labels.
func present(e chatcore.Entry, text string) string { return e.Present(text, keyInText) }

func keyInText(k chatcore.KeyRef) string {
	if k.KeyNo > 0 || k.Created != "" {
		return "[" + keyName(k) + "]"
	}
	return locale.Tf("[key: %s]", keyName(k))
}

func kindTitle(k chatcore.DataKind) string {
	switch k {
	case chatcore.KindConfig:
		return locale.T("App settings")
	case chatcore.KindLogs:
		return locale.T("Logs of the launcher and the core")
	case chatcore.KindDevice:
		return locale.T("Computer")
	default:
		return locale.T("Network")
	}
}

func kindText(k chatcore.DataKind) string {
	switch k {
	case chatcore.KindConfig:
		return locale.T(configKindText)
	case chatcore.KindLogs:
		return locale.T("May contain addresses of sites and servers.")
	case chatcore.KindDevice:
		return locale.T(deviceKindText)
	default:
		return locale.T(networkKindText)
	}
}

func kindTitles(kinds []chatcore.DataKind) string {
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		names = append(names, kindTitle(k))
	}
	return strings.Join(names, ", ")
}

func sortedNames(m map[string]chatcore.Used) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

const clockFormat = "15:04"

func noticeText(e chatcore.Entry) string {
	switch e.Notice {
	case chatcore.NoticeOffline:
		return locale.T("No connection to the chat server. Your message is not lost.")
	case chatcore.NoticeUpstream:
		return locale.T("The assistant did not answer. Your message is not lost.")
	case chatcore.NoticeCompressOffline:
		return locale.T("No connection to the chat server. The conversation was not compressed.")
	case chatcore.NoticeCompressFailed:
		return locale.T("The conversation was not compressed.")
	case chatcore.NoticeCompressShort:
		return locale.T("The conversation is short as it is")
	case chatcore.NoticeCompressDone:
		return locale.T("Already compressed")
	case chatcore.NoticeCompressBusy:
		return locale.T("Not now: the previous step is not finished")
	case chatcore.NoticeCodeLimit:
		return locale.T("The limit of this promo code is used up.")
	case chatcore.NoticeOwnModel:
		if e.Path != "" && !e.Answered {
			return noLinkText(providerName(e.Provider), e.Path, e.Exit)
		}
		return ownRefusalText(e)
	case chatcore.NoticeRevoked:
		return locale.T("Your promo code was revoked. The chat is closed on this device.")
	case chatcore.NoticeUndoFailed:
		return locale.T("The connection to the assistant was lost, and the changes could not be undone.")
	case chatcore.NoticeUndoAllFailed:
		return locale.T("The changes could not be undone.")
	case chatcore.NoticeStillOffline:
		return locale.T("The changes were undone, but there is still no connection to the assistant.")
	case chatcore.NoticeUndoAsk:
		return locale.T("There is no connection to the assistant after its changes. The settings have changed since then: undoing will remove those edits too.")
	case chatcore.NoticeUndoAskPlain:
		return locale.T("There is no connection to the assistant after its changes.")
	case chatcore.NoticeHourLimit, chatcore.NoticeDayLimit:
		if e.RetryAt != nil {
			return limitText(e, *e.RetryAt)
		}
	}
	return present(e, e.Text)
}

// compressBlockText — why a conversation cannot be compressed, in a word or two;
// empty — it can.
func compressBlockText(b chatcore.CompressBlock) string {
	switch b {
	case chatcore.CompressReadOnly:
		return locale.T("read only")
	case chatcore.CompressBusy:
		return locale.T("the assistant is busy")
	case chatcore.CompressCard:
		return locale.T("a card is waiting")
	case chatcore.CompressUnsent:
		return locale.T("a message was not sent")
	case chatcore.CompressShort:
		return locale.T("too short yet")
	}
	return ""
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// readOnlyText — why a conversation cannot be continued; empty — it can.
func readOnlyText(r chatcore.ReadOnly) string {
	switch r {
	case chatcore.ReadOnlyOld:
		return locale.T("The last message is more than 30 days old. This conversation can only be read.")
	case chatcore.ReadOnlyGone:
		return locale.T("The server no longer keeps this conversation. It can only be read.")
	case chatcore.ReadOnlyCode:
		return locale.T("This conversation was held with another promo code or key. It can only be read.")
	case chatcore.ReadOnlyBroken:
		return locale.T("The file of this conversation is damaged and cannot be read.")
	}
	return ""
}

// lxBoxName — the chat has one name in every language.
const lxBoxName = "L×Box" // l10n-exempt: a name

func teamName() string { return locale.T("L×Box team") }

// letterNote — what conversation a message is about: this computer has it no
// more.
func letterNote(e chatcore.Entry) string { return aboutConversation(e.Started, e.About) }

func aboutConversation(started *time.Time, about string) string {
	if started == nil {
		return locale.T("About an earlier conversation of yours")
	}
	date := dateText(*started, time.Now())
	if about == "" {
		return locale.Tf("About your conversation of %s", date)
	}
	return locale.Tf("About your conversation of %s: “%s”", date, about)
}

func messageDate(e chatcore.Entry) string {
	if e.At == nil {
		return ""
	}
	return dayText(*e.At, time.Now(), true)
}

// phaseText — what the launcher does after the changes; empty — nothing.
func phaseText(p chatcore.GuardPhase) string {
	switch p {
	case chatcore.PhaseChecking:
		return locale.T("Checking the connection to the assistant…")
	case chatcore.PhaseWaitingNetwork:
		return locale.T("Waiting for the network to check the connection…")
	case chatcore.PhaseInLine:
		return locale.T("Waiting until another conversation finishes changing the settings…")
	case chatcore.PhaseRestoring:
		return locale.T("Undoing the changes…")
	}
	return ""
}

// wayBackText — a line about the saved settings, a restore or the VPN turned on
// again.
func wayBackText(e chatcore.Entry) string {
	note := e.Text
	switch note {
	case chatcore.NoteRestartVPN, chatcore.NoteStartVPN, chatcore.NoteStopVPN, chatcore.NotePassword:
		note = locale.T(note)
	default:
		note = present(e, note)
	}
	text := ""
	switch {
	case e.Kind == chatcore.EntryAsksFirst:
		return locale.T(asksFirstText)
	case e.Kind == chatcore.EntrySaved && e.Elsewhere:
		return locale.T("Another conversation has changed the settings since. “Undo all” is there now.")
	case e.Kind == chatcore.EntrySaved && e.At != nil:
		return locale.Tf("The settings were kept until %s.", e.At.Local().Format(clockFormat))
	case e.Kind == chatcore.EntrySaved:
		return locale.T("Settings saved. You can bring them back with Undo all.")
	case e.Kind == chatcore.EntryVPNBack && note != "":
		return locale.Tf("The VPN did not turn back on: %s", note)
	case e.Kind == chatcore.EntryVPNBack && e.ByStop:
		return locale.T("The app turned the VPN back on.")
	case e.Kind == chatcore.EntryVPNBack:
		return locale.T("The changes stopped on an error. The app turned the VPN back on.")
	case e.All:
		text = locale.T("All changes were undone.")
	default:
		text = locale.T("The connection to the assistant was lost, the changes were undone.")
	}
	return strings.TrimSpace(text + " " + note)
}

// returnText — can the lost be brought back. Nothing is said of what is undone
// or refused; of what is done — only when it cannot be.
func returnText(e chatcore.Entry) string {
	switch {
	case e.State == chatcore.CardCancelled || e.Undone:
		return ""
	case e.CannotUndo:
		return locale.T("This cannot be undone.")
	case e.State != chatcore.CardDone:
		return locale.T("You can bring it back with “Undo all”.")
	}
	return ""
}

// undoNote — what "Undo all" does with what the batch has deleted; empty —
// nothing was or none of it comes back.
func undoNote(parts []chatcore.Entry) string {
	gone, back := 0, 0
	for _, e := range parts {
		for _, c := range e.Calls {
			if risky(c) && c.OK && c.Disabled == "" {
				gone++
				if !c.CannotUndo {
					back++
				}
			}
		}
	}
	switch back {
	case 0:
		return ""
	case gone:
		return locale.T("It brings back what was deleted too.")
	default:
		return locale.T("It brings back everything except what cannot be brought back.")
	}
}

func limitText(e chatcore.Entry, at time.Time) string {
	clock := at.Local().Format(clockFormat)
	if e.Notice == chatcore.NoticeHourLimit {
		limit := e.Limit
		if limit == 0 {
			limit = 100
		}
		return locale.Tf("You have sent %d messages in an hour. You can write again at %s.", limit, clock)
	}
	now := time.Now()
	if at.Before(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.Local)) {
		return locale.Tf("The assistant has reached its limit for today. It will be back at %s.", clock)
	}
	return locale.Tf("The assistant has reached its limit for today. It will be back tomorrow at %s.", clock)
}

// transcript — the conversation as a text: the messages and a line for every
// action. The answers of the launcher are not in it, keys go by their names,
// those made in this conversation too.
func transcript(v chatcore.View, now time.Time) string {
	parts := []string{fmt.Sprintf("singbox-launcher %s · AI chat · %s\nID %s",
		constants.AppVersion, now.Format("2006-01-02 15:04"), v.SupportID)}
	for _, e := range v.Entries {
		switch e.Kind {
		case chatcore.EntryUser:
			parts = append(parts, locale.T("You")+":\n"+e.Text)
		case chatcore.EntryAnswer:
			if e.Text != "" {
				parts = append(parts, locale.T("Assistant")+":\n"+e.PresentToCopy(e.Text, keyInText))
			}
		case chatcore.EntryMessage:
			who := teamName()
			if e.From == chatcore.FromAssistant {
				who = locale.T("Assistant")
			}
			if date := messageDate(e); date != "" {
				who += " (" + date + ")"
			}
			text := who + ":\n" + e.PresentToCopy(e.Text, keyInText)
			if e.Letter {
				text += "\n(" + letterNote(e) + ")"
			}
			if e.Button != nil {
				text += "\n" + e.Button.Label + ": " + e.Button.URL
			}
			parts = append(parts, text)
		case chatcore.EntryLater:
			head := locale.T("Assistant") + " (" + locale.T("asked later")
			if e.At != nil {
				head += ", " + e.At.Local().Format(clockFormat)
			}
			parts = append(parts, head+"):\n"+e.PresentToCopy(e.Text, keyInText))
		case chatcore.EntryData:
			if e.State == chatcore.CardDone {
				parts = append(parts, "✓ "+locale.Tf("Sent: %s", kindTitles(e.What)))
			} else {
				parts = append(parts, "✗ "+locale.T("Data request")+": "+kindTitles(e.What))
			}
		case chatcore.EntryRun:
			parts = append(parts, runTranscript(e))
		case chatcore.EntryUndone, chatcore.EntryVPNBack:
			parts = append(parts, "↩ "+wayBackText(e))
		case chatcore.EntryResumed:
			parts = append(parts, "✓ "+locale.T(resumedText))
		case chatcore.EntryCompressed:
			parts = append(parts, "— "+locale.T("The conversation is compressed"))
		case chatcore.EntryStopped:
			parts = append(parts, "■ "+locale.T("Stopped"))
		}
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func runTranscript(e chatcore.Entry) string {
	lines := make([]string, 0, len(e.Calls))
	for _, c := range e.Calls {
		mark := "✗"
		if c.OK {
			mark = "✓"
		}
		line := mark + " "
		if c.Label != "" {
			line += e.PresentToCopy(c.Label, keyInText) + " — "
		}
		line += callText(e, c)
		if e.State == chatcore.CardCancelled {
			line += " · " + locale.T("Cancelled")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// callText — "GET /state · 200": the call as the launcher runs it, not in the
// words of the model.
func callText(e chatcore.Entry, c chatcore.CallView) string {
	text := c.Method + " " + present(e, c.API)
	if c.Disabled != "" { // switched off instead of the deletion
		text = locale.T("Disabled") + " · " + present(e, c.Disabled)
	}
	if c.Done && !c.Skipped && c.Status > 0 {
		text += fmt.Sprintf(" · %d", c.Status)
	}
	return text
}
