// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin && !mas

package driver

import (
	"os"

	"github.com/D0bby999/anyproxy/internal/dnsmap"
	"github.com/D0bby999/anyproxy/internal/flows"
)

func NewPlatformDriver(dns *dnsmap.Store, tracker *flows.Tracker, logs *flows.LogManager) Driver {
	if os.Getenv("ANYPROXY_DRIVER") != "sysproxy" && neAvailable() {
		return NewNEDriver(dns, tracker, logs)
	}
	sysProxy := NewSysProxyManager(DefaultSysProxyHost, DefaultSysProxyPort)
	return NewSysProxyDriver("macos-sysproxy", sysProxy, dns, tracker, logs)
}
