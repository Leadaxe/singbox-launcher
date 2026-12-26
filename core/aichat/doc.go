// Package aichat is the AI chat of the launcher without its window (SPEC 223):
// the exchange with the chat server, the labels in place of keys, the calls of
// the Debug API the assistant makes and the course of the conversation. The
// behaviour is that of the chat of L×Box (its task 802).
//
// # For the window
//
// There is one Controller in the process, core.AppController.AIChat. The
// conversations live in it: the window may be closed at any time.
//
//	c.Load()                      // at the start of the launcher: from the disk, no network
//	c.Open()                      // the window is opened
//	stop := c.Subscribe(redraw)   // after every change, in a goroutine of the chat
//	v := c.View()                 // a copy of everything there is to draw
//	c.MarkSeen()                  // the window is in focus and shows the last entry
//
// Several conversations: Chats — the list, OpenChat puts one on the screen,
// NewConversation — an empty one, DeleteChat. View and the methods without a
// number are about the one on the screen; the others go on by themselves, see
// chats.go. The numbers of the entries are common: Approve and the like find
// their conversation.
//
// Two ways to turn the chat on — while !v.Active && !v.Closed: a promo code or
// ConnectOwn, a key of the person (KeepOwn saves it without connecting; v.Own is
// the connected model, CheckLink — "Check connection"). Activate(code) blocks
// for the time of the request (not in the UI thread) and says OK, Offline or
// the Code of the error with the Message of the server.
//
// The L×Box chat — LxBox: the news and the messages to a person, there while the
// AI chat is off too. OpenLxBox and SeeLxBox — it is on the screen; MayWrite, then
// AgreeToWrite, then WriteLetter; StopLetters. See lxbox.go.
//
// The conversation — v.Entries in order, by Entry.Kind:
//
//   - user, answer, later — messages: Text. An answer can be reported
//     (Report). Text of an answer is light Markdown;
//   - data — while State is waiting, a card: Text says why, What — the kinds;
//     Approve sends them, Decline refuses. Then a service line;
//   - run — a card if Changes, Dangerous makes it red; a batch of reads is a
//     card only while it waits, then a service line per call. Approve runs it,
//     Decline cancels. CallView.Body unfolds; Lost — "What will be lost";
//   - message — the L×Box team wrote: From, At, Text, Button. The launcher asks for
//     them by itself, see poll.go; FinishChat makes it rare, Send frequent again;
//   - compressed — the assistant remembers a summary of what is above, see
//     CompressChat;
//   - rating — "How was the conversation?": Rate; Good is set after it;
//   - notice — Notice says which text to show, RetryAt and Limit fill it in;
//     notices other than message and revoked offer Retry while v.CanRetry.
//
// Texts of a server or of the model may hold labels of keys: put every one of
// them (Text, Lost, Label, API, Body, Errors) through Entry.Present with a
// function that names a KeyRef. The text of the person is shown as it is.
//
// Below the entries: three dots while v.Busy, next to them v.Status; the input
// is open while v.CanWrite, Send returns false otherwise. v.UsedPercent — the
// spent limit. v.Closed — the code was revoked: EnterAnotherCode in place of
// the input. Unseen — the mark on the entrance to the chat. A window that asks
// about the links of a message: NewLinks, then SendWith, both not on its thread.
//
// The settings: SetPermissions, SetLevel (they work from the next step),
// AccessCode, View.SupportID, TurnOff
// (blocks; false — no connection, nothing has changed). "Save conversation"
// is made by the window from View.
//
// Activate, TurnOff, Report and Rate block for the time of a request; Load and
// Open read files. The rest is quick.
//
// # Rules that keep the keys here
//
//   - the key of the own model goes in the header of modelCaller.do only, to the
//     address it was saved with; deliver crosses it out of everything for the chat server,
//     keep and writeAnswers — out of everything for the disk;
//   - whatever leaves goes through secretLabels: the documents by mask, the
//     texts by maskText; before every send secretCollector reads the keys of
//     the launcher again. The journals leave as they are;
//   - labels turn back into keys only in batchRunner.call, for a call that is
//     not a read, inside a batch that was allowed;
//   - what a call may do is said by the class in the API description, not by
//     the model; a command without a class is dangerous, /aichat/* is refused;
//   - a key next to an address its own server does not have waits for a card
//     whatever the permissions are.
package aichat
