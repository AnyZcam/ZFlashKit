package hub

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"zflashkit/internal/catalog"
)

// trusted are the keys the app takes a list of ZFlashCore builds from, each
// as `zfpub keygen` says its public half. A key is replaced by adding the
// new one here first, in a version of the app that goes out before lists
// are signed with it.
//
// None is set yet: the first is made when the server goes live. Until then
// the app takes no list but that of a server on this computer.
var trusted = []string{}

// The environment variables that point a development app at another server,
// and let it take the list of a server on this computer.
const (
	EnvServer = "ZFLASHKIT_SERVER"
	EnvKey    = "ZFLASHKIT_CATALOG_KEY"
)

// Settings returns where the server is and which keys its list may be
// signed with: the app's own, and for a server on this computer the key the
// environment names. A key of the environment is not taken for a server
// elsewhere: what the app believes of the real one is built into it.
func Settings() (base string, keys []catalog.Key, err error) {
	base = strings.TrimSuffix(os.Getenv(EnvServer), "/")
	if base == "" {
		base = Address
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && local(u.Hostname()))) {
		return "", nil, fmt.Errorf("%s=%s is not an https address, nor an http one on this computer", EnvServer, base)
	}
	for _, text := range trusted {
		key, err := catalog.ParsePublic(text)
		if err != nil {
			return "", nil, fmt.Errorf("a key built into the app: %v", err)
		}
		keys = append(keys, key)
	}
	if text := os.Getenv(EnvKey); text != "" && local(u.Hostname()) {
		key, err := catalog.ParsePublic(text)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %v", EnvKey, err)
		}
		keys = append(keys, key)
	}
	return base, keys, nil
}

// local reports whether a host is this computer.
func local(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
