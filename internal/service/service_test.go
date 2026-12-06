// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/D0bby999/anyproxy/internal/driver"
	"github.com/D0bby999/anyproxy/internal/pbprofile"
	"github.com/D0bby999/anyproxy/internal/secrets"
	"github.com/D0bby999/anyproxy/internal/store"
)

type failingSecrets struct{}

func (failingSecrets) Get(string, string) ([]byte, error) { return nil, secrets.ErrNotFound }
func (failingSecrets) Set(string, string, []byte) error   { return errors.New("vault locked") }
func (failingSecrets) Delete(string, string) error        { return nil }

func TestSaveProxyDoesNotCreateRecordWhenVaultFails(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, failingSecrets{}, driver.NewMockDriver("test", nil, nil, nil))
	t.Cleanup(func() { _ = svc.Close() })
	_, err = svc.SaveProxy(pbprofile.ProxyConfig{Name: "test", Type: pbprofile.ProxyHTTP, Host: "example.com", Port: 80, Username: "user", Password: "secret"})
	if err == nil {
		t.Fatal("expected vault error")
	}
	profile, err := svc.ActiveProfile()
	if err != nil || len(profile.Proxies) != 0 {
		t.Fatalf("proxy saved despite vault error: count=%d err=%v", len(profile.Proxies), err)
	}
}

func TestStartEngineReportsInboundPortConflict(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:10800")
	if err != nil {
		t.Skipf("port already in use: %v", err)
	}
	defer ln.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, nil, driver.NewMockDriver("test", nil, nil, nil))
	t.Cleanup(func() { _ = svc.Close() })
	if status, err := svc.StartEngine(context.Background()); err == nil || status.State != driver.StateError {
		t.Fatalf("expected listener error, status=%+v err=%v", status, err)
	}
}

