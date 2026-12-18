// SPDX-License-Identifier: AGPL-3.0-or-later

package driver

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/D0bby999/anyproxy/internal/inbound"
)

const (
	StoreBackend    = "windows-store-gateway"
	MacStoreBackend = "macos-store-gateway"
)

func IsStoreGateway(backend string) bool {
	return backend == StoreBackend || backend == MacStoreBackend
}

type StoreGateway struct {
	*MockDriver
	Server    *inbound.Server
	storeID   string
	query     func() int64
	licenseMu sync.Mutex
	license   int64
	checked   time.Time
}

func (d *StoreGateway) IsMacStore() bool {
	return d.backend == MacStoreBackend
}

func (d *StoreGateway) entitlement(refresh bool) (string, int64) {
	if d.IsMacStore() {
		return "", 0
	}
	if d.query == nil {
		return "unavailable", 0
	}
	d.licenseMu.Lock()
	defer d.licenseMu.Unlock()
	if refresh || time.Since(d.checked) >= time.Minute {
		d.license = d.query()
		d.checked = time.Now()
	}
	switch {
	case d.license < 0:
		return "unavailable", 0
	case d.license == 1:
		return "full", 0
	case d.license > time.Now().Unix():
		return "trial", d.license
	default:
		return "inactive", 0
	}
}

func (d *StoreGateway) Status() EngineStatus {
	st := d.MockDriver.Status()
	st.StoreID = d.storeID
	st.StoreLicense, st.TrialEndsAt = d.entitlement(false)
	return st
}

func (d *StoreGateway) open() error {
	state, _ := d.entitlement(true)
	switch state {
	case "unavailable":
		return errors.New("cannot verify the Microsoft Store license; sign in to Microsoft Store and try again")
	case "inactive":
		return errors.New("no active trial or license; open Microsoft Store from Settings")
	}
	return d.Server.Start()
}

func (d *StoreGateway) Start(ctx context.Context) error {
	if err := d.open(); err != nil {
		return err
	}
	return d.MockDriver.Start(ctx)
}

func (d *StoreGateway) Stop() error {
	return errors.Join(d.Server.Stop(), d.MockDriver.Stop())
}

func (d *StoreGateway) SetEnabled(enabled bool) error {
	if enabled {
		if err := d.open(); err != nil {
			return err
		}
	} else if err := d.Server.Stop(); err != nil {
		return err
	}
	return d.MockDriver.SetEnabled(enabled)
}
