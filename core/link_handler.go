package core

// Кто открывает ссылки lxbox:// (SPEC 220): состояние и галка в Settings,
// удаление своей записи при очистке данных. Сама запись — internal/linkscheme.

import (
	"fmt"
	"runtime"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/linkscheme"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// LinkHandlerState — состояние галки «Open lxbox:// links in this app».
type LinkHandlerState struct {
	linkscheme.Status
	// Locked — экземпляр повышен через UAC: запись пользовательская, а
	// повышение могло пойти под другой учётной записью. Кроме win7-32: та
	// всегда работает от администратора, обычного запуска у неё нет.
	Locked bool
	// Permanent — macOS: схему объявляет сама программа, снять её нельзя.
	Permanent bool
}

func linkHandlerState(st linkscheme.Status) LinkHandlerState {
	return LinkHandlerState{
		Status:    st,
		Locked:    runtime.GOARCH != "386" && platform.ElevatedViaUAC(),
		Permanent: runtime.GOOS == "darwin" && st.Holder == linkscheme.HolderThis,
	}
}

// LinkHandlerState спрашивает систему, кто открывает ссылки. На Linux
// запускает xdg-mime — звать не из UI-потока.
func (ac *AppController) LinkHandlerState() LinkHandlerState {
	exe, err := paths.Executable()
	if err != nil {
		debuglog.WarnLog("links: executable path: %v", err)
		return linkHandlerState(linkscheme.Status{})
	}
	st, err := linkscheme.CurrentStatus(linkscheme.Native(), exe)
	if err != nil {
		debuglog.WarnLog("links: %v", err)
	}
	return linkHandlerState(st)
}

// SetLinkHandler назначает этот лаунчер для ссылок (on) или снимает его
// запись. Может ждать окна UAC — звать не из UI-потока.
func (ac *AppController) SetLinkHandler(on bool) error {
	exe, err := paths.Executable()
	if err != nil {
		return fmt.Errorf("executable path: %w", err)
	}
	st, err := linkscheme.Set(linkscheme.Native(), exe, on)
	if err != nil {
		debuglog.WarnLog("links: set %v: %v", on, err)
		return err
	}
	debuglog.InfoLog("links: set %v, now opened by %q", on, st.Handler.Label())
	return nil
}

// LinkRecord — где лежит запись пользователя на этот exe; "" — её нет.
func (ac *AppController) LinkRecord() string {
	exe, err := paths.Executable()
	if err != nil {
		return ""
	}
	return linkscheme.Native().OwnRecord(exe)
}

// removeLinkRecordText снимает свою запись и возвращает строку итога для
// stdout очистки данных (без перевода, как весь вывод CLI).
func removeLinkRecordText(exe string) string {
	sys := linkscheme.Native()
	record := sys.OwnRecord(exe)
	if record == "" {
		return ""
	}
	if err := sys.RemoveOwnRecord(exe); err != nil {
		return "Failed: " + record + ": " + err.Error() + "\n"
	}
	return "Removed: " + record + "\n"
}
