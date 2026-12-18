//go:build linux

package engineguard

import (
	"bytes"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuardRules(t *testing.T) {
	p, e := Read("../../deploy/k3s/network.example.json")
	if e != nil {
		t.Fatal(e)
	}
	p.Routes = append(p.Routes, netip.MustParsePrefix("8.8.8.0/24"))
	p.Ingress = netip.MustParseAddr("8.8.8.8")
	if e = p.Validate(); e != nil {
		t.Fatal(e)
	}
	rev := p.Revision()
	p.Routes[0], p.Routes[1] = p.Routes[1], p.Routes[0]
	p.PublicHost = "new.example.org"
	if rev != p.Revision() {
		t.Fatal("unstable revision")
	}
	rules := string(p.Rules())
	for _, s := range []string{"policy drop", "!= ipv4 drop", "ct direction reply ct state established accept", "127.0.0.1 tcp dport 8443 accept", "fib daddr type local drop", "2049 drop", "10.43.0.10 meta l4proto { tcp, udp } th dport 53 accept", "8.8.8.8 tcp dport 443 accept"} {
		var ok bool
		_, rules, ok = strings.Cut(rules, s)
		if !ok {
			t.Fatal(s)
		}
	}
	for _, v := range p.Exclusions() {
		if !strings.Contains(rules, "ip daddr "+v+" drop") {
			t.Fatal(v)
		}
	}
	if !strings.HasSuffix(rules, "meta l4proto { tcp, udp } accept\n }\n}\n") {
		t.Fatal("missing public access")
	}
	for _, ip := range []string{"::1", "127.0.0.1", "10.42.0.1", "169.254.169.254", "168.63.129.16", "1.1.1.1"} {
		q := p
		q.Ingress = netip.MustParseAddr(ip)
		if q.Validate() == nil {
			t.Fatal(ip)
		}
	}
	p.Translations = []netip.Prefix{p.Routes[0]}
	if p.Revision() == rev {
		p.Translations = append(p.Translations, netip.MustParsePrefix("1.1.1.1/32"))
	}
	if p.Revision() == rev || p.Validate() == nil {
		t.Fatal("translation conflict")
	}
}
func TestGuardInventoryAndCheck(t *testing.T) {
	p, err := Read("../../deploy/k3s/network.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if inventory(p, []byte(`[{"dst":"default"},{"dst":"192.168.1.2"}]`)) != nil || inventory(p, []byte(`[{"dst":"8.8.8.8"}]`)) == nil {
		t.Fatal("route inventory")
	}
	if uniqueFields([]byte(`{"type":"a","Type":"b"}`)) {
		t.Fatal("duplicate field")
	}
	calls := 0
	run := func(data []byte, args ...string) ([]byte, error) {
		calls++
		if args[0] == ip && args[1] == "-j" {
			return []byte(`[{"ifname":"lo","ifalias":"` + p.Revision() + `"},{"ifname":"eth0","addr_info":[{"local":"10.42.0.5","prefixlen":24}]}]`), nil
		}
		if args[0] == nft && args[1] == "list" {
			return []byte("hook output policy drop"), nil
		}
		t.Fatal("CHECK mutated namespace")
		return nil, nil
	}
	addr := netip.MustParsePrefix("10.42.0.5/24")
	if err = install("CHECK", addr, p.Rules(), run); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	if install("CHECK", addr, []byte("stale"), run) == nil || install("CHECK", netip.MustParsePrefix("10.42.0.7/24"), p.Rules(), run) == nil {
		t.Fatal("accepted stale guard")
	}
}

func TestGuardSetup(t *testing.T) {
	id := strings.Repeat("a", 64)
	path := "/run/netns/cni-abcd"
	args := "K8S_POD_NAME=test;K8S_POD_INFRA_CONTAINER_ID=" + id + ";K8S_POD_NAMESPACE=loomspan-engine"
	cfg := config{Type: Handler, CNIVersion: "1.0.0", PrevResult: []byte(`{"interfaces":[{"name":"eth0","sandbox":"/run/netns/cni-abcd"}],"ips":[{"address":"10.42.0.5/24","interface":0}]}`)}
	for _, bad := range []string{args + ";K8S_POD_NAMESPACE=evil", args + "-evil", args + ";", strings.Replace(args, id, "other", 1)} {
		if _, e := sandbox(cfg, bad, id, path, "eth0"); e == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"/proc/self/ns/net", path + "a", path + "/.."} {
		if _, e := sandbox(cfg, args, id, bad, "eth0"); e == nil {
			t.Fatal(bad)
		}
	}
	addr, e := sandbox(cfg, args, id, path, "eth0")
	if e != nil {
		t.Fatal(e)
	}
	for fail := 0; fail <= 4; fail++ {
		calls := 0
		e = install("ADD", addr, []byte("test"), func(data []byte, argv ...string) ([]byte, error) {
			calls++
			if calls == fail {
				return nil, errors.New("fixture")
			}
			switch calls {
			case 1:
				return []byte(`[{"ifname":"lo"},{"ifname":"eth0","addr_info":[{"local":"10.42.0.5","prefixlen":24}]}]`), nil
			case 2:
				if string(data) != "test" || argv[0] != nft {
					t.Fatal(argv)
				}
			case 3:
				return []byte("hook output policy drop"), nil
			case 4:
				if argv[len(argv)-1] != Digest([]byte("test")) {
					t.Fatal(argv)
				}
			}
			return nil, nil
		})
		if fail > 0 && (e == nil || calls != fail) || fail == 0 && (e != nil || calls != 4) {
			t.Fatal(fail, calls, e)
		}
	}
	if CNI("DEL") != nil || CNI("DEL") != nil {
		t.Fatal("DEL")
	}
	original := []byte(`{{ template "base" . }}
# keep me`)
	first, e := extend(original, true)
	second, e2 := extend(first, true)
	if e != nil || e2 != nil || !bytes.Equal(first, second) || !bytes.HasPrefix(first, original) {
		t.Fatal("template retry")
	}
	if _, e = extend(append(first, 'x'), true); e == nil {
		t.Fatal("foreign edit")
	}
	out := filepath.Join(t.TempDir(), "test")
	for _, data := range [][]byte{original, first} {
		if e = atomicWrite(out, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e = os.Symlink(out, out+".link"); e != nil || trusted(out+".link", false) == nil {
		t.Fatal("link")
	}
	if _, e = chain([]byte(`{"cniVersion":"1.0.0","plugins":[{"type":"flannel"}]}`), id); e != nil {
		t.Fatal(e)
	}
}
