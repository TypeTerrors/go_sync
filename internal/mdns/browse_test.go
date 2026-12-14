package mdns

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/grandcat/zeroconf"
)

func TestBrowseOneWorkingFamilyIsEnough(t *testing.T) {
	for _, tc := range []struct {
		name string
		up   zeroconf.IPType
	}{
		{"IPv4 only", zeroconf.IPv4},
		{"IPv6 only", zeroconf.IPv6},
		{"dual stack", zeroconf.IPv4AndIPv6},
		{"neither", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				err4, err6 := errors.New("IPv4 unavailable"), errors.New("IPv6 unavailable")
				calls := map[zeroconf.IPType]int{}
				entries, err := browse(t.Context(), func(family zeroconf.IPType, out chan<- *zeroconf.ServiceEntry) error {
					calls[family]++
					if family&tc.up == 0 {
						if family == zeroconf.IPv4 {
							return err4
						}
						return err6
					}
					out <- &zeroconf.ServiceEntry{Port: int(family)}
					close(out)
					return nil
				})
				if len(calls) != 2 || calls[zeroconf.IPv4] != 1 || calls[zeroconf.IPv6] != 1 {
					t.Fatalf("expected one independent join per family, got %v", calls)
				}
				if tc.up == 0 {
					if entries != nil || !errors.Is(err, err4) || !errors.Is(err, err6) {
						t.Fatalf("expected both failures and no stream, got %v %v", entries, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				var got zeroconf.IPType
				for entry := range entries {
					got |= zeroconf.IPType(entry.Port)
				}
				if got != tc.up {
					t.Fatalf("received families %d, want %d", got, tc.up)
				}
			})
		})
	}
}

func TestBrowseDrainsBothResolversOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		_, err := browse(ctx, func(_ zeroconf.IPType, out chan<- *zeroconf.ServiceEntry) error {
			go func() {
				defer close(out)
				for range 256 {
					out <- &zeroconf.ServiceEntry{}
				}
			}()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		// Fill both queues. The caller is allowed to stop consuming immediately.
		synctest.Wait()
		cancel()
		// synctest rejects any goroutine left waiting on a send or close.
	})
}
