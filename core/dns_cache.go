// File dns_cache.go — очистка кэша DNS работающего ядра через gRPC демона
// (ClearDNSCache, ядро lx.45+, issue #158). Цель — своё ядро в daemon-режиме
// или ядро удалённой машины: у обоих нет Clash API, зато есть StartedService.
// Ядро classic-режима этого компьютера чистится Clash API (кнопка на вкладке
// DNS сама выбирает путь по DNSCacheRPCAvailable).
package core

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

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
