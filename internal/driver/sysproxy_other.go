// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows || msstore

package driver

import "errors"

func setWindowsProxy(string, bool) error {
	return errors.New("system proxy changes are not supported in this build")
}
