// SPDX-License-Identifier: AGPL-3.0-or-later

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"

	"github.com/D0bby999/anyproxy/internal/dnsmap"
	"github.com/D0bby999/anyproxy/internal/driver"
	"github.com/D0bby999/anyproxy/internal/flows"
	"github.com/D0bby999/anyproxy/internal/inbound"
	"github.com/D0bby999/anyproxy/internal/netproxy"
	"github.com/D0bby999/anyproxy/internal/pbprofile"
	"github.com/D0bby999/anyproxy/internal/secrets"
	"github.com/D0bby999/anyproxy/internal/store"
)

func validateProfileName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("profile name cannot be empty")
	}
	if len(name) > 128 {
		return errors.New("profile name exceeds 128 characters")
	}
	p := pbprofile.DefaultProfile(name)
	return pbprofile.ValidateProfile(&p)
}

type ProfileListSummary struct {
	Names  []string `json:"names"`
	Active string   `json:"active"`
}

type Service struct {
	mu         sync.Mutex
	store      *store.Store
	vault      secrets.Store
	dns        *dnsmap.Store
	tracker    *flows.Tracker
	logs       *flows.LogManager
	drv        driver.Driver
	inbound    *inbound.Server
	inboundErr error
	onEvent    func(topic string, payload any)

	lifecycleMu     sync.Mutex
	needsDriverStop bool

	applyMu      sync.Mutex
	applyPending atomic.Bool

	healthMu     sync.Mutex
	health       ProxyHealthStatus
	healthFails  int
	healthCtx    context.Context
	healthCancel context.CancelFunc
	healthWg     sync.WaitGroup
}

func New(st *store.Store, vault secrets.Store, drv driver.Driver) *Service {
	return NewWithAddr(st, vault, drv, inbound.DefaultListenAddr)
}

func NewWithAddr(st *store.Store, vault secrets.Store, drv driver.Driver, listenAddr string) *Service {
	if listenAddr == "" {
		listenAddr = inbound.DefaultListenAddr
	}
	dns := dnsmap.New(0)
	_ = dns.LoadHostsFile("/etc/hosts")
	tracker := flows.NewTracker(flows.MaxLiveFlows)
	logs := flows.NewLogManager()
	if drv == nil {
		drv = driver.NewPlatformDriver(dns, tracker, logs)
	}
	cfg := inbound.Config{
		ListenAddr: listenAddr,
		Vault:      vault,
		DNS:        dns,
		Tracker:    tracker,
		Logs:       logs,
	}
	gateway, local := drv.(*driver.StoreGateway)
	if local && gateway.IsMacStore() {
		cfg.ProcessResolver = func(net.Addr) inbound.ProcessInfo { return inbound.ProcessInfo{Name: "unknown"} }
	}
	inboundSrv := inbound.NewServer(cfg)
	var inboundErr error
	if local {
		gateway.Server = inboundSrv
	} else {
		inboundErr = inboundSrv.Start()
		if inboundErr != nil {
			logs.LogActivity("ERROR", inboundErr.Error())
		}
	}

	s := &Service{
		store:      st,
		vault:      vault,
		dns:        dns,
		tracker:    tracker,
		logs:       logs,
		drv:        drv,
		inbound:    inboundSrv,
		inboundErr: inboundErr,
	}
	_ = s.syncActiveProfileToDriver()
	return s
}

func (s *Service) SetEventEmitter(fn func(topic string, payload any)) {
	s.mu.Lock()
	s.onEvent = fn
	s.mu.Unlock()
}

func (s *Service) emit(topic string, payload any) {
	s.mu.Lock()
	fn := s.onEvent
	s.mu.Unlock()
	if fn != nil {
		fn(topic, payload)
	}
}

const settingSysProxyOn = "sysproxy_on"

func (s *Service) Close() error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.stopHealthWatchdog()
	err := s.stopOwnedDriver()
	if s.inbound != nil {
		err = errors.Join(err, s.inbound.Stop())
	}
	if s.store != nil {
		err = errors.Join(err, s.store.Close())
	}
	return err
}

