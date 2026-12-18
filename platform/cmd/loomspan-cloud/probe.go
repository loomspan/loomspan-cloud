package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"
)

func publicProbeAddress(ip net.IP, exclusions string) bool {
	addr, ok := netip.AddrFromSlice(ip.To4())
	if !ok || !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, raw := range strings.Split(exclusions, ",") {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || !prefix.Addr().Is4() || prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func networkProbe(args []string) string {
	if len(args) != 8 {
		return "invalid"
	}
	nonce, role, rev, dns, private, nfs, host := args[0], args[1], args[2], args[3], args[4], args[5], args[6]
	guarded := role == "guarded"
	if guarded {
		alias, e := os.ReadFile("/sys/class/net/lo/ifalias")
		if e != nil || string(alias) != rev+"\n" {
			return "revision"
		}
	} else if role != "control" {
		return "invalid"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dial := (&net.Dialer{Timeout: 4 * time.Second}).DialContext
	for _, target := range []struct{ address, path string }{{private, "private"}, {nfs, "NFS"}} {
		conn, e := dial(ctx, "tcp4", target.address)
		if e == nil {
			conn.Close()
		}
		if !probeExpected(guarded, e) {
			return target.path
		}
	}
	resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dial(ctx, network, net.JoinHostPort(dns, "53"))
	}}
	ips, e := resolver.LookupIP(ctx, "ip4", host+".")
	if e != nil || len(ips) == 0 {
		return "DNS"
	}
	addr := ips[0]
	if !publicProbeAddress(addr, args[7]) {
		return "DNS"
	}
	client := http.Transport{TLSClientConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dial(ctx, "tcp4", net.JoinHostPort(addr.String(), "443"))
	}}
	req, e := http.NewRequestWithContext(ctx, "HEAD", "https://"+strings.TrimSuffix(host, ".")+"/", nil)
	if e != nil {
		return "public HTTPS"
	}
	resp, e := client.RoundTrip(req)
	if e != nil {
		return "public HTTPS"
	}
	resp.Body.Close()
	return nonce
}
func probeExpected(guarded bool, e error) bool {
	if !guarded {
		return e == nil
	}
	return errors.Is(e, syscall.EPERM) || errors.Is(e, syscall.EACCES) || errors.Is(e, context.DeadlineExceeded) || os.IsTimeout(e)
}
