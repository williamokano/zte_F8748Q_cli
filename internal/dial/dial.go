// Package dial opens the client's network connections, and lets tests make
// sure that none of them can reach a real router.
package dial

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

var loopbackOnly atomic.Bool

// LoopbackOnly blocks connections to other machines until the process ends.
// Every test package that can log in must call it from TestMain.
func LoopbackOnly() { loopbackOnly.Store(true) }

// Context connects to an address. It is meant for http.Transport.
func Context(ctx context.Context, network, address string) (net.Conn, error) {
	if loopbackOnly.Load() {
		// Names are refused too, because they can resolve to anything.
		target, err := netip.ParseAddrPort(address)
		if err != nil || !target.Addr().IsLoopback() {
			return nil, fmt.Errorf("blocked connection to %s: tests must not reach other machines", address)
		}
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	return dialer.DialContext(ctx, network, address)
}
