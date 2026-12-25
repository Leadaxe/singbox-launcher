package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/aichat"
)

// aiChatTabIcon — a dot on it says that there is something new in the chat.
func aiChatTabIcon(ac *core.AppController, selected bool) fyne.Resource {
	if chat := ac.AIChat(); chat != nil && chat.Unseen() {
		return icons.AIChatNew(selected)
	}
	return icons.AIChat
}

func openAIChat(ac *core.AppController) {
	aichat.Open(ac.UIService.Application, ac.AIChat())
}

// createAIChatTab — the chat has a window of its own, choosing the tab opens it;
// here is what it is and the button to open it once more.
func createAIChatTab(ac *core.AppController) fyne.CanvasObject {
	button := widget.NewButtonWithIcon(locale.T("Chats"), icons.AIChat, func() { openAIChat(ac) })
	button.Importance = widget.HighImportance
	if ac.AIChat() == nil {
		button.Disable()
	}
	heading := widget.NewLabelWithStyle(locale.T("AI assistant"), fyne.TextAlignCenter, uitheme.Heading)
	about := widget.NewLabel(locale.T("Ask in plain words: it finds why a site does not open and changes the settings for you."))
	about.Alignment = fyne.TextAlignCenter
	about.Wrapping = fyne.TextWrapWord

	return container.NewPadded(container.NewVBox(
		heading,
		about,
		container.NewHBox(layout.NewSpacer(), button, layout.NewSpacer()),
	))
}
