// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin && mas && mas_tunnel

package driver

import (
	"github.com/D0bby999/anyproxy/internal/dnsmap"
	"github.com/D0bby999/anyproxy/internal/flows"
)

func NewPlatformDriver(dns *dnsmap.Store, tracker *flows.Tracker, logs *flows.LogManager) Driver {
	return NewMASTunnelDriver(DefaultSysProxyHost, DefaultSysProxyPort, dns, tracker, logs)
}
