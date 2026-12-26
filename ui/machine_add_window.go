package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/components"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	addHintText = "Run `sudo sing-box lxd client add` on the machine you want to manage — it prints a one-time invite. Paste it below. The code burns after the first attempt; mint a fresh one if pairing fails."
)

// Окно добавления удалённой машины (SPEC 098).
//
// Отдельное окно, а не диалог: полей пять, приглашение длинное, а модальный
// попап в Fyne на высокой форме раздувается на весь экран (см. память
// проекта — Application.NewWindow вместо dialog для высоких форм).
//
// Раньше сопряжение жило в окне подключения вперемешку с настройками СВОЕГО
// демона. Оттуда росла путаница: Pair там затирал адрес локального демона,
// потому что поля были общие. Здесь окно занимается ровно одним — заводит
// новую запись в реестре машин.

// OpenAddMachineWindow открывает окно добавления машины.
// onAdded зовётся после успешного сопряжения (обновить список).
func OpenAddMachineWindow(ac *core.AppController, onAdded func()) {
	if ac == nil || ac.UIService == nil || ac.UIService.Application == nil {
		return
	}
	win := ac.UIService.Application.NewWindow(locale.T("Add remote machine"))

	// Приглашение печатает демон на самой машине: `адрес#отпечаток#код`.
	// Многострочное поле — строка длинная, и в однострочном её не видно
	// целиком, из-за чего легко вставить обрезанное.
	inviteEntry := widget.NewMultiLineEntry()
	inviteEntry.SetPlaceHolder(locale.T("address#fingerprint#code"))
	inviteEntry.Wrapping = fyne.TextWrapBreak
	inviteEntry.SetMinRowsVisible(3)

	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder(locale.T("Router, home VPS, … (defaults to the address)"))

	// Адрес подключения. Пусто = взять из приглашения.
	//
	// Нужен, потому что демон печатает в приглашении СВОЙ listen-адрес: при
	// listen 0.0.0.0 оттуда приезжает нерабочее значение, а при listen на
	// LAN-интерфейсе — адрес, по которому мы можем быть недоступны.
	addrEntry := widget.NewEntry()
	addrEntry.SetPlaceHolder(locale.T("host:port — leave empty to use the invite's address"))

	// Платформа машины — свойство записи реестра (§2.4): под неё собирается
	// её конфиг, и она же видна в строке списка. Спрашиваем сразу, чтобы не
	// пришлось искать это в правке после первого же Deploy.
	goosSelect := widget.NewSelect([]string{"linux", "darwin", "windows"}, nil)
	goosSelect.SetSelected("linux")
	goarchSelect := widget.NewSelect([]string{"amd64", "arm64", "arm", "386", "mips", "mipsle", "riscv64"}, nil)
	goarchSelect.SetSelected("amd64")

	// Секрет нужен только plain-h2c демону (dev на loopback); при mTLS
	// мандатом служит клиентский сертификат.
	secretEntry := widget.NewPasswordEntry()
	secretEntry.SetPlaceHolder(locale.T("only for a plain-h2c daemon; leave empty for mTLS"))

	// Колесо над полями двигает форму, а не уходит в поле.
	wheel := components.NewWheelThrough()
	inviteField, _ := wheel.WrapMultiline(inviteEntry, inviteEntry)

	// Обычный путь — одно приглашение: в нём уже есть и адрес, и отпечаток
	// сервера, а мандатом служит клиентский сертификат (mTLS).
	form := fynewidget.NewSettingsBlock("",
		fynewidget.NewWideRow(locale.T("Name"), "", wheel.Wrap(nameEntry)),
		fynewidget.NewWideRow(locale.T("Invite"), "", inviteField),
		fynewidget.NewSettingsRow(locale.T("Platform"), "", fynewidget.FitSelect(goosSelect)),
		fynewidget.NewSettingsRow(locale.T("Architecture"), "", fynewidget.FitSelect(goarchSelect)),
	)

	// Адрес и секрет нужны в двух узких случаях, поэтому спрятаны:
	//   - демон слушает 0.0.0.0 — в приглашении приезжает нерабочий адрес;
	//   - демон поднят на plain-h2c (dev на loopback) — там мандат Bearer.
	// Держать их в основной форме значило бы спрашивать при каждом
	// добавлении то, что почти всегда берётся из приглашения.
	advanced := fynewidget.NewFoldBlock(locale.T("Advanced (address, secret)"),
		fynewidget.NewWideRow(locale.T("Address"), "", wheel.Wrap(addrEntry)),
		fynewidget.NewWideRow(locale.T("Secret"), "", wheel.Wrap(secretEntry)),
	)

	hint := widget.NewLabel(locale.T(addHintText))
	hint.Wrapping = fyne.TextWrapWord

	// Команду выполняет пользователь НА САМОЙ МАШИНЕ (там свой путь к бинарю
	// и свой sudo), поэтому кнопки «открыть в терминале» тут нет — только
	// копирование: терминал открылся бы на этой машине, а нужен на той.
	inviteCmdRow := CommandRow(win, "Run this on the machine to get an invite:", func() (string, error) {
		return "sudo sing-box lxd client add", nil
	}, false)

	docsLink := widget.NewHyperlink(locale.T("How to install the daemon on a machine"), nil)
	_ = docsLink.SetURLFromString(constants.RemoteDaemonDocsURL)
	docsLink.OnTapped = func() {
		if err := platform.OpenURL(constants.RemoteDaemonDocsURL); err != nil {
			debuglog.ErrorLog("add machine: open docs link: %v", err)
			dialogs.ShowError(win, err)
		}
	}

	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord

	cancelBtn := widget.NewButton(locale.T("Cancel"), func() { win.Close() })
	importBtn := widget.NewButton(locale.T("Import from file…"), func() {
		importMachines(ac, win, func() {
			if onAdded != nil {
				onAdded()
			}
			win.Close()
		})
	})
	addBtn := widget.NewButton(locale.T("Add"), nil)
	addBtn.Importance = widget.HighImportance

	addBtn.OnTapped = func() {
		invite := strings.TrimSpace(inviteEntry.Text)
		if invite == "" {
			status.SetText(locale.T("Paste the invite printed by the daemon."))
			return
		}
		addBtn.Disable()
		status.SetText(locale.T("Pairing…"))

		// Сопряжение — блокирующий сетевой вызов (enroll по mTLS), поэтому в
		// горутине: недоступная машина отвечает по таймауту.
		go func() {
			registry := services.NewRemoteRegistry(ac.FileService.Layout.Data)
			entry, err := registry.PairWithAddr(invite, nameEntry.Text,
				strings.TrimSpace(addrEntry.Text), strings.TrimSpace(secretEntry.Text))
			if err == nil {
				// Платформа — отдельным шагом: PairWithAddr её не знает, а
				// генерация конфига машины берёт GOOS/GOARCH именно отсюда.
				if setErr := registry.SetPlatform(entry.ID, goosSelect.Selected, goarchSelect.Selected); setErr != nil {
					debuglog.WarnLog("add machine: set platform for %q: %v", entry.ID, setErr)
				}
			}
			fyne.Do(func() {
				addBtn.Enable()
				if err != nil {
					debuglog.WarnLog("add machine: pair failed: %v", err)
					// Код приглашения одноразовый и сгорает после первой
					// попытки — говорим об этом прямо, иначе пользователь
					// будет жать «Add» с тем же кодом.
					status.SetText(locale.Tf("Pairing failed: %v", err))
					return
				}
				debuglog.InfoLog("add machine: paired %q (%s)", entry.Name, entry.Addr)
				if onAdded != nil {
					onAdded()
				}
				win.Close()
			})
		}()
	}

	buttons := container.NewBorder(nil, nil, importBtn,
		container.NewHBox(cancelBtn, addBtn))

	body := fynewidget.NewCards(
		container.NewVBox(hint, wheel.Wrap(inviteCmdRow), docsLink),
		form,
		advanced.Block,
		status,
		buttons,
	)
	// Резервируем место под полосу прокрутки: с раскрытым Advanced форма
	// заведомо длиннее окна, а без gutter полоса ложится поверх правого края
	// полей ввода. Канонический хелпер проекта — тот же, что в окне
	// подключения и настройках.
	scroll := components.WrapInScrollWithGutter(body)
	wheel.SetScroll(scroll)
	fynewidget.SetWindowContent(win, container.NewPadded(scroll))
	win.SetOnClosed(func() { fynewidget.DestroyWindowToolTipLayer(win) })
	// Высота с запасом под раскрытый Advanced: при 520 форма упиралась в низ
	// окна и появлялась прокрутка на ровном месте.
	win.Resize(fyne.NewSize(520, 570))
	fynewidget.CenterOnScreen(win)
	win.Show()
}

// importMachines сливает в реестр машины из remote-daemons.json другой папки
// данных (прежняя portable-копия): уже известные адреса пропускаются.
// Ошибки — в окне win; импорт прошёл — сводка в главном окне и done.
func importMachines(ac *core.AppController, win fyne.Window, done func()) {
	fynewidget.PickNative(win, func() (string, bool, error) {
		return platform.PickOpenFile(locale.T("Load remote-daemons.json from another folder"), []string{"json"})
	}, func(path string, ok bool, err error) {
		if err != nil || !ok {
			if err == platform.ErrNativeDialogUnavailable {
				dialog.ShowError(fmt.Errorf("%s", locale.T("Native file dialog is unavailable. Install zenity or kdialog and try again.")), win)
			} else if err != nil {
				debuglog.WarnLog("add machine: open dialog: %v", err)
			}
			return
		}
		n, err := services.NewRemoteRegistry(ac.FileService.Layout.Data).ImportFrom(path)
		if err != nil {
			dialog.ShowError(fmt.Errorf("%s: %w", locale.T("Import failed"), err), win)
			return
		}
		dialog.ShowInformation(locale.T("Import"), locale.Tf("Imported %d remote servers", n), ac.UIService.MainWindow)
		done()
	})
}
