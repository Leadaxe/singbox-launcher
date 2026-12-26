# The look of the windows: theme and settings block

**🌐 Language**: English | [Русский](UI_STYLE.ru.md)

All launcher windows share one theme. It lives in `internal/uitheme` and is set once, in `core/uiservice`. The widgets are in `internal/fynewidget`. Change a color, a corner radius or a font in the theme, not in a window.

## Theme

`uitheme.New(mode)` takes `dark`, `light` or anything else; in the last case the look follows the system. The icons come from `internal/icons`, and whatever the theme does not set comes from the standard Fyne theme.

| What | Rule |
|---|---|
| Weight | Noto Sans Medium replaces bold. Fyne draws every button and tab in bold, so bold marked nothing. The font file takes 431 KB and has every character of the previous bold. Chinese comes from the system fonts, as before |
| Arrows | ← ↑ → ↓ are added to the Regular and Medium files by `internal/uitheme/font/add_arrows.py`. Without them Fyne takes the arrow, and the space after it, from a fallback font |
| Window size | `fynewidget.CenterOnScreen` shrinks a window that does not fit the screen (Windows and macOS). Call it after `Resize`. The main window is at least 560 high: Full HD at 150 % leaves about 640 |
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
- A changed setting has a reset button to the left of its field (`SetReset`, `SetChanged`); at the others it appears under the pointer.
- An action icon is inside the field, at its right edge: `FieldWithAction`. The edges of the fields and the switches are then on one line. A button with words stays beside the field.
- A multi-line field or a set of values goes under the name in full width: `SetWide`.
- `WithNote` adds an explanation to the whole block. A block of one row needs no title.
- Change the explanation with `SetNote`: an empty one takes no space. A hidden row leaves neither space nor a line.
- `SettingsContent` is a row of full width: a set of buttons, an error message.
- `NewWideRow` is a name with a field under it, `NewSwitchRow` a name with a switch, `NewFoldBlock` a block opened by a click on its first row (put its `Block` into the window).

## Window of blocks

- The content of a window is a column of blocks: `NewCards(block, block)`. A window with a form and buttons at the bottom is wrapped in `container.NewPadded`.
- `GroupCards` lays out a form that is already made of rows and `widget.Separator`: a separator ends a block.
- When content appears as it arrives, as in the windows of a server and a machine, use `NewSections`: add and remove anything in `body`, put `root` into the window. The title of a section is `SectionHeader`.
- Read-only details are `NewInfoBlock` or `NewInfoList`: dimmed names in a column, values that can be selected.
- To hide a row, set `row.Hidden = true`, then call `block.Refresh()`.
- New windows do not need `widget.Form` and `widget.Accordion`: rows and `NewFoldBlock` replace them.

## Waiting bar and tooltip

When you take a `widget.ProgressBarInfinite` off the screen, stop it: `StopWaitBar(bar)`, or `ClearBox(box)` instead of `box.RemoveAll()`. Otherwise it keeps moving and takes processor time.

A tooltip appears after 1.5 seconds. A button with words needs no tooltip that repeats them.

## Switch or checkbox

`fynewidget.Switch` is for any yes-or-no setting, also in a window where **Save** confirms it. It is a `widget.Check` with another look: the same fields, `OnChanged` and the space key. A click on the name of the row switches it too.

A checkbox stays where you mark several values of a list.

## List row

`fynewidget.ListRow` is one row for all lists: servers, sources, rules, DNS.

- Always visible: the icon, the name, one line of details, `AddAlways` (a switch, the choice of a direction). A warning is a part of the same line in its own color; it can be clicked and has its own tooltip.
- Under the pointer, on the selected row and from the keyboard: `AddAction`, `AddLeadAction` (the main action, in the place of the icon) and the `SetGrip` drag handle. The right-click menu has the same actions.
- `Selected` draws a frame, `Used` a blue shade on the left, `Off` dims the text.
- `SetServer` sets the name of a server. The name stays whole, with its flags and emoji; every server has the same icon on the left.
