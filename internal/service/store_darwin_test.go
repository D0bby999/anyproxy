// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin && mas && !mas_tunnel

package service

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/D0bby999/anyproxy/internal/driver"
	"github.com/D0bby999/anyproxy/internal/netproxy"
	"github.com/D0bby999/anyproxy/internal/pbprofile"
	"github.com/D0bby999/anyproxy/internal/store"
)

func TestMacStoreGateway(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	const addr = "127.0.0.1:0"
	svc := NewWithAddr(st, nil, nil, addr)
	defer svc.Close()
	if status := svc.Status(); status.Backend != driver.MacStoreBackend || status.ExtensionInstalled || status.StoreLicense != "" || svc.InboundAddr() != addr {
		t.Fatalf("unexpected Mac App Store defaults: %+v", status)
	}
	if status, err := svc.StartEngine(t.Context()); err != nil || !status.Enabled {
		t.Fatalf("start: %+v, %v", status, err)
	}
	gateway := svc.InboundAddr()
	if err := netproxy.CheckLocalGateway(t.Context(), gateway); err != nil {
		t.Fatal(err)
	}
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer dest.Close()
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: gateway})}}
	defer client.CloseIdleConnections()
	resp, err := client.Get(dest.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("gateway response: %s", resp.Status)
	}
	if _, err := svc.StopEngine(); err != nil {
		t.Fatal(err)
	}
	if c, err := net.DialTimeout("tcp", gateway, time.Second); err == nil {
		c.Close()
		t.Fatal("gateway still listening after stop")
	}
	p, err := st.ActiveProfile()
	if err != nil {
		t.Fatal(err)
	}
	p.Rules = []pbprofile.ProxyRule{{ID: "app", Name: "App block", Enabled: true, ProcessNames: "Safari", TargetHosts: "*", TargetPorts: "*", Protocol: pbprofile.ProtoBoth, Action: pbprofile.ActionBlock}}
	if _, err := svc.SaveRule(p.Rules[0]); err == nil {
		t.Fatal("saved an unsupported process rule")
	}
	if saved, err := st.ActiveProfile(); err != nil || len(saved.Rules) != 0 {
		t.Fatal("rejected rule changed the active profile")
	}
	if _, err := st.SaveProfile(p, true); err != nil {
		t.Fatal(err)
	}
	if status, err := svc.StartEngine(t.Context()); err == nil || status.Enabled || !status.ProfileApplyPending {
		t.Fatalf("unsupported app rule silently ignored: %+v, %v", status, err)
	}
}
