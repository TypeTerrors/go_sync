// Package mdns browses GoSync services on the available IP families.
package mdns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/grandcat/zeroconf"
)

// Browse keeps each address family independent. The default zeroconf resolver
// requires both multicast joins to succeed, even on IPv4-only Wi-Fi. It can
// also leave the first socket open when the second join fails. A record on
// either transport may carry both IPv4 and IPv6 addresses.
func Browse(ctx context.Context, service string, ifaces []net.Interface) (<-chan *zeroconf.ServiceEntry, error) {
	return browse(ctx, func(family zeroconf.IPType, entries chan<- *zeroconf.ServiceEntry) error {
		resolver, err := zeroconf.NewResolver(zeroconf.SelectIfaces(ifaces), zeroconf.SelectIPTraffic(family))
		if err != nil {
			return err
		}
		return resolver.Browse(ctx, service, "local.", entries)
	})
}

func browse(ctx context.Context, start func(zeroconf.IPType, chan<- *zeroconf.ServiceEntry) error) (<-chan *zeroconf.ServiceEntry, error) {
	out := make(chan *zeroconf.ServiceEntry, 32)
	var wg sync.WaitGroup
	var failures []error
	for _, family := range []zeroconf.IPType{zeroconf.IPv4, zeroconf.IPv6} {
		// Each resolver closes its own channel when its context expires.
		entries := make(chan *zeroconf.ServiceEntry, 32)
		if err := start(family, entries); err != nil {
			failures = append(failures, err)
			continue
		}
		wg.Go(func() {
			// Drain even on cancellation. A resolver blocked sending an entry
			// cannot reach its socket cleanup until the send completes.
			for entry := range entries {
				select {
				case out <- entry:
				case <-ctx.Done():
				}
			}
		})
	}
	if len(failures) == 2 {
		return nil, fmt.Errorf("cannot browse mDNS on IPv4 or IPv6: %w", errors.Join(failures...))
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out, nil
}
