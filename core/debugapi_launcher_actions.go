package core

import (
	"context"
	"errors"
	"runtime"

	"fyne.io/fyne/v2"

	"singbox-launcher/api"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
)

// debugAPILauncherActions — действия лаунчера для Debug API: те же функции, что у
// кнопок и переключателей окон.
func (ac *AppController) debugAPILauncherActions() debugapi.LauncherActions {
	return debugapi.LauncherActions{
		UpdateRuleSets: ac.UpdateRuleSetsNow,
		RefreshSubscription: func(machineID, id string) (debugapi.SubscriptionRefresh, error) {
			if ac.ConfigService == nil {
				return debugapi.SubscriptionRefresh{}, errors.New("config service not initialized")
			}
			got, reason, err := ac.ConfigService.refreshSubscriptionNow(machineID, id)
			if errors.Is(err, errSubscriptionSkipped) {
				err = debugapi.ErrSubscriptionGone
			}
			return debugapi.SubscriptionRefresh{Changed: got.nodesChanged, Added: got.added, Removed: got.removed, Failure: reason}, err
		},
		StateReplaced: ac.publishStateReplaced,
		ClearDNSCache: ac.ClearDNSCacheNow,
		DownloadTemplate: func() (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), template.DownloadTimeout)
			defer cancel()
			return template.DownloadTemplate(ctx, ac.FileService.Layout.Data, ac.GetURLBytes)
		},
		DownloadLocales: func() (int, error) {
			return locale.DownloadAllRemoteLocales(locale.GetLocaleDir(ac.FileService.Layout.Data.Bin()))
		},
		Storage:         ac.storageForAPI,
		SwitchPortable:  ac.switchPortableSoon,
		SettingsChanged: ac.applyLauncherSettings,
		Autostart: func() debugapi.Autostart {
			st := ac.AutostartState()
			return debugapi.Autostart{Supported: st.Supported, Enabled: st.Enabled, Connect: st.Start, Locked: st.Locked, OtherExe: st.OtherExe}
		},
		SetAutostart:      ac.SetAutostart,
		HideDockSupported: runtime.GOOS == "darwin",
		ElevateSupported:  ElevateAtStartSupported,
	}
}

// applyLauncherSettings — записанные в settings.json значения начинают
// действовать сразу. Остальные читаются с диска при каждом использовании.
func (ac *AppController) applyLauncherSettings(before, after locale.Settings) {
	if ac.StateService != nil {
		if before.SubscriptionAutoUpdateDisabled != after.SubscriptionAutoUpdateDisabled {
			ac.StateService.SetAutoUpdateEnabled(!after.SubscriptionAutoUpdateDisabled)
		}
		if before.AutoPingAfterConnectDisabled != after.AutoPingAfterConnectDisabled {
			ac.StateService.SetAutoPingAfterConnectEnabled(!after.AutoPingAfterConnectDisabled)
		}
	}
	if before.PingTestURL != after.PingTestURL {
		api.SetPingTestURL(after.PingTestURL)
	}
	if before.PingTestAllConcurrency != after.PingTestAllConcurrency {
		api.SetPingTestAllConcurrency(after.PingTestAllConcurrency)
	}
	if before.PingTestTimeoutMs != after.PingTestTimeoutMs {
		api.SetPingTestTimeoutMs(after.PingTestTimeoutMs)
	}
	if before.Lang != after.Lang {
		locale.SetLang(after.Lang)
	}
	if before.HideAppFromDock != after.HideAppFromDock && ac.hasUI() {
		fyne.Do(func() { ac.applyHideAppFromDock(after.HideAppFromDock) })
	}
}
