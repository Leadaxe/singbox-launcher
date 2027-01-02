//go:build idlecheck

// File idlecheck.go — для build/check_idle_redraws.py и build/check_clipboard_x11.py:
// называет разделы главного окна и открывает их по очереди, кладёт текст в буфер
// обмена. Без тега idlecheck в сборку не входит.
//
// Разделы ищутся как вкладки в дереве окна: ни подписи, ни места на экране
// проверке не нужны. Главное окно станет другим — mainSections учат новому
// виду; пока не научили, проверка падает, а не проходит мимо.
package main

import (
	"encoding/json"
	"net/http"
	_ "net/http/pprof" // чем занят лаунчер, который ничего не рисует
	"os"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"singbox-launcher/core"
	"singbox-launcher/ui/configurator"
)

func init() {
	addr := os.Getenv("IDLE_CHECK_ADDR")
	if addr == "" {
		return
	}
	mux := http.DefaultServeMux
	mux.HandleFunc("/sections", func(w http.ResponseWriter, _ *http.Request) {
		names := []string{}
		fyne.DoAndWait(func() {
			for _, item := range mainSections().Items {
				names = append(names, item.Text)
			}
		})
		_ = json.NewEncoder(w).Encode(names)
	})
	mux.HandleFunc("/open", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.URL.Query().Get("i"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fyne.DoAndWait(func() {
			onlyMainWindow()
			mainSections().SelectIndex(i)
		})
	})
	// As a Copy button does it.
	mux.HandleFunc("/copy", func(_ http.ResponseWriter, r *http.Request) {
		fyne.DoAndWait(func() { fyne.CurrentApp().Clipboard().SetContent(r.URL.Query().Get("text")) })
	})
	// The Configurator of this computer: open it and name its tabs, select one,
	// close it.
	mux.HandleFunc("/wizard", func(w http.ResponseWriter, _ *http.Request) {
		fyne.DoAndWait(func() {
			onlyMainWindow()
			configurator.ShowConfigWizard(core.GetController().UIService.MainWindow)
		})
		names := []string{}
		for i := 0; i < 50 && len(names) == 0; i++ {
			time.Sleep(100 * time.Millisecond)
			fyne.DoAndWait(func() {
				if tabs := wizardTabs(); tabs != nil {
					for _, item := range tabs.Items {
						names = append(names, item.Text)
					}
				}
			})
		}
		_ = json.NewEncoder(w).Encode(names)
	})
	mux.HandleFunc("/wizard/open", func(w http.ResponseWriter, r *http.Request) {
		i, err := strconv.Atoi(r.URL.Query().Get("i"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fyne.DoAndWait(func() {
			if tabs := wizardTabs(); tabs != nil {
				tabs.SelectIndex(i)
			}
		})
	})
	mux.HandleFunc("/wizard/close", func(http.ResponseWriter, *http.Request) { fyne.DoAndWait(onlyMainWindow) })
	go func() { panic(http.ListenAndServe(addr, mux)) }()
}

// onlyMainWindow убирает то, что закрыло бы раздел: вопросы первого запуска и
// окна, открытые прошлым разделом.
func onlyMainWindow() {
	main := core.GetController().UIService.MainWindow
	for _, overlay := range main.Canvas().Overlays().List() {
		main.Canvas().Overlays().Remove(overlay)
	}
	for _, w := range fyne.CurrentApp().Driver().AllWindows() {
		// SystrayMonitor — служебное окно Fyne, с ним закрылся бы лаунчер.
		if w != main && w.Title() != "SystrayMonitor" {
			w.Close()
		}
	}
}

// wizardTabs — вкладки открытого Конфигуратора; nil — его окна нет.
func wizardTabs() *container.AppTabs {
	main := core.GetController().UIService.MainWindow
	for _, w := range fyne.CurrentApp().Driver().AllWindows() {
		if w != main && w.Title() != "SystrayMonitor" {
			if tabs := findTabs(w.Canvas().Content()); tabs != nil {
				return tabs
			}
		}
	}
	return nil
}

func mainSections() *container.AppTabs {
	if ac := core.GetController(); ac != nil && ac.UIService != nil && ac.UIService.MainWindow != nil {
		if tabs := findTabs(ac.UIService.MainWindow.Canvas().Content()); tabs != nil {
			return tabs
		}
	}
	return container.NewAppTabs()
}

func findTabs(o fyne.CanvasObject) *container.AppTabs {
	switch v := o.(type) {
	case *container.AppTabs:
		return v
	case *fyne.Container:
		for _, child := range v.Objects {
			if tabs := findTabs(child); tabs != nil {
				return tabs
			}
		}
	}
	return nil
}
