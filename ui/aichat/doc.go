// Package aichat is the window of the AI chat (SPEC 223): the screen of the
// access code, the conversation and the settings of the chat. What it shows and
// does goes through core/aichat.Controller; the conversation lives there, so
// the window may be closed at any time.
//
// Everything here runs in the UI thread, except the calls of the controller
// that wait for the server (Activate, TurnOff, Report, Rate): each goes in a
// goroutine of its own and comes back through fyne.Do.
package aichat
