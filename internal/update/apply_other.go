// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build (!darwin && !windows) || mas || (windows && msstore)

package update

import "errors"

func Apply(pkg string, pid int) error {
	if ManagedByStore {
		return ErrStoreManaged
	}
	return errors.New("in-app updates are only supported on macOS and Windows")
}

func CleanStale() {}