func TestServiceEndToEnd(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "anyproxyxa.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	vault := secrets.NewVault(filepath.Join(dir, "secrets.enc"), secrets.NewMemory())
	drv := driver.NewMockDriver("test-driver", nil, nil, nil)

	svc := NewWithAddr(st, vault, drv, "127.0.0.1:0")
	t.Cleanup(func() { _ = svc.Close() })

	if _, err := svc.StartEngine(context.Background()); err != nil {
		t.Fatalf("StartEngine: %v", err)
	}

	// Add a proxy with a password
	prof, err := svc.SaveProxy(pbprofile.ProxyConfig{
		Name:              "Work SOCKS",
		Type:              pbprofile.ProxyType("socks5"),
		Host:              "127.0.0.1",
		Port:              1080,
		Username:          "dobby",
		Password:          "s3cr3t!",
		SendDomainToProxy: true,
	})
	if err != nil || len(prof.Proxies) != 1 {
		t.Fatalf("SaveProxy: %v, proxies=%+v", err, prof.Proxies)
	}
	if prof.Proxies[0].Password != "••••••••" {
		t.Fatalf("expected UI password indicator to be masked, got %q", prof.Proxies[0].Password)
	}
	proxyID := prof.Proxies[0].ID

	// Add two rules and reorder them
	prof, err = svc.SaveRule(pbprofile.ProxyRule{
		Name:         "Block Telemetry",
		ProcessNames: "*",
		TargetHosts:  "*.telemetry.invalid",
		TargetPorts:  "*",
		Protocol:     pbprofile.ProtoBoth,
		Action:       pbprofile.ActionBlock,
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("SaveRule 1: %v", err)
	}
	r1ID := prof.Rules[0].ID

	prof, err = svc.SaveRule(pbprofile.ProxyRule{
		Name:          "Route Curl via SOCKS",
		ProcessNames:  "curl",
		TargetHosts:   "*.github.com",
		TargetPorts:   "443",
		Protocol:      pbprofile.RuleProtocol("tcp"),
		Action:        pbprofile.RuleAction("proxy"),
		ProxyConfigID: proxyID,
		Enabled:       true,
	})
	if err != nil {
		t.Fatalf("SaveRule 2: %v", err)
	}
	r2ID := prof.Rules[1].ID

	// Reject empty/wildcard ProcessNames when ExcludeProcess is enabled
	if _, err := svc.SaveRule(pbprofile.ProxyRule{
		Name:           "Bad Exclude",
		ProcessNames:   "*",
		ExcludeProcess: true,
		TargetHosts:    "*",
		TargetPorts:    "*",
		Protocol:       pbprofile.ProtoBoth,
		Action:         pbprofile.ActionProxy,
		ProxyConfigID:  proxyID,
		Enabled:        true,
	}); err == nil {
		t.Fatal("expected SaveRule error for ExcludeProcess with wildcard '*'")
	}

	// Move r2 above r1
	prof, err = svc.MoveRule(r2ID, -1)
	if err != nil || prof.Rules[0].ID != r2ID || prof.Rules[1].ID != r1ID {
		t.Fatalf("MoveRule failed: %+v, err=%v", prof.Rules, err)
	}

	// Export profile with passwords and import into a new profile
	exported, err := svc.ExportProfileJSON("", true)
	if err != nil {
		t.Fatalf("ExportProfileJSON: %v", err)
	}
	dup, err := svc.DuplicateProfile("Default", "Work Copy")
	if err != nil || dup.Name != "Work Copy" || len(dup.Proxies) != 1 || len(dup.Rules) != 2 {
		t.Fatalf("DuplicateProfile failed: %+v, err=%v", dup, err)
	}
	if dup.Proxies[0].ID == proxyID || dup.DefaultProxyID != dup.Proxies[0].ID || dup.Rules[0].ProxyConfigID != dup.Proxies[0].ID {
		t.Fatalf("duplicated proxy references are invalid: %+v", dup)
	}
	if _, err := svc.DuplicateProfile("Default", "Work Copy"); err == nil {
		t.Fatal("duplicate profile name should be rejected")
	}
	unchanged, err := st.GetProfileByName("Work Copy")
	if err != nil || unchanged.Proxies[0].ID != dup.Proxies[0].ID {
		t.Fatalf("existing profile was changed: %+v, err=%v", unchanged, err)
	}
	_ = exported
}

type stopCountingDriver struct {
	*driver.MockDriver
	stops int
}

func (d *stopCountingDriver) Stop() error {
	d.stops++
	return d.MockDriver.Stop()
}

func TestIdleSessionDoesNotStopAnotherSessionsProxy(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	owner := NewWithAddr(st, nil, driver.NewMockDriver("owner", nil, nil, nil), "127.0.0.1:0")
	t.Cleanup(func() { _ = owner.Close() })
	if _, err := owner.StartEngine(context.Background()); err != nil {
		t.Fatal(err)
	}
	observer := &stopCountingDriver{MockDriver: driver.NewMockDriver("observer", nil, nil, nil)}
	svc := NewWithAddr(st, nil, observer, owner.InboundAddr())
	svc.RecoverSystemProxy()
	if _, err := svc.StopEngine(); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	if marker, _ := st.GetSetting(settingSysProxyOn); marker != "1" || observer.stops != 0 {
		t.Fatalf("idle process changed another session: marker=%q stop calls=%d", marker, observer.stops)
	}
}

func TestRecoverSystemProxyStopsDriverOnce(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	drv := &stopCountingDriver{MockDriver: driver.NewMockDriver("test", nil, nil, nil)}
	svc := NewWithAddr(st, nil, drv, "127.0.0.1:0")
	t.Cleanup(func() { _ = svc.Close() })

	if err := st.SetSetting(settingSysProxyOn, "1"); err != nil {
		t.Fatal(err)
	}
	svc.RecoverSystemProxy()
	svc.RecoverSystemProxy()

	if drv.stops != 1 {
		t.Fatalf("expected Stop called once, got %d", drv.stops)
	}
	if v, _ := st.GetSetting(settingSysProxyOn); v != "0" {
		t.Fatalf("expected sysproxy_on reset to 0, got %q", v)
	}
}

func TestSaveRuleExcludeValidation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, nil, driver.NewMockDriver("test", nil, nil, nil))
	t.Cleanup(func() { _ = svc.Close() })

	for _, bad := range []string{"", "*", ";;;", "Telegram; *"} {
		if _, err := svc.SaveRule(pbprofile.ProxyRule{
			Name:           "Bad Exclude",
			ProcessNames:   bad,
			ExcludeProcess: true,
			Action:         pbprofile.ActionDirect,
			Enabled:        true,
		}); err == nil {
			t.Fatalf("expected SaveRule error for ExcludeProcess with %q", bad)
		}
	}

	prof, err := svc.SaveRule(pbprofile.ProxyRule{
		Name:           "All Except Telegram",
		ProcessNames:   "Telegram; Safari",
		ExcludeProcess: true,
		TargetHosts:    "*",
		TargetPorts:    "*",
		Protocol:       pbprofile.ProtoBoth,
		Action:         pbprofile.ActionDirect,
		Enabled:        true,
	})
	if err != nil {
		t.Fatalf("SaveRule valid exclude: %v", err)
	}
	if len(prof.Rules) != 1 || !prof.Rules[0].ExcludeProcess || prof.Rules[0].ProcessNames != "Telegram; Safari" {
		t.Fatalf("unexpected saved exclude rule: %+v", prof.Rules)
	}
}

