// File service_features.go — настройки, которые служба выключила до разрешения
// администратора машины: чем они зовутся на экране и какой командой разрешаются.
package core

import (
	"strings"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/lxdclient"
)

// RefusedSettingText — что выключено, словами экрана; имя без перевода
// (ядро новее лаунчера) остаётся как есть.
func RefusedSettingText(s lxdclient.RefusedSetting) string {
	what := s.Name
	switch s.Name {
	case "tailscale.ssh_server":
		what = locale.T("Tailscale SSH server")
	case "openconnect.csd.wrapper_path", "openconnect.hip.wrapper_path", "openconnect.tncc.wrapper_path":
		what = locale.T("OpenConnect: your own device check program")
	case "ntp.write_to_system":
		what = locale.T("setting the system clock (NTP)")
	case "tor":
		what = locale.T("Tor server, off completely")
	}
	if s.Node == "" {
		return what
	}
	return s.Node + " — " + what
}

// AllowSettingsCommand — команда администратору: разрешить все list и
// перезапустить службу. Пустая — init машины неизвестен.
func AllowSettingsCommand(p ServicePlatform, paths ServicePaths, root bool, list []lxdclient.RefusedSetting) string {
	windows := p.Init == ServiceInitSCM
	quote, sep := PosixQuote, " && "
	if windows {
		quote, sep = psQuote, "; "
	}
	restart := ""
	switch p.Init {
	case ServiceInitProcd:
		restart = procdInitScript + " restart"
	case ServiceInitSystemd:
		restart = "systemctl restart " + ServiceName
	case ServiceInitOpenRC:
		restart = "rc-service " + ServiceName + " restart"
	case ServiceInitLaunchd:
		restart = "launchctl kickstart -k system/" + ServiceLaunchdLabel
	case ServiceInitSCM:
		restart = scmRestartCommand
	default:
		return ""
	}
	exe := quote(strings.TrimSpace(paths.Executable.Value))
	if windows {
		exe = "& " + exe
	}
	var steps []string
	seen := map[string]bool{}
	for _, s := range list {
		if seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		steps = append(steps, exe+" lxd feature allow "+quote(s.Name)+" --state-dir "+quote(strings.TrimSpace(paths.StateDir.Value)))
	}
	steps = append(steps, restart)
	if !windows && !root {
		for i := range steps {
			steps[i] = "sudo " + steps[i]
		}
	}
	return strings.Join(steps, sep)
}

// AllowSettingsOnMachine — AllowSettingsCommand для машины из реестра.
func AllowSettingsOnMachine(d services.RemoteDaemon, p ServicePlatform, list []lxdclient.RefusedSetting) string {
	paths := MergeServicePaths(RemoteServicePassport(d), DefaultServicePaths(p))
	ssh, err := services.ParseSSHTarget(d.SSH)
	return AllowSettingsCommand(p, paths, err != nil || ssh.IsRoot(), list)
}

// ServiceRefusedSettings — что локальная служба выключила при последнем
// применении конфига этим запуском лаунчера.
func (ac *AppController) ServiceRefusedSettings() []lxdclient.RefusedSetting {
	if list := ac.serviceRefused.Load(); list != nil {
		return *list
	}
	return nil
}

func (ac *AppController) setServiceRefusedSettings(list []lxdclient.RefusedSetting) {
	ac.serviceRefused.Store(&list)
}