func (s *Service) RecoverSystemProxy() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.store == nil || s.inboundErr != nil || s.needsDriverStop {
		return
	}
	if _, ok := s.drv.(*driver.StoreGateway); ok {
		return
	}
	backend := s.drv.Status().Backend
	if runtime.GOOS == "windows" && (backend == "windows-sysproxy" || backend == "windows-windivert") {
		// A crash can precede saving the state marker or a switch to WinDivert.
		mgr := driver.NewSysProxyManager(driver.DefaultSysProxyHost, driver.DefaultSysProxyPort)
		if err := mgr.Disable(); err != nil {
			s.logs.LogActivity("ERROR", "System proxy recovery failed: "+err.Error())
		} else if v, _ := s.store.GetSetting(settingSysProxyOn); v == "1" {
			_ = s.store.SetSetting(settingSysProxyOn, "0")
		}
		return
	}
	if v, _ := s.store.GetSetting(settingSysProxyOn); v != "1" {
		return
	}
	s.needsDriverStop = true
	if err := s.stopOwnedDriver(); err != nil {
		s.logs.LogActivity("ERROR", "System proxy recovery failed: "+err.Error())
		return
	}
	if s.logs != nil {
		s.logs.LogActivity("WARN", "Turned off a system proxy left on by a previous session")
	}
}

func (s *Service) InboundAddr() string {
	if s.inbound != nil {
		return s.inbound.ListenAddr()
	}
	return ""
}

func (s *Service) DNS() *dnsmap.Store { return s.dns }

func (s *Service) Tracker() *flows.Tracker { return s.tracker }

func (s *Service) Logs() *flows.LogManager { return s.logs }

func (s *Service) Driver() driver.Driver { return s.drv }

func (s *Service) ListProfiles() (ProfileListSummary, error) {
	names, active, err := s.store.ListProfileNames()
	if err != nil {
		return ProfileListSummary{}, err
	}
	return ProfileListSummary{Names: names, Active: active}, nil
}

func (s *Service) ActiveProfile() (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	s.fillProxyPasswordIndicators(&p)
	return p, nil
}

func (s *Service) SwitchProfile(name string) (pbprofile.Profile, error) {
	if err := s.store.SetActiveProfile(name); err != nil {
		return pbprofile.Profile{}, err
	}
	if err := s.syncActiveProfileToDriver(); err != nil {
		return pbprofile.Profile{}, err
	}
	s.logs.LogActivity("INFO", "Switched active profile to "+name)
	p, err := s.ActiveProfile()
	s.emit("profile:changed", p)
	s.triggerHealthProbe()
	return p, err
}