func TestSaveHTTPSProxy(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "anyproxyxa.db"))
	if err != nil {
		t.Fatal(err)
	}
	vault := secrets.NewVault(filepath.Join(dir, "secrets.enc"), secrets.NewMemory())
	svc := New(st, vault, driver.NewMockDriver("test", nil, nil, nil))
	t.Cleanup(func() { _ = svc.Close() })

	prof, err := svc.SaveProxy(pbprofile.ProxyConfig{
		Name:              "TLS Edge",
		Type:              pbprofile.ProxyType("https"),
		Host:              "proxy.example.com",
		Port:              443,
		Username:          "u",
		Password:          "p",
		SendDomainToProxy: true,
	})
	if err != nil {
		t.Fatalf("SaveProxy(https): %v", err)
	}
	if len(prof.Proxies) != 1 || prof.Proxies[0].Type != pbprofile.ProxyHTTPS || prof.Proxies[0].Password != "••••••••" {
		t.Fatalf("unexpected saved HTTPS proxy: %+v", prof.Proxies)
	}
}

func TestSetDefaultProxyDirectPersistsAcrossEdits(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, nil, driver.NewMockDriver("test", nil, nil, nil))
	t.Cleanup(func() { _ = svc.Close() })

	prof, err := svc.SaveProxy(pbprofile.ProxyConfig{Name: "P1", Type: pbprofile.ProxySOCKS5, Host: "127.0.0.1", Port: 1080})
	if err != nil || prof.DefaultProxyID != prof.Proxies[0].ID {
		t.Fatalf("first proxy should auto-select default: %+v err=%v", prof, err)
	}
	prof, err = svc.SaveProxy(pbprofile.ProxyConfig{Name: "P2", Type: pbprofile.ProxyHTTPS, Host: "127.0.0.1", Port: 8443})
	if err != nil {
		t.Fatal(err)
	}
	if prof, err = svc.SetDefaultProxy(prof.Proxies[1].ID); err != nil || prof.DefaultProxyID != prof.Proxies[1].ID {
		t.Fatalf("SetDefaultProxy(px2) = %q err=%v", prof.DefaultProxyID, err)
	}
	if prof, err = svc.SetDefaultProxy(""); err != nil || prof.DefaultProxyID != "" {
		t.Fatalf("SetDefaultProxy(direct) = %q err=%v, want empty", prof.DefaultProxyID, err)
	}
	prof, err = svc.SaveProxy(pbprofile.ProxyConfig{Name: "P3", Type: pbprofile.ProxyHTTP, Host: "127.0.0.1", Port: 8080})
	if err != nil || prof.DefaultProxyID != "" {
		t.Fatalf("adding 3rd proxy overwrote Direct default to %q (err=%v)", prof.DefaultProxyID, err)
	}
	if _, err := svc.SetDefaultProxy("missing"); err == nil {
		t.Fatal("expected error for unknown proxy ID")
	}
}

