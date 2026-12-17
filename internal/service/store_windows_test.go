// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows && msstore

package service

import (
	"path/filepath"
	"testing"

	"github.com/D0bby999/anyproxy/internal/driver"
	"github.com/D0bby999/anyproxy/internal/store"
)

func TestStoreWithoutLicenseCannotOpenListener(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting(settingSysProxyOn, "1"); err != nil {
		t.Fatal(err)
	}
	const addr = "127.0.0.1:0"
	svc := NewWithAddr(st, nil, nil, addr)
	svc.RecoverSystemProxy()
	if svc.InboundAddr() != addr || svc.Status().Backend != driver.StoreBackend {
		t.Fatal("wrong backend or listener opened before the license check")
	}
	if status, err := svc.StartEngine(t.Context()); err == nil || status.Enabled || svc.InboundAddr() != addr {
		t.Fatalf("unlicensed store engine started: %+v, %v", status, err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	if marker, _ := st.GetSetting(settingSysProxyOn); marker != "1" {
		t.Fatal("Store build changed Desktop proxy recovery state")
	}
}
