package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/aichat"
)

// aiChatTabText — the caption of the tab; a dot says that there is something new
// in the chat.
func aiChatTabText(ac *core.AppController) string {
	return aichat.EntranceLabel(ac.AIChat())
}

func openAIChat(ac *core.AppController) {
	aichat.Open(ac.UIService.Application, ac.AIChat())
}

// createAIChatTab — the chat has a window of its own, choosing the tab opens it;
// here is what it is and the button to open it once more.
func createAIChatTab(ac *core.AppController) fyne.CanvasObject {
	button := widget.NewButtonWithIcon(locale.T("AI chat"), icons.AIChat, func() { openAIChat(ac) })
	button.Importance = widget.HighImportance
	if ac.AIChat() == nil {
		button.Disable()
	}
	heading := widget.NewLabelWithStyle(locale.T("AI assistant"), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	about := widget.NewLabel(locale.T("Ask in plain words: it finds why a site does not open and changes the settings for you."))
	about.Alignment = fyne.TextAlignCenter
	about.Wrapping = fyne.TextWrapWord

	return container.NewPadded(container.NewVBox(
		heading,
		about,
		container.NewHBox(layout.NewSpacer(), button, layout.NewSpacer()),
	))
}
