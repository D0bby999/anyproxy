// SPDX-License-Identifier: AGPL-3.0-or-later

package rules

import "net/netip"

func IsLoopbackAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	u := addr.Unmap()
	return u.IsLoopback()
}

func ShouldBypassProxy(destIP string, destPort uint16, isUDP bool, localhostViaProxy bool) bool {
	if isUDP && (destPort == 67 || destPort == 68 || destPort == 546 || destPort == 547) {
		return true
	}
	addr, err := netip.ParseAddr(destIP)
	if err != nil {
		return false
	}
	u := addr.Unmap()
	if u.IsLoopback() {
		if destPort == 53 {
			return true
		}
		return !localhostViaProxy
	}
	if u.IsUnspecified() || u.IsMulticast() || u.IsLinkLocalUnicast() || u.IsLinkLocalMulticast() {
		return true
	}
	if u.Is4() {
		b := u.As4()
		if b[0] == 0 || b[3] == 255 {
			return true
		}
		return false
	}
	b16 := u.As16()
	if b16[0] == 0xfe && (b16[1]&0xc0) == 0xc0 {
		return true
	}
	return false
}
