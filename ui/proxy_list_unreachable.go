// File proxy_list_unreachable.go — ошибки связи с машиной.
package ui

import (
	"strings"
)

// isUnreachableErr — ошибка означает «до машины не достучались», а не отказ
// на её стороне.
//
// gRPC заворачивает такие сбои в code=Unavailable с сырым transport-текстом
// внутри. Для пользователя разница принципиальна: машина недоступна — чинить
// сеть, а не конфиг, и никакой полезной информации в «Error while dialing»
// для него нет.
func isUnreachableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, marker := range []string{
		"no route to host",
		"connection refused",
		"i/o timeout",
		"network is unreachable",
		"context deadline exceeded",
		"Error while dialing",
		// Установленное соединение оборвалось: сокет со старого адреса
		// после смены сети, перезагрузка машины, наш же сброс сокета по
		// heartbeat (LxdRemoteTransport.Reconnect).
		"error reading from server",
		"connection reset by peer",
		"can't assign requested address",
		"use of closed network connection",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
