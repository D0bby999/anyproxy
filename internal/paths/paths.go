// SPDX-License-Identifier: AGPL-3.0-or-later

package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

type Dirs struct {
	Root string
}

const EnvDataDir = "ANYPROXY_DATA_DIR"

func Default() (Dirs, error) {
	if v := os.Getenv(EnvDataDir); v != "" && filepath.IsAbs(v) {
		return Dirs{Root: filepath.Clean(v)}, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return Dirs{}, err
	}
	return defaultForBase(base)
}

func defaultForBase(base string) (Dirs, error) {
	current, legacy := filepath.Join(base, "AnyProxy"), filepath.Join(base, "AnyProxyXa")
	_, oldErr := os.Lstat(legacy)
	_, newErr := os.Lstat(current)
	if oldErr != nil && !os.IsNotExist(oldErr) {
		return Dirs{}, fmt.Errorf("inspect legacy data directory: %w", oldErr)
	}
	if newErr != nil && !os.IsNotExist(newErr) {
		return Dirs{}, fmt.Errorf("inspect data directory: %w", newErr)
	}
	if oldErr == nil && newErr == nil {
		return Dirs{}, fmt.Errorf("both AnyProxy and legacy data directories exist; resolve manually before starting")
	}
	if oldErr == nil {
		return Dirs{Root: legacy}, nil
	}
	return Dirs{Root: current}, nil
}

func (d Dirs) DB() string       { return filepath.Join(d.Root, "state.json") }
func (d Dirs) Vault() string    { return filepath.Join(d.Root, "secrets.vault") }
func (d Dirs) Profiles() string { return filepath.Join(d.Root, "profiles") }
func (d Dirs) Logs() string     { return filepath.Join(d.Root, "logs") }
func (d Dirs) Backups() string  { return filepath.Join(d.Root, "backups") }

func (d Dirs) Ensure() error {
	for _, p := range []string{d.Root, d.Profiles(), d.Logs(), d.Backups()} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", p, err)
		}
		if err := os.Chmod(p, 0o700); err != nil {
			return fmt.Errorf("chmod %s: %w", p, err)
		}
	}
	return nil
}
