//go:build linux

package main

import (
	"context"
	"errors"
	"net"
)

// Guard official cloud endpoints against private, loopback, link-local,
// multicast or otherwise unexpected resolver results. Offline TLS mocks
// bypass newLiveStore, so they remain reproducible without real DNS.
func publicEndpointAddresses(addrs []net.IPAddr) error {
	if len(addrs) == 0 {
		return errors.New("cloud endpoint has no resolved addresses")
	}
	for _, a := range addrs {
		ip := a.IP
		if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
			ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return errors.New("cloud endpoint resolves to a private or non-routable address")
		}
	}
	return nil
}
func validateCloudDNS(ctx context.Context) error {
	for _, host := range []string{"apigw.sberdisk.ru", "upload.sberdisk.ru"} {
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return errors.New("cloud endpoint DNS resolution unavailable")
		}
		if err := publicEndpointAddresses(addrs); err != nil {
			return err
		}
	}
	return nil
}
