// File dns_cache.go — очистка кэша DNS работающего ядра через gRPC демона
// (ClearDNSCache, ядро lx.45+, issue #158). Цель — своё ядро в daemon-режиме
// или ядро удалённой машины: у обоих нет Clash API, зато есть StartedService.
// Ядро classic-режима этого компьютера чистится Clash API (кнопка на вкладке
// DNS сама выбирает путь по DNSCacheRPCAvailable).
package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"singbox-launcher/api"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
)

// dnsCacheCallTimeout — дедлайн разового вызова очистки.
const dnsCacheCallTimeout = 10 * time.Second

// DNSCacheRPCAvailable — чистится ли кэш DNS ядра цели через gRPC демона
// (проверка типа источника, без RPC). false — classic-ядро этого компьютера
// (путь Clash API) или удалённая машина не подключена.
func (ac *AppController) DNSCacheRPCAvailable(t CoreTarget) bool {
	return ac.TaildropAvailable(t)
}

// ClearDNSCache — сбросить кэш DNS ядра цели вызовом ClearDNSCache демона,
// включая ответы, сохранённые в cache.db.
func (ac *AppController) ClearDNSCache(t CoreTarget) error {
	if !ac.DNSCacheRPCAvailable(t) {
		return errors.New(locale.T("The core of this target has no daemon API."))
	}
	client, err := ac.taildropClient(t)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), dnsCacheCallTimeout)
	defer cancel()
	_, err = client.ClearDNSCache(ctx, &emptypb.Empty{})
	// Ядро до lx.45 метода не знает: понятный текст вместо «Unimplemented».
	switch status.Code(err) {
	case codes.OK:
		return nil
	case codes.Unimplemented:
		return errors.New(locale.T("This core is too old to clear its DNS cache — update the core to 1.14.7-lx.45 or newer."))
	case codes.FailedPrecondition: // «service is not started»
		return errors.New(locale.T("DNS cache can be cleared only while the core is running."))
	}
	return err
}

// ClearDNSCacheNow — сбросить кэш DNS ядра: этого компьютера (machineID "") или
// машины. Путь тот же, что у кнопки вкладки DNS: gRPC службы, а у обычного
// режима — Clash API.
func (ac *AppController) ClearDNSCacheNow(machineID string) error {
	if machineID != "" {
		return ac.ClearDNSCache(CoreTarget{Scope: services.ScopeRemote, MachineID: machineID})
	}
	running := ac.RunningState != nil && ac.RunningState.IsRunning()
	local := CoreTarget{Scope: services.ScopeLocal}
	if running && ac.DNSCacheRPCAvailable(local) {
		return ac.ClearDNSCache(local)
	}
	var baseURL, token string
	var apiEnabled bool
	if ac.APIService != nil {
		baseURL, token, apiEnabled = ac.APIService.GetClashAPIConfig()
	}
	if ok, text := ClearDNSCacheOutcome(running, apiEnabled, baseURL, token, api.FlushDNSCache); !ok {
		return errors.New(text)
	}
	return nil
}

// ClearDNSCacheOutcome — логика кнопки очистки кэша DNS без интерфейса:
// решает, можно ли звать ядро, зовёт flush и возвращает итог и текст для
// пользователя.
func ClearDNSCacheOutcome(running, apiEnabled bool, baseURL, token string, flush func(baseURL, token string) error) (bool, string) {
	if !running {
		return false, locale.T("DNS cache can be cleared only while the core is running.")
	}
	if !apiEnabled || strings.TrimSpace(baseURL) == "" || flush == nil {
		return false, locale.T("Clearing the DNS cache needs the Clash API, which is off in this config.")
	}
	if err := flush(baseURL, token); err != nil {
		return false, locale.Tf("Could not clear DNS cache: %s", err.Error())
	}
	return true, locale.T("DNS cache cleared.")
}