func (s *Service) CreateProfile(name string) (pbprofile.Profile, error) {
	name = strings.TrimSpace(name)
	if err := validateProfileName(name); err != nil {
		return pbprofile.Profile{}, err
	}
	if _, err := s.store.GetProfileByName(name); err == nil {
		return pbprofile.Profile{}, fmt.Errorf("profile %q already exists", name)
	}
	def := pbprofile.DefaultProfile(name)
	def.ID = uuid.NewString()
	saved, err := s.store.SaveProfile(def, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.logs.LogActivity("INFO", "Created profile "+saved.Name)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) DuplicateProfile(srcName, newName string) (pbprofile.Profile, error) {
	newName = strings.TrimSpace(newName)
	if err := validateProfileName(newName); err != nil {
		return pbprofile.Profile{}, err
	}
	names, _, err := s.store.ListProfileNames()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	for _, name := range names {
		if name == newName {
			return pbprofile.Profile{}, fmt.Errorf("profile %q already exists", newName)
		}
	}
	src, err := s.store.GetProfileByName(srcName)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	s.hydratePasswords(&src)

	src.ID = uuid.NewString()
	src.Name = newName
	saved, err := s.store.SaveProfile(src, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	for i, px := range saved.Proxies {
		if i < len(src.Proxies) && src.Proxies[i].Password != "" && s.vault != nil {
			_ = s.vault.Set(secrets.ServiceProxy, px.ID, []byte(src.Proxies[i].Password))
		}
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) RenameProfile(oldName, newName string) (pbprofile.Profile, error) {
	newName = strings.TrimSpace(newName)
	if err := validateProfileName(newName); err != nil {
		return pbprofile.Profile{}, err
	}
	if err := s.store.RenameProfile(oldName, newName); err != nil {
		return pbprofile.Profile{}, err
	}
	p, err := s.ActiveProfile()
	s.emit("profile:changed", p)
	return p, err
}

func (s *Service) DeleteProfile(name string) (pbprofile.Profile, error) {
	prof, err := s.store.GetProfileByName(name)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	if err := s.store.DeleteProfile(name); err != nil {
		return pbprofile.Profile{}, err
	}
	if s.vault != nil {
		for _, px := range prof.Proxies {
			_ = s.vault.Delete(secrets.ServiceProxy, px.ID)
		}
	}
	_ = s.syncActiveProfileToDriver()
	p, err := s.ActiveProfile()
	s.emit("profile:changed", p)
	return p, err
}

func (s *Service) ImportProfileJSON(raw []byte, makeActive bool) (pbprofile.Profile, error) {
	parsed, err := pbprofile.ParseProfile(bytes.NewReader(raw))
	if err != nil {
		return pbprofile.Profile{}, err
	}
	if err := s.validateRuleScope(parsed.Rules...); err != nil {
		return pbprofile.Profile{}, err
	}
	passwordsByIdx := make([]string, len(parsed.Proxies))
	for i := range parsed.Proxies {
		passwordsByIdx[i] = parsed.Proxies[i].Password
		parsed.Proxies[i].Password = ""
	}
	saved, err := s.store.SaveProfile(parsed, makeActive)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	if s.vault != nil {
		for i, px := range saved.Proxies {
			if i < len(passwordsByIdx) && passwordsByIdx[i] != "" {
				_ = s.vault.Set(secrets.ServiceProxy, px.ID, []byte(passwordsByIdx[i]))
			}
		}
	}
	if makeActive {
		_ = s.syncActiveProfileToDriver()
	}
	s.fillProxyPasswordIndicators(&saved)
	s.logs.LogActivity("INFO", fmt.Sprintf("Imported profile %q (%d proxies, %d rules)", saved.Name, len(saved.Proxies), len(saved.Rules)))
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) ExportProfileJSON(name string, includePasswords bool) ([]byte, error) {
	var p pbprofile.Profile
	var err error
	if strings.TrimSpace(name) == "" {
		p, err = s.store.ActiveProfile()
	} else {
		p, err = s.store.GetProfileByName(name)
	}
	if err != nil {
		return nil, err
	}
	if includePasswords {
		s.hydratePasswords(&p)
	}
	return pbprofile.MarshalProfile(p)
}

func (s *Service) SaveProxy(px pbprofile.ProxyConfig) (pbprofile.Profile, error) {
	px.Type = pbprofile.ProxyType(strings.ToUpper(strings.TrimSpace(string(px.Type))))
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}

	rawPassword := px.Password
	px.Password = ""
	isNew := px.ID == ""
	if rawPassword != "" && rawPassword != "••••••••" {
		if s.vault == nil {
			return pbprofile.Profile{}, errors.New("cannot save proxy password: vault unavailable")
		}
		check := pbprofile.DefaultProfile("validation")
		check.Proxies = []pbprofile.ProxyConfig{{ID: "validation", Type: px.Type, Host: px.Host, Port: px.Port, Username: px.Username, Password: rawPassword}}
		if err := pbprofile.ValidateProfile(&check); err != nil {
			return pbprofile.Profile{}, err
		}
	}

	if isNew {
		px.ID = uuid.NewString()
		p.Proxies = append(p.Proxies, px)
	} else {
		found := false
		for i := range p.Proxies {
			if p.Proxies[i].ID == px.ID {
				p.Proxies[i] = px
				found = true
				break
			}
		}
		if !found {
			p.Proxies = append(p.Proxies, px)
		}
	}
	if err := pbprofile.ValidateProfile(&p); err != nil {
		return pbprofile.Profile{}, err
	}

	if isNew && len(p.Proxies) == 1 && p.DefaultProxyID == "" {
		p.DefaultProxyID = p.Proxies[0].ID
	}

	if isNew && rawPassword != "" && rawPassword != "••••••••" {
		if err := s.vault.Set(secrets.ServiceProxy, px.ID, []byte(rawPassword)); err != nil {
			return pbprofile.Profile{}, fmt.Errorf("cannot save proxy password: %w", err)
		}
	}
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		if isNew && rawPassword != "" && rawPassword != "••••••••" {
			_ = s.vault.Delete(secrets.ServiceProxy, px.ID)
		}
		return pbprofile.Profile{}, err
	}

	var secretErr error
	if s.vault != nil && !isNew {
		if rawPassword != "" && rawPassword != "••••••••" {
			secretErr = s.vault.Set(secrets.ServiceProxy, px.ID, []byte(rawPassword))
		} else if px.Username == "" && rawPassword == "" {
			secretErr = s.vault.Delete(secrets.ServiceProxy, px.ID)
		}
	}

	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	if secretErr != nil {
		return saved, fmt.Errorf("proxy saved, but credentials could not be updated: %w", secretErr)
	}
	return saved, nil
}

func (s *Service) DeleteProxy(proxyID string) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	kept := make([]pbprofile.ProxyConfig, 0, len(p.Proxies))
	for _, px := range p.Proxies {
		if px.ID != proxyID {
			kept = append(kept, px)
		}
	}
	p.Proxies = kept
	if p.DefaultProxyID == proxyID {
		p.DefaultProxyID = ""
		if len(p.Proxies) > 0 {
			p.DefaultProxyID = p.Proxies[0].ID
		}
	}
	for i := range p.Rules {
		if p.Rules[i].ProxyConfigID == proxyID {
			p.Rules[i].ProxyConfigID = ""
		}
	}
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	if s.vault != nil {
		_ = s.vault.Delete(secrets.ServiceProxy, proxyID)
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) SetDefaultProxy(proxyID string) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	if proxyID != "" {
		found := false
		for _, px := range p.Proxies {
			if px.ID == proxyID {
				found = true
				break
			}
		}
		if !found {
			return pbprofile.Profile{}, fmt.Errorf("proxy %q not found", proxyID)
		}
	}
	p.DefaultProxyID = proxyID
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	s.triggerHealthProbe()
	return saved, nil
}

