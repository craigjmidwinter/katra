package viewer

import (
	"net"
	"testing"
)

// TestListenIsLoopbackUnlessLAN: the default listener is reachable from this
// machine only; --lan gives the wildcard address.
func TestListenIsLoopbackUnlessLAN(t *testing.T) {
	for _, lan := range []bool{false, true} {
		ln, err := listen(0, lan)
		if err != nil {
			t.Fatal(err)
		}
		ip := ln.Addr().(*net.TCPAddr).IP
		_ = ln.Close()
		if lan && !ip.IsUnspecified() {
			t.Errorf("--lan listens on %s, want the wildcard", ip)
		}
		if !lan && !ip.IsLoopback() {
			t.Errorf("default listens on %s, want loopback", ip)
		}
	}
}
