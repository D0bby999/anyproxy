// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows && !msstore

package driver

import (
	"reflect"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/sys/windows/registry"

	"github.com/D0bby999/anyproxy/internal/pbprofile"
)

func TestWindowsProxyRecovery(t *testing.T) {
	path := `Software\AnyProxy-Test-` + uuid.NewString()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, path)
	defer key.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const addr = "127.0.0.1:10800"
	toggle := func(on bool) {
		t.Helper()
		_, err := updateWindowsProxy(key, addr, on)
		check(err)
	}
	want := func(expected proxySnapshot) {
		t.Helper()
		got, err := readProxySnapshot(key)
		check(err)
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("proxy snapshot mismatch: got %+v, want %+v", got, expected)
		}
	}
	toggle(true)
	want(proxySnapshot{new(addr), new(proxyBypass), new(uint32(1))})
	toggle(false)
	want(proxySnapshot{})

	check(key.SetStringValue("ProxyServer", "office:3128"))
	check(key.SetStringValue("ProxyOverride", "*.office"))
	check(key.SetDWordValue("ProxyEnable", 1))
	toggle(true)
	toggle(true)
	toggle(false)
	toggle(false)
	want(proxySnapshot{new("office:3128"), new("*.office"), new(uint32(1))})

	toggle(true)
	check(key.SetStringValue("ProxyOverride", "manual"))
	check(key.SetDWordValue("ProxyEnable", 0))
	toggle(false)
	want(proxySnapshot{new("office:3128"), new("manual"), new(uint32(0))})

	toggle(true)
	check(key.SetStringValue("ProxyServer", "vpn:8888"))
	check(key.SetStringValue("ProxyOverride", "vpn"))
	if _, err := updateWindowsProxy(key, addr, true); err == nil {
		t.Fatal("reported active after another proxy took over")
	}
	toggle(false)
	want(proxySnapshot{new("vpn:8888"), new("vpn"), new(uint32(1))})

	check(key.SetBinaryValue(proxyBackup, []byte(`{"Server":"vpn:8888","Override":"vpn","Enabled":1}`)))
	check(key.SetStringValue("ProxyServer", addr))
	toggle(false)
	want(proxySnapshot{new("vpn:8888"), new("vpn"), new(uint32(1))})

	check(key.SetBinaryValue(proxyBackup, []byte("invalid")))
	if _, err := updateWindowsProxy(key, addr, true); err == nil {
		t.Fatal("corrupt backup was overwritten")
	}
	want(proxySnapshot{new("vpn:8888"), new("vpn"), new(uint32(1))})
}

func TestWinDivertRejectsOnlyRoutedHTTPS(t *testing.T) {
	d := &WinDivertDriver{}
	proxies := []pbprofile.ProxyConfig{{ID: "secure", Type: pbprofile.ProxyHTTPS}, {ID: "http", Type: pbprofile.ProxyHTTP}}
	rules := []pbprofile.ProxyRule{{ProxyConfigID: "secure", Action: pbprofile.ActionProxy}}
	if err := d.SyncProfile(proxies, rules, RuntimeOptions{DefaultProxyID: "http"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SyncProfile(proxies, rules, RuntimeOptions{DefaultProxyID: "secure"}); err == nil {
		t.Fatal("HTTPS default accepted")
	}
	rules[0].Enabled = true
	if err := d.SyncProfile(proxies, rules, RuntimeOptions{}); err == nil {
		t.Fatal("HTTPS rule accepted")
	}
}
