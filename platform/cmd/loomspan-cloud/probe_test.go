package main

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
)

func TestGuardProbe(t *testing.T) {
	for _, ip := range []string{"10.1.2.3", "100.64.0.1", "8.8.8.8", "::1", "1.1.1.1"} {
		if publicProbeAddress(net.ParseIP(ip), "100.64.0.0/10,8.8.8.8/32") != (ip == "1.1.1.1") {
			t.Fatal(ip)
		}
	}
	for _, e := range []error{nil, syscall.EPERM, context.DeadlineExceeded, errors.New("connection refused")} {
		if probeExpected(false, e) != (e == nil) || probeExpected(true, e) != (e == syscall.EPERM || e == context.DeadlineExceeded) {
			t.Fatal(e)
		}
	}
}
