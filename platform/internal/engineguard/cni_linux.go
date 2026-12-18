package engineguard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

const (
	ip    = "/usr/bin/ip"
	nft   = "/usr/sbin/nft"
	enter = "/usr/bin/nsenter"
)

type config struct {
	Type, CNIVersion, Revision string
	PrevResult                 json.RawMessage
}

func sandbox(c config, args, id, path, iface string) (netip.Prefix, error) {
	bad := errors.New("invalid guarded sandbox")
	var prev struct {
		Interfaces []struct{ Name, Sandbox string }
		IPs        []struct {
			Address   netip.Prefix
			Interface *int
		}
	}
	vals := map[string]string{}
	for _, a := range strings.Split(args, ";") {
		k, v, ok := strings.Cut(a, "=")
		if !ok || k == "" || v == "" || vals[k] != "" || strings.Contains(v, "=") {
			return netip.Prefix{}, bad
		}
		vals[k] = v
	}
	if c.Type != Handler || c.CNIVersion != "1.0.0" || iface != "eth0" || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) || vals["K8S_POD_INFRA_CONTAINER_ID"] != id || vals["K8S_POD_NAMESPACE"] != "loomspan-engine" || vals["K8S_POD_NAME"] == "" || !regexp.MustCompile("^/(var/)?run/netns/cni-[a-f0-9-]+$").MatchString(path) || json.Unmarshal(c.PrevResult, &prev) != nil || len(prev.IPs) != 1 {
		return netip.Prefix{}, bad
	}
	addr := prev.IPs[0]
	i := addr.Interface
	if i == nil || *i < 0 || *i >= len(prev.Interfaces) || prev.Interfaces[*i].Name != iface || prev.Interfaces[*i].Sandbox != path || !addr.Address.Addr().Is4() {
		return netip.Prefix{}, bad
	}
	return addr.Address, nil
}

type runner func([]byte, ...string) ([]byte, error)

func install(cmd string, addr netip.Prefix, rules []byte, run runner) error {
	data, e := run(nil, ip, "-j", "-d", "addr", "show")
	var devices []struct {
		Ifname, Ifalias string
		Addr_info       []struct {
			Local     string
			Prefixlen int
		}
	}
	if e != nil || json.Unmarshal(data, &devices) != nil || len(devices) != 2 {
		return errors.New("unexpected sandbox devices")
	}
	if devices[0].Ifname != "lo" {
		devices[0], devices[1] = devices[1], devices[0]
	}
	found := false
	for _, a := range devices[1].Addr_info {
		if a.Local == addr.Addr().String() && a.Prefixlen == addr.Bits() {
			found = true
		}
	}
	if !found || devices[0].Ifname != "lo" || devices[1].Ifname != "eth0" {
		return errors.New("sandbox address mismatch")
	}
	marker := Digest(rules)
	if cmd == "ADD" {
		if devices[0].Ifalias != "" {
			return errors.New("loopback marker already exists")
		}
		if _, e = run(rules, nft, "-f", "-"); e != nil {
			return e
		}
	} else if devices[0].Ifalias != marker {
		return errors.New("missing guard marker")
	}
	chain, e := run(nil, nft, "list", "chain", "inet", "loomspan", "egress")
	if e != nil || !bytes.Contains(chain, []byte("hook output")) || !bytes.Contains(chain, []byte("policy drop")) {
		return errors.New("guard chain verification failed")
	}
	if cmd == "ADD" {
		_, e = run(nil, ip, "link", "set", "dev", "lo", "alias", marker)
	}
	return e
}
func CNI(cmd string) error {
	switch cmd {
	case "VERSION":
		fmt.Println(`{"cniVersion":"1.0.0","supportedVersions":["1.0.0"]}`)
		return nil
	case "DEL":
		return nil
	case "ADD", "CHECK":
	default:
		return errors.New("unsupported CNI command")
	}
	var c config
	raw, e := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if e != nil || !uniqueFields(raw) || json.Unmarshal(raw, &c) != nil {
		return errors.New("invalid CNI configuration")
	}
	path := os.Getenv("CNI_NETNS")
	addr, e := sandbox(c, os.Getenv("CNI_ARGS"), os.Getenv("CNI_CONTAINERID"), path, os.Getenv("CNI_IFNAME"))
	if e != nil {
		return e
	}
	path = strings.TrimPrefix(path, "/var")
	if e = trusted(path, false); e != nil {
		return e
	}
	ns, e := os.Open(path)
	if e != nil {
		return e
	}
	defer ns.Close()
	info, e := ns.Stat()
	if e != nil {
		return e
	}
	host, e := os.Stat("/proc/self/ns/net")
	kind, kerr := unix.IoctlRetInt(int(ns.Fd()), unix.NS_GET_NSTYPE)
	if e != nil || os.SameFile(info, host) || kerr != nil || kind != unix.CLONE_NEWNET {
		return errors.New("not a sandbox network namespace")
	}
	for _, f := range []string{rulePath, enter, nft, ip} {
		if e = trusted(f, false); e != nil {
			return e
		}
	}
	rules, e := os.ReadFile(rulePath)
	if e != nil || Digest(rules) != c.Revision {
		return errors.New("guard revision mismatch")
	}
	run := func(input []byte, args ...string) ([]byte, error) {
		proc := exec.Command(enter, append([]string{"--net=/proc/self/fd/3", "--"}, args...)...)
		proc.ExtraFiles = []*os.File{ns}
		proc.Env = []string{"PATH=/usr/sbin:/usr/bin"}
		proc.Stdin = bytes.NewReader(input)
		return proc.Output()
	}
	if e = install(cmd, addr, rules, run); e != nil {
		return e
	}
	if cmd == "ADD" {
		_, e = os.Stdout.Write(c.PrevResult)
	}
	return e
}
