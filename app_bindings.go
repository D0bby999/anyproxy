// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/D0bby999/anyproxy/internal/driver"
	"github.com/D0bby999/anyproxy/internal/flows"
	"github.com/D0bby999/anyproxy/internal/netproxy"
	"github.com/D0bby999/anyproxy/internal/paths"
	"github.com/D0bby999/anyproxy/internal/pbprofile"
	"github.com/D0bby999/anyproxy/internal/service"
	"github.com/D0bby999/anyproxy/internal/update"
)

func (a *App) StartupError() string {
	if a.startErr != nil {
		return a.startErr.Error()
	}
	return ""
}

func (a *App) ListProfiles() (service.ProfileListSummary, error) {
	if err := a.ready(); err != nil {
		return service.ProfileListSummary{}, err
	}
	return a.svc.ListProfiles()
}

func (a *App) ActiveProfile() (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.ActiveProfile()
}

func (a *App) SwitchProfile(name string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.SwitchProfile(name)
}

func (a *App) CreateProfile(name string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.CreateProfile(name)
}

func (a *App) DuplicateProfile(srcName, newName string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.DuplicateProfile(srcName, newName)
}

func (a *App) RenameProfile(oldName, newName string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.RenameProfile(oldName, newName)
}

func (a *App) DeleteProfile(name string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.DeleteProfile(name)
}

func (a *App) ImportProfileJSON(raw string, makeActive bool) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.ImportProfileJSON([]byte(raw), makeActive)
}

func (a *App) ExportProfileJSON(name string, includePasswords bool) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	raw, err := a.svc.ExportProfileJSON(name, includePasswords)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (a *App) SaveProxy(px pbprofile.ProxyConfig) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.SaveProxy(px)
}

func (a *App) DeleteProxy(proxyID string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.DeleteProxy(proxyID)
}

func (a *App) SetDefaultProxy(proxyID string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.SetDefaultProxy(proxyID)
}

func (a *App) TestProxy(proxyID, targetHost string, targetPort int) (netproxy.CheckReport, error) {
	if err := a.ready(); err != nil {
		return netproxy.CheckReport{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if targetPort <= 0 || targetPort > 65535 {
		targetPort = 80
	}
	return a.svc.TestProxy(ctx, proxyID, targetHost, uint16(targetPort), nil)
}

func (a *App) SaveRule(r pbprofile.ProxyRule) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.SaveRule(r)
}

func (a *App) DeleteRule(ruleID string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.DeleteRule(ruleID)
}

func (a *App) ToggleRule(ruleID string, enabled bool) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.ToggleRule(ruleID, enabled)
}

func (a *App) MoveRule(ruleID string, delta int) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.MoveRule(ruleID, delta)
}

func (a *App) CloneRule(ruleID string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.CloneRule(ruleID)
}

func (a *App) ImportRulesJSON(raw string) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.ImportRulesJSON([]byte(raw))
}

