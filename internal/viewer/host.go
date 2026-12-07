package viewer

import (
	"net"
	"net/http"
	"os"
	"strings"
)

// hostRefused is all a request under the wrong name is told. It does not repeat
// the name.
const hostRefused = "forbidden: this server does not answer to that host name — use the address it printed"

// checkHost refuses a request whose Host header is not a name of this server.
// Listening on loopback is not enough by itself: a web page the user visits can
// point its own domain at 127.0.0.1 (DNS rebinding) and read the answers. The
// browser still sends that domain as Host.
func checkHost(next http.Handler, lan bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ownHost(r.Host, lan) {
			http.Error(w, hostRefused, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ownHost reports whether hostport, with any port, names this server: loopback
// always, and with --lan also this machine's name and network addresses.
func ownHost(hostport string, lan bool) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil { // no port
		host = strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
	}
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	if !lan {
		return false
	}
	if name, err := os.Hostname(); err == nil && strings.EqualFold(host, name) {
		return true
	}
	// Read each time, so that a new address does not need a restart.
	for _, ip := range lanAddrs() {
		if host == ip {
			return true
		}
	}
	return false
}
