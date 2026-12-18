// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin && mas && mas_tunnel

package driver

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework NetworkExtension
#include <stdlib.h>
#include "mas_bridge_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/D0bby999/anyproxy/internal/dnsmap"
	"github.com/D0bby999/anyproxy/internal/flows"
	"github.com/D0bby999/anyproxy/internal/pbprofile"
)

const (
	masTunnelBundleID = "dev.anyproxy.app.tunnel"
	masTunnelName     = "AnyProxy Tunnel"
	masVPNConnected   = 3
)

type MASTunnelDriver struct {
	*MockDriver
	mu          sync.Mutex
	proxyHost   string
	proxyPort   int
	startBridge func(extID, name, host string, port int) error
	stopBridge  func() error
	availBridge func(extID string) bool
}

func NewMASTunnelDriver(host string, port int, dns *dnsmap.Store, tracker *flows.Tracker, logs *flows.LogManager) *MASTunnelDriver {
	if host == "" {
		host = DefaultSysProxyHost
	}
	if port <= 0 {
		port = DefaultSysProxyPort
	}
	return &MASTunnelDriver{
		MockDriver: NewMockDriver("macos-mas-tunnel", dns, tracker, logs),
		proxyHost:  host,
		proxyPort:  port,
	}
}

func (d *MASTunnelDriver) extensionInstalled() bool {
	if d.availBridge != nil {
		return d.availBridge(masTunnelBundleID)
	}
	cExt := C.CString(masTunnelBundleID)
	defer C.free(unsafe.Pointer(cExt))
	return C.anyproxy_mas_available(cExt) != 0
}

func (d *MASTunnelDriver) startTunnel() error {
	if d.startBridge != nil {
		return d.startBridge(masTunnelBundleID, masTunnelName, d.proxyHost, d.proxyPort)
	}
	cExt := C.CString(masTunnelBundleID)
	cName := C.CString(masTunnelName)
	cHost := C.CString(d.proxyHost)
	defer C.free(unsafe.Pointer(cExt))
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cHost))
	var errBuf [1024]C.char
	if C.anyproxy_mas_start(cExt, cName, cHost, C.int(d.proxyPort), &errBuf[0], C.int(len(errBuf))) != 0 {
		msg := C.GoString(&errBuf[0])
		if msg == "" {
			msg = "Failed to start Packet Tunnel"
		}
		return errors.New(msg)
	}
	return nil
}

func (d *MASTunnelDriver) stopTunnel() error {
	if d.stopBridge != nil {
		return d.stopBridge()
	}
	var errBuf [1024]C.char
	if C.anyproxy_mas_stop(&errBuf[0], C.int(len(errBuf))) != 0 {
		msg := C.GoString(&errBuf[0])
		if msg == "" {
			msg = "Failed to stop Packet Tunnel"
		}
		return errors.New(msg)
	}
	return nil
}

func (d *MASTunnelDriver) Start(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.extensionInstalled() {
		msg := "Packet Tunnel app extension is not bundled in this build"
		d.SetMessage(msg)
		return errors.New(msg)
	}
	if err := d.startTunnel(); err != nil {
		d.SetMessage(err.Error())
		return err
	}
	if err := d.MockDriver.Start(ctx); err != nil {
		_ = d.stopTunnel()
		return err
	}
	d.SetMessage(fmt.Sprintf("Packet Tunnel active (%s:%d)", d.proxyHost, d.proxyPort))
	return nil
}

func (d *MASTunnelDriver) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.stopTunnel(); err != nil {
		d.SetMessage(err.Error())
		return err
	}
	d.SetMessage("Packet Tunnel stopped")
	return d.MockDriver.Stop()
}

func (d *MASTunnelDriver) SetEnabled(enabled bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if enabled {
		if err := d.startTunnel(); err != nil {
			d.SetMessage(err.Error())
			return err
		}
		d.SetMessage(fmt.Sprintf("Packet Tunnel active (%s:%d)", d.proxyHost, d.proxyPort))
	} else {
		if err := d.stopTunnel(); err != nil {
			d.SetMessage(err.Error())
			return err
		}
		d.SetMessage("Packet Tunnel paused")
	}
	return d.MockDriver.SetEnabled(enabled)
}

func (d *MASTunnelDriver) Status() EngineStatus {
	st := d.MockDriver.Status()
	st.ExtensionInstalled = d.extensionInstalled()
	return st
}

func (d *MASTunnelDriver) SyncProfile(proxies []pbprofile.ProxyConfig, rules []pbprofile.ProxyRule, opts RuntimeOptions) error {
	return d.MockDriver.SyncProfile(proxies, rules, opts)
}
