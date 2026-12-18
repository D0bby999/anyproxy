// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin && mas && mas_tunnel

package driver

import (
	"context"
	"errors"
	"testing"
)

func TestMASTunnelDriverLifecycle(t *testing.T) {
	drv := NewMASTunnelDriver("127.0.0.1", 10800, nil, nil, nil)
	installed := false
	started := 0
	stopped := 0
	var startErr, stopErr error

	drv.availBridge = func(string) bool { return installed }
	drv.startBridge = func(extID, name, host string, port int) error {
		if startErr != nil {
			return startErr
		}
		if extID != masTunnelBundleID || host != "127.0.0.1" || port != 10800 {
			t.Fatalf("unexpected start args: %s %s %s:%d", extID, name, host, port)
		}
		started++
		return nil
	}
	drv.stopBridge = func() error {
		if stopErr != nil {
			return stopErr
		}
		stopped++
		return nil
	}

	if err := drv.Start(context.Background()); err == nil {
		t.Fatal("expected error when appex is missing")
	}

	installed = true
	if err := drv.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	st := drv.Status()
	if st.Backend != "macos-mas-tunnel" || st.State != StateRunning || !st.ExtensionInstalled {
		t.Fatalf("unexpected status after start: %+v", st)
	}

	if err := drv.SetEnabled(false); err != nil || stopped != 1 {
		t.Fatalf("pause failed: err=%v stopped=%d", err, stopped)
	}
	if err := drv.SetEnabled(true); err != nil || started != 2 {
		t.Fatalf("resume failed: err=%v started=%d", err, started)
	}

	stopErr = errors.New("tunnel stop timeout")
	if err := drv.Stop(); !errors.Is(err, stopErr) {
		t.Fatalf("expected stop error, got %v", err)
	}
	stopErr = nil
	if err := drv.Stop(); err != nil || drv.Status().State != StateStopped {
		t.Fatalf("Stop failed: err=%v status=%+v", err, drv.Status())
	}
}
