// SPDX-License-Identifier: AGPL-3.0-or-later

package driver

import (
	"context"

	"github.com/D0bby999/anyproxy/internal/flows"
	"github.com/D0bby999/anyproxy/internal/pbprofile"
)

type EngineState string

const (
	StateStopped  EngineState = "stopped"
	StateStarting EngineState = "starting"
	StateRunning  EngineState = "running"
	StatePaused   EngineState = "paused"
	StateDegraded EngineState = "degraded"
	StateError    EngineState = "error"
)

type EngineStatus struct {
	State               EngineState `json:"state"`
	Enabled             bool        `json:"enabled"`
	Backend             string      `json:"backend"`
	StoreLicense        string      `json:"storeLicense,omitempty"`
	TrialEndsAt         int64       `json:"trialEndsAt,omitempty"`
	StoreID             string      `json:"storeId,omitempty"`
	ExtensionInstalled  bool        `json:"extensionInstalled"`
	DNSProxyActive      *bool       `json:"dnsProxyActive,omitempty"`
	ProfileApplyPending bool        `json:"profileApplyPending,omitempty"`
	ActiveProxies       int         `json:"activeProxies"`
	ActiveRules         int         `json:"activeRules"`
	ActiveFlows         int         `json:"activeFlows"`
	Message             string      `json:"message,omitempty"`
}

type RuntimeOptions struct {
	TrafficLoggingEnabled   bool                  `json:"trafficLoggingEnabled"`
	DnsViaProxy             bool                  `json:"dnsViaProxy"`
	LogEveryConnection      bool                  `json:"logEveryConnection"`
	AutoClearConnectionLogs bool                  `json:"autoClearConnectionLogs"`
	DefaultProxyID          string                `json:"defaultProxyId,omitempty"`
	LogFilters              []pbprofile.LogFilter `json:"logFilters,omitempty"`
}

type Driver interface {
	Start(ctx context.Context) error
	Stop() error
	SetEnabled(enabled bool) error
	Status() EngineStatus
	SyncProfile(proxies []pbprofile.ProxyConfig, rules []pbprofile.ProxyRule, opts RuntimeOptions) error
	GetFlows(max int) ([]flows.Flow, error)
	ClearClosedFlows() int
}
