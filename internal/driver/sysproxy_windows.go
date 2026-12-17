// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows && !msstore

package driver

import (
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	proxyBackup      = "AnyProxy.Backup.v1"
	proxyBypass      = "localhost;127.*;10.*;192.168.*;<local>"
)

var internetSetOption = windows.NewLazySystemDLL("wininet.dll").NewProc("InternetSetOptionW")

func setWindowsProxy(addr string, enable bool) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	changed, err := updateWindowsProxy(key, addr, enable)
	if changed {
		const settingsChanged, refresh = 39, 37
		internetSetOption.Call(0, settingsChanged, 0, 0)
		internetSetOption.Call(0, refresh, 0, 0)
	}
	return err
}

type proxySnapshot struct {
	Server, Override *string
	Enabled          *uint32
}

func readProxySnapshot(key registry.Key) (proxySnapshot, error) {
	readString := func(name string) (*string, error) {
		v, typ, err := key.GetStringValue(name)
		if err == registry.ErrNotExist {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if typ != registry.SZ {
			return nil, fmt.Errorf("%s: %w", name, registry.ErrUnexpectedType)
		}
		return &v, nil
	}
	var s proxySnapshot
	var err error
	if s.Server, err = readString("ProxyServer"); err != nil {
		return s, err
	}
	if s.Override, err = readString("ProxyOverride"); err != nil {
		return s, err
	}
	v, typ, err := key.GetIntegerValue("ProxyEnable")
	if err == registry.ErrNotExist {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if typ != registry.DWORD {
		return s, fmt.Errorf("ProxyEnable: %w", registry.ErrUnexpectedType)
	}
	s.Enabled = new(uint32(v))
	return s, nil
}

func updateWindowsProxy(key registry.Key, addr string, enable bool) (bool, error) {
	data, _, err := key.GetBinaryValue(proxyBackup)
	if err == nil {
		var saved proxySnapshot
		if err := json.Unmarshal(data, &saved); err != nil {
			return false, err
		}
		if !enable {
			return true, restoreWindowsProxy(key, addr, saved)
		}
		current, err := readProxySnapshot(key)
		if err != nil {
			return false, err
		}
		if current.Server == nil || *current.Server != addr || current.Enabled == nil || *current.Enabled != 1 {
			return false, errors.New("Windows proxy settings changed; disconnect before reconnecting")
		}
		return false, nil
	}
	if err != registry.ErrNotExist {
		return false, err
	}
	if !enable {
		return false, nil
	}
	saved, err := readProxySnapshot(key)
	if err != nil {
		return false, err
	}
	data, err = json.Marshal(saved)
	if err != nil {
		return false, err
	}
	if err := key.SetBinaryValue(proxyBackup, data); err != nil {
		return false, err
	}
	err = key.SetStringValue("ProxyServer", addr)
	if err == nil {
		err = key.SetStringValue("ProxyOverride", proxyBypass)
	}
	if err == nil {
		err = key.SetDWordValue("ProxyEnable", 1)
	}
	if err != nil {
		return true, errors.Join(err, restoreWindowsProxy(key, addr, saved))
	}
	return true, nil
}

func restoreWindowsProxy(key registry.Key, addr string, saved proxySnapshot) error {
	current, err := readProxySnapshot(key)
	if err != nil {
		return err
	}
	if current.Server == nil || *current.Server != addr {
		return key.DeleteValue(proxyBackup)
	}
	if current.Enabled != nil && *current.Enabled == 1 {
		if saved.Enabled == nil {
			err = key.DeleteValue("ProxyEnable")
		} else {
			err = key.SetDWordValue("ProxyEnable", *saved.Enabled)
		}
		if err != nil {
			return err
		}
	}
	restoreString := func(name string, old *string) error {
		if old == nil {
			return key.DeleteValue(name)
		}
		return key.SetStringValue(name, *old)
	}
	if current.Override != nil && *current.Override == proxyBypass {
		if err := restoreString("ProxyOverride", saved.Override); err != nil {
			return err
		}
	}
	if err := restoreString("ProxyServer", saved.Server); err != nil {
		return err
	}
	return key.DeleteValue(proxyBackup)
}