func (a *App) ExportRulesJSON(ruleIDs []string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	raw, err := a.svc.ExportRulesJSON(ruleIDs)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (a *App) SimulateRule(processName, host string, port int, protocol string) (service.RuleSimulationResult, error) {
	if err := a.ready(); err != nil {
		return service.RuleSimulationResult{}, err
	}
	return a.svc.SimulateRule(processName, host, port, protocol)
}

func (a *App) CheckLeak() (service.LeakReport, error) {
	if err := a.ready(); err != nil {
		return service.LeakReport{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.svc.CheckLeak(ctx)
}

func (a *App) ProxyHealth() service.ProxyHealthStatus {
	if a.ready() != nil {
		return service.ProxyHealthStatus{}
	}
	return a.svc.ProxyHealth()
}

func (a *App) CheckActiveProxyHealth() service.ProxyHealthStatus {
	if a.ready() != nil {
		return service.ProxyHealthStatus{}
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.svc.CheckActiveProxyHealth(ctx)
}

func (a *App) TrimMemory() {
	if a.svc != nil {
		a.svc.TrimMemory()
	}
}

func (a *App) StartEngine() (driver.EngineStatus, error) {
	if err := a.ready(); err != nil {
		return driver.EngineStatus{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.svc.StartEngine(ctx)
}

func (a *App) StopEngine() (driver.EngineStatus, error) {
	if err := a.ready(); err != nil {
		return driver.EngineStatus{}, err
	}
	return a.svc.StopEngine()
}

func (a *App) SetEngineEnabled(enabled bool) (driver.EngineStatus, error) {
	if err := a.ready(); err != nil {
		return driver.EngineStatus{}, err
	}
	return a.svc.SetEngineEnabled(enabled)
}

func (a *App) RetryProfileSync() (driver.EngineStatus, error) {
	if err := a.ready(); err != nil {
		return driver.EngineStatus{}, err
	}
	return a.svc.RetryProfileSync()
}

func (a *App) Status() driver.EngineStatus {
	if err := a.ready(); err != nil {
		return driver.EngineStatus{State: driver.StateError, Message: err.Error()}
	}
	return a.svc.Status()
}

func (a *App) UpdateOptions(trafficLogging, dnsViaProxy, logEveryConn, autoClearLogs bool) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.UpdateOptions(trafficLogging, dnsViaProxy, logEveryConn, autoClearLogs)
}

func (a *App) SaveLogFilters(filters []pbprofile.LogFilter) (pbprofile.Profile, error) {
	if err := a.ready(); err != nil {
		return pbprofile.Profile{}, err
	}
	return a.svc.SaveLogFilters(filters)
}

func (a *App) GetFlows(limit int) ([]flows.Flow, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.GetFlows(limit)
}

func (a *App) ClearClosedFlows() int {
	if err := a.ready(); err != nil {
		return 0
	}
	return a.svc.ClearClosedFlows()
}

func (a *App) GetConnectionLogs(limit int) ([]flows.ConnectionLogEntry, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.GetConnectionLogs(limit)
}

func (a *App) ClearConnectionLogs() {
	if a.svc != nil {
		a.svc.ClearConnectionLogs()
	}
}

func (a *App) GetActivityLogs(limit int) ([]flows.ActivityLogEntry, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.GetActivityLogs(limit)
}

func (a *App) ClearActivityLogs() {
	if a.svc != nil {
		a.svc.ClearActivityLogs()
	}
}

func (a *App) PickProcessExecutable() (string, error) {
	if a.ctx == nil {
		return "", nil
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Process Executable or Application Bundle",
	})
}

func (a *App) CheckForUpdates() (update.ReleaseInfo, error) {
	if update.ManagedByStore {
		return update.ReleaseInfo{CurrentVersion: update.Current}, nil
	}
	ctx := context.Background()
	if a.ctx != nil {
		ctx = a.ctx
	}
	return update.CheckForUpdates(ctx, "")
}

func (a *App) InstallUpdate() error {
	if update.ManagedByStore {
		return update.ErrStoreManaged
	}
	if err := a.ready(); err != nil {
		return err
	}
	dirs, err := paths.Default()
	if err != nil {
		return err
	}
	ctx := context.Background()
	if a.ctx != nil {
		ctx = a.ctx
	}
	var last int64
	_, err = update.Install(ctx, "", filepath.Join(dirs.Root, "updates"), func(done, total int64) {
		if a.ctx != nil && (done-last >= 512<<10 || (total > 0 && done == total)) {
			last = done
			runtime.EventsEmit(a.ctx, "update:progress", map[string]int64{
				"done":  done,
				"total": total,
			})
		}
	})
	if err != nil {
		return err
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		if a.svc != nil {
			_ = a.svc.Close()
		}
		if a.ctx != nil {
			runtime.Quit(a.ctx)
		}
	}()
	return nil
}

func (a *App) SetCompactMode(compact bool, alwaysOnTop bool) {
	if a.ctx == nil {
		return
	}
	go a.applyCompactMode(compact, alwaysOnTop)
}

func (a *App) applyCompactMode(compact bool, alwaysOnTop bool) {
	ctx := a.ctx
	if ctx == nil {
		return
	}
	a.posMu.Lock()
	wasCompact := a.isCompact
	if compact && !wasCompact {
		if fx, fy := runtime.WindowGetPosition(ctx); fx >= 0 && fy >= 0 && fx <= 3800 && fy <= 2400 {
			a.fullX, a.fullY = fx, fy
			if a.store != nil {
				_ = a.store.SetSetting("full_pos", fmt.Sprintf("%d,%d", fx, fy))
			}
		}
		a.isCompact = true
		cx, cy := a.compactX, a.compactY
		a.posMu.Unlock()

		runtime.WindowSetSize(ctx, 336, 620)
		runtime.WindowSetPosition(ctx, cx, cy)
		runtime.WindowSetAlwaysOnTop(ctx, alwaysOnTop)
		runtime.WindowShow(ctx)
		a.refreshTray()
		return
	}
	if compact && wasCompact {
		a.posMu.Unlock()
		runtime.WindowSetAlwaysOnTop(ctx, alwaysOnTop)
		runtime.WindowShow(ctx)
		return
	}
	if !compact && wasCompact {
		if cx, cy := runtime.WindowGetPosition(ctx); cx >= 0 && cy >= 0 && cx <= 3800 && cy <= 2400 {
			a.compactX, a.compactY = cx, cy
			if a.store != nil {
				_ = a.store.SetSetting("compact_pos", fmt.Sprintf("%d,%d", cx, cy))
			}
		}
		a.isCompact = false
		fx, fy := a.fullX, a.fullY
		a.posMu.Unlock()

		runtime.WindowSetAlwaysOnTop(ctx, false)
		runtime.WindowSetSize(ctx, 1080, 680)
		runtime.WindowSetPosition(ctx, fx, fy)
		runtime.WindowShow(ctx)
		a.refreshTray()
		return
	}
	a.posMu.Unlock()
}