func (s *Service) TestProxy(ctx context.Context, proxyID, targetHost string, targetPort uint16, emit func(netproxy.CheckStep)) (netproxy.CheckReport, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return netproxy.CheckReport{}, err
	}
	s.hydratePasswords(&p)

	var target *pbprofile.ProxyConfig
	for i := range p.Proxies {
		if p.Proxies[i].ID == proxyID {
			target = &p.Proxies[i]
			break
		}
	}
	if target == nil {
		return netproxy.CheckReport{}, fmt.Errorf("proxy %q not found", proxyID)
	}

	up := netproxy.Upstream{
		ID:                target.ID,
		Name:              target.Name,
		Type:              string(target.Type),
		Host:              target.Host,
		Port:              target.Port,
		Username:          target.Username,
		Password:          target.Password,
		SendDomainToProxy: target.SendDomainToProxy,
	}

	report := netproxy.CheckProxyEx(ctx, up, targetHost, targetPort, func(step netproxy.CheckStep) {
		if emit != nil {
			emit(step)
		}
		s.emit("proxy:check-step", step)
	})
	s.logs.LogActivity("INFO", fmt.Sprintf("Proxy check %s (%s): %s", target.Label(), report.Target, report.Summary))
	if p.DefaultProxyID == proxyID {
		st := s.Status()
		engineActive := st.State == driver.StateRunning && st.Enabled
		if report.Success {
			s.setHealthSnapshot(ProxyHealthStatus{
				ProxyID:    target.ID,
				ProxyName:  target.Name,
				ProxyAddr:  up.Addr(),
				Healthy:    true,
				Checked:    true,
				FailClosed: false,
				LatencyMs:  report.AvgMs,
				CheckedAt:  report.FinishedAt,
			}, 0)
		} else {
			s.setHealthSnapshot(ProxyHealthStatus{
				ProxyID:    target.ID,
				ProxyName:  target.Name,
				ProxyAddr:  up.Addr(),
				Healthy:    false,
				Checked:    true,
				FailClosed: engineActive,
				Error:      report.Summary,
				CheckedAt:  report.FinishedAt,
			}, healthFailureThreshold)
		}
	}
	if report.Success && (report.Country != "" || report.ExitIP != "") &&
		(target.Country != report.Country || target.ExitIP != report.ExitIP) {
		if fresh, ferr := s.store.ActiveProfile(); ferr == nil {
			updated := false
			for i := range fresh.Proxies {
				if fresh.Proxies[i].ID == proxyID {
					fresh.Proxies[i].Country = report.Country
					fresh.Proxies[i].ExitIP = report.ExitIP
					updated = true
					break
				}
			}
			if updated {
				if saved, serr := s.store.SaveProfile(fresh, true); serr == nil {
					s.emit("profile:changed", saved.Name)
				}
			}
		}
	}
	return report, nil
}

