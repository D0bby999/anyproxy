// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows && msstore

package driver

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/D0bby999/anyproxy/internal/dnsmap"
	"github.com/D0bby999/anyproxy/internal/flows"
)

var storeID string

func NewPlatformDriver(dns *dnsmap.Store, tracker *flows.Tracker, logs *flows.LogManager) Driver {
	return &StoreGateway{MockDriver: NewMockDriver(StoreBackend, dns, tracker, logs), storeID: storeID, query: readStoreLicense}
}

var loadStoreQuery = sync.OnceValue(func() uintptr {
	exe, err := os.Executable()
	if err != nil {
		return 0
	}
	path := filepath.Join(filepath.Dir(exe), "AnyProxy.Store.dll")
	dll, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return 0
	}
	query, _ := windows.GetProcAddress(dll, "ReadStoreLicense")
	return query
})

func readStoreLicense() int64 {
	query := loadStoreQuery()
	if query == 0 {
		return -1
	}
	result, _, _ := syscall.SyscallN(query)
	return int64(result)
}
