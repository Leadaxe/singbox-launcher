package linkscheme

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#include <stdlib.h>

// Реализация — system_darwin.m.
char *launcherLinkHandlerPath(const char *scheme);
char *launcherSetLinkHandler(const char *scheme, const char *bundlePath);
void launcherInstallLinkEvent(void);
*/
import "C"

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"
)

// launchServices — macOS: схему объявляет Info.plist бандла, программу
// выбирает LaunchServices.
type launchServices struct{}

// Native — запись схемы в этой системе.
func Native() System { return launchServices{} }

func (launchServices) Current() (*Handler, error) {
	scheme := C.CString(Scheme)
	defer C.free(unsafe.Pointer(scheme))
	p := C.launcherLinkHandlerPath(scheme)
	if p == nil {
		return nil, nil
	}
	defer C.free(unsafe.Pointer(p))
	path := C.GoString(p)
	return &Handler{Exe: path, Name: strings.TrimSuffix(filepath.Base(path), ".app")}, nil
}

func (launchServices) Register(exe string) error {
	bundle := bundleOf(exe)
	if bundle == exe {
		return errors.New("macOS opens links only in an app bundle (.app)")
	}
	scheme, path := C.CString(Scheme), C.CString(bundle)
	defer C.free(unsafe.Pointer(scheme))
	defer C.free(unsafe.Pointer(path))
	if msg := C.launcherSetLinkHandler(scheme, path); msg != nil {
		defer C.free(unsafe.Pointer(msg))
		return errors.New(C.GoString(msg))
	}
	return nil
}

// Unregister: схему объявляет сам бандл, и система вернула бы её при
// следующем обращении к нему. Галка на macOS поэтому не снимается.
func (launchServices) Unregister(string) error {
	return errors.New("macOS sets this up itself while the app is installed")
}

func (launchServices) OwnRecord(string) string      { return "" }
func (launchServices) RemoveOwnRecord(string) error { return nil }

var linkEvent struct {
	sync.Mutex
	onLink func(string)
}

// HandleOpenURL принимает ссылки, которые macOS отдаёт запущенному или
// только что запущенному приложению. Звать с главного потока до создания
// первого окна: событие, с которым приложение запустили, приходит ещё при
// запуске NSApplication. onLink зовётся на главном потоке.
func HandleOpenURL(onLink func(string)) {
	linkEvent.Lock()
	linkEvent.onLink = onLink
	linkEvent.Unlock()
	C.launcherInstallLinkEvent()
}

//export launcherLinkOpened
func launcherLinkOpened(link *C.char) {
	linkEvent.Lock()
	f := linkEvent.onLink
	linkEvent.Unlock()
	if f != nil {
		f(C.GoString(link))
	}
}