func (s *Service) validateRuleScope(rules ...pbprofile.ProxyRule) error {
	gateway, ok := s.drv.(*driver.StoreGateway)
	if !ok || !gateway.IsMacStore() {
		return nil
	}
	for _, r := range rules {
		process := strings.TrimSpace(r.ProcessNames)
		if r.Enabled && (r.ExcludeProcess || (process != "" && process != "*")) {
			return fmt.Errorf("Mac App Store sandbox cannot identify other apps: set rule %q to all apps or disable it", r.Name)
		}
	}
	return nil
}

func (s *Service) SaveRule(r pbprofile.ProxyRule) (pbprofile.Profile, error) {
	if err := s.validateRuleScope(r); err != nil {
		return pbprofile.Profile{}, err
	}
	r.Protocol = pbprofile.RuleProtocol(strings.ToUpper(string(r.Protocol)))
	r.Action = pbprofile.RuleAction(strings.ToUpper(string(r.Action)))
	if r.ExcludeProcess {
		hasApp := false
		for _, tok := range strings.FieldsFunc(r.ProcessNames, func(c rune) bool { return c == ';' || c == ',' }) {
			tok = strings.TrimSpace(tok)
			if tok == "*" {
				return pbprofile.Profile{}, errors.New("exclude mode cannot use '*' wildcard")
			}
			if tok != "" {
				hasApp = true
			}
		}
		if !hasApp {
			return pbprofile.Profile{}, errors.New("exclude mode requires at least one application name")
		}
	}
	if strings.TrimSpace(r.ProcessNames) == "" {
		r.ProcessNames = "*"
	}
	if strings.TrimSpace(r.TargetHosts) == "" {
		r.TargetHosts = "*"
	}
	if strings.TrimSpace(r.TargetPorts) == "" {
		r.TargetPorts = "*"
	}
	if r.Protocol == "" {
		r.Protocol = pbprofile.ProtoBoth
	}
	if r.Action == "" {
		r.Action = pbprofile.ActionProxy
	}
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}

	if r.ID == "" {
		r.ID = uuid.NewString()
		p.Rules = append(p.Rules, r)
	} else {
		found := false
		for i := range p.Rules {
			if p.Rules[i].ID == r.ID {
				p.Rules[i] = r
				found = true
				break
			}
		}
		if !found {
			p.Rules = append(p.Rules, r)
		}
	}
	if err := pbprofile.ValidateProfile(&p); err != nil {
		return pbprofile.Profile{}, err
	}

	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) DeleteRule(ruleID string) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	kept := make([]pbprofile.ProxyRule, 0, len(p.Rules))
	for _, rl := range p.Rules {
		if rl.ID != ruleID {
			kept = append(kept, rl)
		}
	}
	p.Rules = kept
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) ToggleRule(ruleID string, enabled bool) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	for i := range p.Rules {
		if p.Rules[i].ID == ruleID {
			p.Rules[i].Enabled = enabled
			if err := s.validateRuleScope(p.Rules[i]); err != nil {
				return pbprofile.Profile{}, err
			}
			break
		}
	}
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) MoveRule(ruleID string, delta int) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	idx := -1
	for i := range p.Rules {
		if p.Rules[i].ID == ruleID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return pbprofile.Profile{}, errors.New("rule not found")
	}
	target := idx + delta
	if target < 0 || target >= len(p.Rules) {
		s.fillProxyPasswordIndicators(&p)
		return p, nil
	}
	p.Rules[idx], p.Rules[target] = p.Rules[target], p.Rules[idx]
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) CloneRule(ruleID string) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	for i, rl := range p.Rules {
		if rl.ID == ruleID {
			clone := rl
			clone.ID = uuid.NewString()
			if clone.Name != "" {
				clone.Name = clone.Name + " (Copy)"
			}
			out := make([]pbprofile.ProxyRule, 0, len(p.Rules)+1)
			out = append(out, p.Rules[:i+1]...)
			out = append(out, clone)
			out = append(out, p.Rules[i+1:]...)
			p.Rules = out
			saved, err := s.store.SaveProfile(p, true)
			if err != nil {
				return pbprofile.Profile{}, err
			}
			_ = s.syncActiveProfileToDriver()
			s.fillProxyPasswordIndicators(&saved)
			s.emit("profile:changed", saved)
			return saved, nil
		}
	}
	return pbprofile.Profile{}, errors.New("rule not found")
}

