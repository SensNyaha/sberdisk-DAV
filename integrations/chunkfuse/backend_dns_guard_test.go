//go:build linux

package main

import (
	"net"
	"testing"
)

func TestV98RejectsPrivateOrLoopbackCloudDNS(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "172.16.0.1",
		"::1", "fe80::1", "fd00::5", "0.0.0.0", "169.254.5.1"} {
		ip := net.ParseIP(s)
		if err := publicEndpointAddresses([]net.IPAddr{{IP: ip}}); err == nil {
			t.Fatalf("unsafe DNS endpoint %s accepted", s)
		}
	}
	for _, s := range []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if err := publicEndpointAddresses([]net.IPAddr{{IP: net.ParseIP(s)}}); err != nil {
			t.Fatalf("public test address %s rejected: %v", s, err)
		}
	}
	if err := publicEndpointAddresses(nil); err == nil {
		t.Fatal("empty resolver answer accepted")
	}
	if err := publicEndpointAddresses([]net.IPAddr{{IP: net.ParseIP("1.1.1.1")}, {IP: net.ParseIP("127.0.0.1")}}); err == nil {
		t.Fatal("mixed public and loopback DNS accepted")
	}
}
