package extension

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Permissions are the capabilities an extension's tools get beyond the
// default sandbox. Both are part of the reviewed manifest, so changing them
// changes the bundle hash and drops any always-allow grant.
type Permissions struct {
	// Network lists the only hosts tools may reach, as "api.example.com",
	// "*.example.com" or either with ":port". Without a port, 443 and 80 are
	// allowed. Requests go through a local proxy that refuses every other
	// host and any address on this computer or a private network.
	Network []string `json:"network,omitempty"`
	// Storage gives the extension one private folder that persists between
	// calls, passed as HCB_EXTENSION_DATA. Nothing else is writable.
	Storage bool `json:"storage,omitempty"`
}

// MaximumStorageBytes caps an extension's data folder. A call that leaves the
// folder larger fails so the next call cannot keep growing it.
const MaximumStorageBytes = 64 << 20

const maximumNetworkHosts = 16

var networkHostPattern = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func validatePermissions(permissions Permissions) error {
	if len(permissions.Network) > maximumNetworkHosts {
		return fmt.Errorf("an extension may declare at most %d network hosts", maximumNetworkHosts)
	}
	seen := map[string]struct{}{}
	for _, entry := range permissions.Network {
		if _, _, err := parseNetworkHost(entry); err != nil {
			return err
		}
		if _, ok := seen[entry]; ok {
			return fmt.Errorf("network host %q is declared more than once", entry)
		}
		seen[entry] = struct{}{}
	}
	return nil
}

// parseNetworkHost accepts a lowercase DNS name with an optional leading
// "*." and optional port. IP literals and single-label names such as
// localhost are refused, so a declaration cannot point at this computer or
// the local network by name.
func parseNetworkHost(entry string) (string, int, error) {
	host, port := entry, 0
	if name, value, ok := strings.Cut(entry, ":"); ok {
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 || number > 65535 || strconv.Itoa(number) != value {
			return "", 0, fmt.Errorf("network host %q has an invalid port", entry)
		}
		host, port = name, number
	}
	if len(host) > 253 || !networkHostPattern.MatchString(host) {
		return "", 0, fmt.Errorf("network host %q must be a lowercase domain name such as api.example.com or *.example.com", entry)
	}
	return host, port, nil
}

// NetworkHostAllowed reports whether host:port matches a declared entry.
// "*.example.com" matches subdomains, not example.com itself.
func NetworkHostAllowed(declared []string, host string, port int) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, entry := range declared {
		pattern, allowedPort, err := parseNetworkHost(entry)
		if err != nil {
			continue
		}
		if allowedPort == 0 && port != 443 && port != 80 || allowedPort != 0 && port != allowedPort {
			continue
		}
		if suffix, wildcard := strings.CutPrefix(pattern, "*"); wildcard {
			if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
				return true
			}
		} else if host == pattern {
			return true
		}
	}
	return false
}

// DataDir is an installed extension's private storage folder. Project
// extensions have none: their bundle lives in a repository HCB does not own.
func (i Installed) DataDir() (string, bool) {
	if !i.Manifest.Permissions.Storage || i.Project {
		return "", false
	}
	return filepath.Join(filepath.Dir(i.Root), ".data", i.Manifest.ID), true
}

// DataPath is where Store keeps an extension's data, whether or not it exists.
func (s Store) DataPath(id string) string { return filepath.Join(s.path, ".data", id) }

// ClearData deletes an extension's stored data.
func (s Store) ClearData(id string) error {
	if !extensionIDPattern.MatchString(id) {
		return fmt.Errorf("invalid extension ID %q", id)
	}
	if err := os.RemoveAll(s.DataPath(id)); err != nil {
		return fmt.Errorf("clear data of extension %q: %w", id, err)
	}
	return nil
}

// DirectorySize totals regular files below path; a missing folder is empty.
func DirectorySize(path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// Describe says in one sentence what an extension's tools may do.
func (p Permissions) Describe() string {
	network := "no network access"
	if len(p.Network) > 0 {
		network = "network access to " + strings.Join(p.Network, ", ") + " only"
	}
	storage := "no files kept between calls"
	if p.Storage {
		storage = "a private data folder kept between calls"
	}
	return "Tools run sandboxed with " + network + " and " + storage + "; they cannot change your files."
}
