//go:build darwin || (windows && !386)

package core

import (
	"context"

	"singbox-launcher/internal/lxdclient"
)

// DaemonInfo implements daemonInfoSource: паспорт локального демона.
func (b *DaemonBackend) DaemonInfo(ctx context.Context) (lxdclient.InfoData, error) {
	if b == nil || b.admin == nil {
		return lxdclient.InfoData{}, errTaildropUnavailable
	}
	return b.admin.InfoCtx(ctx)
}