func (s *Service) ImportRulesJSON(raw []byte) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	imported, err := pbprofile.ParseRulesJSON(bytes.NewReader(raw), p.DefaultProxyID)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	if err := s.validateRuleScope(imported...); err != nil {
		return pbprofile.Profile{}, err
	}
	for _, r := range imported {
		r.ID = uuid.NewString()
		p.Rules = append(p.Rules, r)
	}
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.logs.LogActivity("INFO", fmt.Sprintf("Imported %d rule(s) into profile %q", len(imported), saved.Name))
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) ExportRulesJSON(ruleIDs []string) ([]byte, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return nil, err
	}
	if len(ruleIDs) == 0 {
		return pbprofile.MarshalRulesJSON(p.Rules)
	}
	want := make(map[string]struct{}, len(ruleIDs))
	for _, id := range ruleIDs {
		want[id] = struct{}{}
	}
	selected := make([]pbprofile.ProxyRule, 0, len(ruleIDs))
	for _, rl := range p.Rules {
		if _, ok := want[rl.ID]; ok {
			selected = append(selected, rl)
		}
	}
	return pbprofile.MarshalRulesJSON(selected)
}

func (s *Service) StartEngine(ctx context.Context) (driver.EngineStatus, error) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.inboundErr != nil {
		return s.Status(), s.inboundErr
	}
	if err := s.syncActiveProfileToDriver(); err != nil {
		return s.Status(), err
	}
	s.needsDriverStop = true
	if err := s.drv.Start(ctx); err != nil {
		return s.Status(), err
	}
	if _, local := s.drv.(*driver.StoreGateway); !local && s.store != nil {
		_ = s.store.SetSetting(settingSysProxyOn, "1")
	}
	st := s.Status()
	s.emit("engine:status", st)
	s.startHealthWatchdog()
	return st, nil
}

func (s *Service) StopEngine() (driver.EngineStatus, error) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.stopHealthWatchdog()
	err := s.stopOwnedDriver()
	st := s.Status()
	s.emit("engine:status", st)
	return st, err
}

func (s *Service) stopOwnedDriver() error {
	if !s.needsDriverStop {
		return nil
	}
	if err := s.drv.Stop(); err != nil {
		return err
	}
	s.needsDriverStop = false
	if _, local := s.drv.(*driver.StoreGateway); !local && s.store != nil {
		return s.store.SetSetting(settingSysProxyOn, "0")
	}
	return nil
}

func (s *Service) SetEngineEnabled(enabled bool) (driver.EngineStatus, error) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if !s.needsDriverStop {
		return s.Status(), errors.New("start the engine before pausing or resuming it")
	}
	err := s.drv.SetEnabled(enabled)
	st := s.Status()
	s.emit("engine:status", st)
	return st, err
}

func (s *Service) Status() driver.EngineStatus {
	st := s.drv.Status()
	st.ProfileApplyPending = s.applyPending.Load()
	if s.inboundErr != nil {
		st.State = driver.StateError
		st.Message = s.inboundErr.Error()
	}
	return st
}

