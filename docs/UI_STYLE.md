# The look of the windows: theme and settings block

**🌐 Language**: English | [Русский](UI_STYLE.ru.md)

All launcher windows share one theme. It lives in `internal/uitheme` and is set once, in `core/uiservice`. The widgets are in `internal/fynewidget`. Change a color, a corner radius or a font in the theme, not in a window.

## Theme

`uitheme.New(mode)` takes `dark`, `light` or anything else; in the last case the look follows the system. The icons come from `internal/icons`, and whatever the theme does not set comes from the standard Fyne theme.

| What | Rule |
|---|---|
| Weight | Noto Sans Medium replaces bold. Fyne draws every button and tab in bold, so bold marked nothing. The font file takes 431 KB and has every character of the previous bold. Chinese comes from the system fonts, as before |
| Heading | Style `uitheme.Heading`: real bold. `fyne.TextStyle{Bold: true}` is drawn as Medium |
| Explanation | Color `uitheme.ColorMuted`, contrast of at least 4.5:1 on a window, a block, a field and a button in both themes |
| Disabled | Color `theme.ColorNameDisabled`, clearly dimmer than an explanation |
| Block background | Color `uitheme.ColorCard` |

When you change a text color, calculate the contrast again.

## Explanation

Create a muted label with `fynewidget.NewNote(text)`. When the importance changes while the window is open, use `fynewidget.NewLabel(text)` and set `widget.LowImportance`. For a label with a tooltip use `fynewidget.NewTipLabel`.

`widget.NewLabel` with `widget.LowImportance` does not suit an explanation: Fyne paints it in the color of disabled text, and a theme cannot change that. Such a label is right in one case: it names a disabled field.

## Blue button

A window has one blue button (`widget.HighImportance`): the action the window is opened for. **Close**, **Cancel**, **Prev** and the buttons in list rows are ordinary. Deletion stays red (`widget.DangerImportance`). A toggle button, such as "!" of a filter, is blue while it is on: that is its state.

## Settings block

```go
fynewidget.NewSettingsBlock(locale.T("Connection"),
	fynewidget.NewSettingsRow(locale.T("Auto-ping on connect"), "", autoPing),
	fynewidget.NewSettingsRow(locale.T("Default update interval:"), note, fynewidget.FixedWidth(90, entry)),
	fynewidget.SettingsContent(buttons),
)
```

- A row has the name with the explanation under it on the left, and a switch, a field or a list on the right. The row removes the colon at the end of the name.
- When the width is not enough, a wide field goes under the name; a switch stays on the right.
- Change the explanation with `SetNote`: an empty one takes no space. A hidden row leaves neither space nor a line.
- `SettingsContent` is a row of full width: a set of buttons, an error message.

## Switch or checkbox

`fynewidget.Switch` is for a setting that acts at once. It is a `widget.Check` with another look: the same fields, `OnChanged` and the space key. A click on the name of the row switches it too.

A checkbox stays in lists where you choose items and where a button confirms the choice.
