// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build mas || (windows && msstore)

package update

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStoreUpdatesNeverContactReleaseServer(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("store edition contacted external updater")
	}))
	defer ts.Close()
	if _, err := CheckForUpdates(t.Context(), ts.URL); err != ErrStoreManaged {
		t.Fatalf("check: %v", err)
	}
	if _, err := Install(t.Context(), ts.URL, t.TempDir(), nil); err != ErrStoreManaged {
		t.Fatalf("install: %v", err)
	}
	if err := Apply("", 0); err != ErrStoreManaged {
		t.Fatalf("apply: %v", err)
	}
}