func (s *Service) UpdateOptions(trafficLogging, dnsViaProxy, logEveryConn, autoClearLogs bool) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	p.TrafficLoggingEnabled = trafficLogging
	p.DnsViaProxy = dnsViaProxy
	p.LogEveryConnection = logEveryConn
	p.AutoClearConnectionLogs = autoClearLogs

	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) SaveLogFilters(filters []pbprofile.LogFilter) (pbprofile.Profile, error) {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return pbprofile.Profile{}, err
	}
	p.LogFilters = filters
	saved, err := s.store.SaveProfile(p, true)
	if err != nil {
		return pbprofile.Profile{}, err
	}
	_ = s.syncActiveProfileToDriver()
	s.fillProxyPasswordIndicators(&saved)
	s.emit("profile:changed", saved)
	return saved, nil
}

func (s *Service) GetFlows(limit int) ([]flows.Flow, error) {
	return s.drv.GetFlows(limit)
}

func (s *Service) ClearClosedFlows() int {
	return s.drv.ClearClosedFlows()
}

func (s *Service) GetConnectionLogs(limit int) ([]flows.ConnectionLogEntry, error) {
	return s.logs.ConnectionLogs(limit), nil
}

func (s *Service) ClearConnectionLogs() {
	s.logs.ClearConnectionLogs()
}

func (s *Service) GetActivityLogs(limit int) ([]flows.ActivityLogEntry, error) {
	return s.logs.ActivityLogs(limit), nil
}

func (s *Service) ClearActivityLogs() {
	s.logs.ClearActivityLogs()
}

func (s *Service) RetryProfileSync() (driver.EngineStatus, error) {
	err := s.syncActiveProfileToDriver()
	return s.Status(), err
}

func (s *Service) syncActiveProfileToDriver() error {
	s.applyMu.Lock()
	err := s.applyActiveProfile()
	pending := err != nil
	wasPending := s.applyPending.Swap(pending)
	s.applyMu.Unlock()
	if pending != wasPending {
		s.emit("engine:status", s.Status())
	}
	return err
}

func (s *Service) applyActiveProfile() error {
	p, err := s.store.ActiveProfile()
	if err != nil {
		return err
	}
	if err := s.validateRuleScope(p.Rules...); err != nil {
		return err
	}
	s.hydratePasswords(&p)
	syncedRules := p.Rules
	if p.DefaultProxyID == "" {
		if ruleProxyID := effectiveDefaultProxyID(p); ruleProxyID != "" {
			syncedRules = append([]pbprofile.ProxyRule(nil), p.Rules...)
			for i := range syncedRules {
				if syncedRules[i].Action == pbprofile.ActionProxy && syncedRules[i].ProxyConfigID == "" {
					syncedRules[i].ProxyConfigID = ruleProxyID
				}
			}
		}
	}
	if s.inbound != nil {
		s.inbound.SyncProfile(p.Proxies, syncedRules, p.DefaultProxyID)
	}
	return s.drv.SyncProfile(p.Proxies, syncedRules, driver.RuntimeOptions{
		TrafficLoggingEnabled:   p.TrafficLoggingEnabled,
		DnsViaProxy:             p.DnsViaProxy,
		LogEveryConnection:      p.LogEveryConnection,
		AutoClearConnectionLogs: p.AutoClearConnectionLogs,
		DefaultProxyID:          p.DefaultProxyID,
		LogFilters:              p.LogFilters,
	})
}

func effectiveDefaultProxyID(p pbprofile.Profile) string {
	if p.DefaultProxyID != "" {
		return p.DefaultProxyID
	}
	if len(p.Proxies) > 0 {
		return p.Proxies[0].ID
	}
	return ""
}

func (s *Service) hydratePasswords(p *pbprofile.Profile) {
	if s.vault == nil {
		return
	}
	for i := range p.Proxies {
		if pw, err := s.vault.Get(secrets.ServiceProxy, p.Proxies[i].ID); err == nil && len(pw) > 0 {
			p.Proxies[i].Password = string(pw)
		}
	}
}

func (s *Service) fillProxyPasswordIndicators(p *pbprofile.Profile) {
	if s.vault == nil {
		return
	}
	for i := range p.Proxies {
		if pw, err := s.vault.Get(secrets.ServiceProxy, p.Proxies[i].ID); err == nil && len(pw) > 0 {
			p.Proxies[i].Password = "••••••••"
		}
	}
}