func TestProfileSwitchReroutesTraffic(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	vault := secrets.NewVault(filepath.Join(t.TempDir(), "secrets.enc"), secrets.NewMemory())
	drv := driver.NewMockDriver("test", nil, nil, nil)
	svc := NewWithAddr(st, vault, drv, "127.0.0.1:0")
	t.Cleanup(func() { _ = svc.Close() })

	if _, err := svc.StartEngine(context.Background()); err != nil {
		t.Fatal(err)
	}

	proxyHits := 0
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			proxyHits++
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
			return
		}
		w.WriteHeader(400)
	}))
	defer proxySrv.Close()

	proxyHost, proxyPortStr, _ := net.SplitHostPort(proxySrv.Listener.Addr().String())
	var proxyPort int
	fmt.Sscanf(proxyPortStr, "%d", &proxyPort)

	// Profile 1: "ProxyProfile"
	_, err = svc.CreateProfile("ProxyProfile")
	if err != nil {
		t.Fatal(err)
	}
	savedPx, err := svc.SaveProxy(pbprofile.ProxyConfig{
		Name: "Upstream1",
		Type: pbprofile.ProxyHTTP,
		Host: proxyHost,
		Port: proxyPort,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SetDefaultProxy(savedPx.Proxies[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	// Profile 2: "EmptyProfile"
	_, err = svc.CreateProfile("EmptyProfile")
	if err != nil {
		t.Fatal(err)
	}

	testReq := func() {
		conn, err := net.Dial("tcp", svc.InboundAddr())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
		buf := make([]byte, 1024)
		_, _ = conn.Read(buf)
	}

	// Switch to ProxyProfile
	if _, err := svc.SwitchProfile("ProxyProfile"); err != nil {
		t.Fatal(err)
	}
	testReq()
	if proxyHits != 1 {
		t.Fatalf("expected proxyHits=1 on ProxyProfile, got %d", proxyHits)
	}

	// Switch to EmptyProfile
	if _, err := svc.SwitchProfile("EmptyProfile"); err != nil {
		t.Fatal(err)
	}
	testReq()
	if proxyHits != 1 {
		t.Fatalf("expected proxyHits to stay 1 on EmptyProfile (direct), got %d", proxyHits)
	}
}

func TestEffectiveDefaultProxyID(t *testing.T) {
	prof := pbprofile.Profile{Proxies: []pbprofile.ProxyConfig{{ID: "a"}, {ID: "b"}}}
	if got := effectiveDefaultProxyID(prof); got != "a" {
		t.Fatalf("effectiveDefaultProxyID without default = %q, want first proxy %q", got, "a")
	}
	prof.DefaultProxyID = "b"
	if got := effectiveDefaultProxyID(prof); got != "b" {
		t.Fatalf("effectiveDefaultProxyID = %q, want the configured default %q", got, "b")
	}
	if got := effectiveDefaultProxyID(pbprofile.Profile{}); got != "" {
		t.Fatalf("effectiveDefaultProxyID with no proxies = %q, want empty", got)
	}
}

// "Default proxy" in the rule editor must not be frozen into a concrete id at
// save time, otherwise changing the default proxy leaves the rule behind
func TestSaveRuleKeepsDefaultProxyLateBound(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, nil, driver.NewMockDriver("test", nil, nil, nil))
	t.Cleanup(func() { _ = svc.Close() })

	if _, err := svc.SaveProxy(pbprofile.ProxyConfig{
		Name: "first", Type: pbprofile.ProxySOCKS5, Host: "127.0.0.1", Port: 1080,
	}); err != nil {
		t.Fatalf("SaveProxy: %v", err)
	}
	prof, err := svc.SaveRule(pbprofile.ProxyRule{
		Name: "default rule", ProcessNames: "*", TargetHosts: "*", TargetPorts: "*",
		Action: pbprofile.ActionProxy,
	})
	if err != nil {
		t.Fatalf("SaveRule: %v", err)
	}
	if len(prof.Rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(prof.Rules))
	}
	if got := prof.Rules[0].ProxyConfigID; got != "" {
		t.Fatalf("rule ProxyConfigID = %q, want empty so it follows the default proxy", got)
	}
	if got := effectiveDefaultProxyID(prof); got != prof.Proxies[0].ID {
		t.Fatalf("effective default = %q, want %q", got, prof.Proxies[0].ID)
	}
}

type recordingDriver struct {
	*driver.MockDriver
	lastRules []pbprofile.ProxyRule
	lastOpts  driver.RuntimeOptions
	syncErr   error
}

func (d *recordingDriver) SyncProfile(proxies []pbprofile.ProxyConfig, ruleList []pbprofile.ProxyRule, opts driver.RuntimeOptions) error {
	if d.syncErr != nil {
		return d.syncErr
	}
	d.lastRules = append([]pbprofile.ProxyRule(nil), ruleList...)
	d.lastOpts = opts
	return d.MockDriver.SyncProfile(proxies, ruleList, opts)
}

func TestSavedRulePendingUntilDriverAcceptsRetry(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	drv := &recordingDriver{MockDriver: driver.NewMockDriver("test", nil, nil, nil)}
	svc := NewWithAddr(st, nil, drv, "127.0.0.1:0")
	t.Cleanup(func() { _ = svc.Close() })
	drv.syncErr = errors.New("driver rejected rules")
	saved, err := svc.SaveRule(pbprofile.ProxyRule{Name: "Block", ProcessNames: "*", TargetHosts: "example.invalid", TargetPorts: "*", Protocol: pbprofile.ProtoBoth, Action: pbprofile.ActionBlock, Enabled: true})
	if err != nil || len(saved.Rules) != 1 || !svc.Status().ProfileApplyPending || len(drv.lastRules) != 0 {
		t.Fatalf("save: rules=%d status=%+v err=%v", len(saved.Rules), svc.Status(), err)
	}
	if st, err := svc.RetryProfileSync(); !errors.Is(err, drv.syncErr) || !st.ProfileApplyPending {
		t.Fatalf("failed retry: %+v %v", st, err)
	}
	if st, err := svc.StartEngine(context.Background()); !errors.Is(err, drv.syncErr) || !st.ProfileApplyPending {
		t.Fatalf("failed start: %+v %v", st, err)
	}
	drv.syncErr = nil
	if st, err := svc.RetryProfileSync(); err != nil || st.ProfileApplyPending || len(drv.lastRules) != 1 || drv.lastRules[0].ID != saved.Rules[0].ID {
		t.Fatalf("retry: status=%+v applied=%+v err=%v", st, drv.lastRules, err)
	}
}

// When Default Route is Direct (""), the driver and inbound proxy must receive
// an empty DefaultProxyID so unmatched apps stay Direct, while explicit PROXY
// rules without a pinned ProxyConfigID still resolve to the fallback proxy.
func TestSyncProfileRespectsDirectDefaultRoute(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	drv := &recordingDriver{MockDriver: driver.NewMockDriver("test", nil, nil, nil)}
	svc := NewWithAddr(st, nil, drv, "127.0.0.1:0")
	t.Cleanup(func() { _ = svc.Close() })

	proxyHits := 0
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxySrv.Close()
	proxyHost, proxyPortStr, _ := net.SplitHostPort(proxySrv.Listener.Addr().String())
	var proxyPort int
	fmt.Sscanf(proxyPortStr, "%d", &proxyPort)

	prof, err := svc.SaveProxy(pbprofile.ProxyConfig{
		Name: "P1", Type: pbprofile.ProxyHTTP, Host: proxyHost, Port: proxyPort,
	})
	if err != nil {
		t.Fatal(err)
	}
	pxID := prof.Proxies[0].ID

	if _, err := svc.SaveRule(pbprofile.ProxyRule{
		Name:         "Only Chrome",
		ProcessNames: "Google Chrome*",
		TargetHosts:  "*",
		TargetPorts:  "*",
		Protocol:     pbprofile.ProtoBoth,
		Action:       pbprofile.ActionProxy,
		Enabled:      true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetDefaultProxy(""); err != nil {
		t.Fatal(err)
	}

	if drv.lastOpts.DefaultProxyID != "" {
		t.Fatalf("driver DefaultProxyID = %q, want empty when Default Route is Direct", drv.lastOpts.DefaultProxyID)
	}
	if len(drv.lastRules) != 1 || drv.lastRules[0].ProxyConfigID != pxID {
		t.Fatalf("driver rules = %+v, want late-bound PROXY rule resolved to %q", drv.lastRules, pxID)
	}
	active, err := svc.ActiveProfile()
	if err != nil {
		t.Fatal(err)
	}
	if active.Rules[0].ProxyConfigID != "" {
		t.Fatalf("stored rule ProxyConfigID = %q, want empty (still late-bound)", active.Rules[0].ProxyConfigID)
	}

	// Unmatched process through inbound must go Direct (never hit the upstream proxy).
	conn, err := net.Dial("tcp", svc.InboundAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "CONNECT 127.0.0.1:1 HTTP/1.1\r\nHost: 127.0.0.1:1\r\n\r\n")
	buf := make([]byte, 256)
	_, _ = conn.Read(buf)
	if proxyHits != 0 {
		t.Fatalf("expected unmatched process to bypass proxy (proxyHits=0), got %d", proxyHits)
	}
}
