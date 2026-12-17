// SPDX-License-Identifier: AGPL-3.0-or-later

package driver

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/D0bby999/anyproxy/internal/inbound"
	"github.com/D0bby999/anyproxy/internal/netproxy"
)

func TestStoreGatewayLicenseAndListener(t *testing.T) {
	var license int64
	d := &StoreGateway{
		MockDriver: NewMockDriver(StoreBackend, nil, nil, nil),
		Server:     inbound.NewServer(inbound.Config{ListenAddr: "127.0.0.1:0"}),
		query:      func() int64 { return license },
	}
	defer d.Stop()
	for _, v := range []int64{-1, 0, time.Now().Add(-time.Hour).Unix()} {
		license = v
		if d.Start(t.Context()) == nil || d.Status().Enabled || d.Server.ListenAddr() != "127.0.0.1:0" {
			t.Fatalf("gateway started with invalid license %d", v)
		}
	}
	license = time.Now().Add(time.Hour).Unix()
	if err := d.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := d.Status(); st.StoreLicense != "trial" || st.TrialEndsAt != license {
		t.Fatalf("bad trial status: %+v", st)
	}
	addr := d.Server.ListenAddr()
	if err := netproxy.CheckLocalGateway(t.Context(), addr); err != nil {
		t.Fatal(err)
	}
	client, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := d.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := client.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("gateway did not close client on pause: %v", err)
	}
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		c.Close()
		t.Fatal("gateway still listening after pause")
	}
	license = 0
	if d.SetEnabled(true) == nil {
		t.Fatal("resumed without license")
	}
	license = 1
	if err := d.SetEnabled(true); err != nil || d.Status().StoreLicense != "full" {
		t.Fatalf("full license: %v", err)
	}
}
