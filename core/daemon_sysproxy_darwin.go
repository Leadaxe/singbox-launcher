//go:build darwin

package core

import "singbox-launcher/core/config"

// Системный прокси в daemon-режиме (SPEC 141 §7): на macOS его ставит ядро
// под root системно — лаунчеру делать нечего. Windows —
// daemon_sysproxy_windows.go.

// daemonLauncherSetsSystemProxy — прокси ставит лаунчер, а не ядро:
// prepareConfigForDaemon переводит set_system_proxy в false и возвращает
// адрес для setDaemonSystemProxy. На macOS — нет.
const daemonLauncherSetsSystemProxy = false

// daemonTailscaleLocalRoot — корень state_directory узлов tailscale в
// DataDir. На macOS под демоном путь из него не уходит никому: путь
// подставляет демон (SPEC 207 §4, ядро lx.51).
func daemonTailscaleLocalRoot() string { return config.TailscaleStateDirRoot() }

// daemonTailscaleDropAll — macOS: каталоги прежних узлов лежат в DataDir,
// вне зоны демона, переносить нечего.
const daemonTailscaleDropAll = true

// setDaemonSystemProxy — no-op: прокси ставит ядро.
func (ac *AppController) setDaemonSystemProxy(server string) { _ = server }

// clearDaemonSystemProxy — no-op: прокси снимает ядро.
func (ac *AppController) clearDaemonSystemProxy(reason string) { _ = reason }
