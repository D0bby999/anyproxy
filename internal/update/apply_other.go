// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !darwin && !windows

package update

import "errors"

func Apply(pkg string, pid int) error {
	return errors.New("in-app updates are only supported on macOS and Windows")
}

func CleanStale() {}
