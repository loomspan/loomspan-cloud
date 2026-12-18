// Package engineguard shares one firewall and policy inventory between node and installer.
package engineguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
)

const Handler = "loomspan-guard"
const Label = "loomspan.node-restriction.kubernetes.io/guard"

type Profile struct {
	Version              int
	Pods, Services       netip.Prefix
	DNS, Ingress         netip.Addr
	Routes, Translations []netip.Prefix
	Nodes                map[string]string
	Private, NFS         netip.AddrPort
	PublicHost           string
	ProbeImage           string
}

var special = strings.Fields("0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 192.0.0.0/24 192.0.2.0/24 192.88.99.0/24 192.168.0.0/16 198.18.0.0/15 198.51.100.0/24 203.0.113.0/24 224.0.0.0/4 240.0.0.0/4 168.63.129.16/32")

func (p Profile) Exclusions() []string {
	r := slices.Clone(special)
	for _, v := range append(append([]netip.Prefix{p.Pods, p.Services}, p.Routes...), p.Translations...) {
		r = append(r, v.String())
	}
	slices.Sort(r)
	return slices.Compact(r)
}
func (p Profile) Covers(v netip.Prefix) bool {
	for _, s := range p.Exclusions() {
		b := netip.MustParsePrefix(s)
		if b.Bits() <= v.Bits() && b.Contains(v.Addr()) {
			return true
		}
	}
	return false
}
func (p Profile) Protected(a netip.Addr) bool { return a.Is4() && p.Covers(netip.PrefixFrom(a, 32)) }
func Read(path string) (Profile, error) {
	var p Profile
	b, e := os.ReadFile(path)
	if e != nil {
		return p, e
	}
	if !uniqueFields(b) {
		return p, errors.New("malformed network profile or duplicate field")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&p); e != nil {
		return p, e
	}
	if d.Decode(new(any)) != io.EOF {
		return p, errors.New("trailing network profile data")
	}
	return p, p.Validate()
}
func (p Profile) Validate() error {
	bad := errors.New("invalid guard v1 inventory, DNS, fixtures or immutable probe image")
	if p.Version != 1 || len(p.Nodes) == 0 || len(p.Routes) == 0 || p.Translations == nil || !p.Services.Contains(p.DNS) || !p.DNS.IsGlobalUnicast() || p.Services.Overlaps(p.Pods) {
		return bad
	}
	for _, v := range append(append([]netip.Prefix{p.Pods, p.Services}, p.Routes...), p.Translations...) {
		if !v.Addr().Is4() || v.Bits() < 1 || v != v.Masked() {
			return bad
		}
	}
	for name, uid := range p.Nodes {
		if name == "" || uid == "" {
			return bad
		}
	}
	if p.Ingress.IsValid() {
		a := p.Ingress
		if !a.Is4() || !a.IsGlobalUnicast() || !p.Protected(a) || p.Pods.Contains(a) || p.Services.Contains(a) {
			return bad
		}
		for _, v := range special {
			if netip.MustParsePrefix(v).Contains(a) {
				return bad
			}
		}
		for _, v := range p.Translations {
			if v.Contains(a) {
				return bad
			}
		}
	}
	for _, a := range []netip.AddrPort{p.Private, p.NFS} {
		if !p.Protected(a.Addr()) || !a.Addr().IsGlobalUnicast() || a.Addr() == p.DNS || a.Addr() == p.Ingress || a.Port() == 0 {
			return bad
		}
	}
	if p.Private.Port() == 2049 || p.NFS.Port() != 2049 || !regexp.MustCompile("^[a-z0-9][a-z0-9.-]+[.][a-z]+$").MatchString(p.PublicHost) || !regexp.MustCompile("^[a-z0-9][a-z0-9._/:-]*@sha256:[a-f0-9]{64}$").MatchString(p.ProbeImage) {
		return bad
	}
	return nil
}

// Reject duplicate keys even when encoding/json would fold their case.
func uniqueFields(data []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var read func() bool
	read = func() bool {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		opener, ok := token.(json.Delim)
		if !ok {
			return true
		}
		keys := map[string]bool{}
		for decoder.More() {
			if opener == '{' {
				key, err := decoder.Token()
				if err != nil {
					return false
				}
				name, ok := key.(string)
				name = strings.ToLower(name)
				if !ok || keys[name] {
					return false
				}
				keys[name] = true
			}
			if !read() {
				return false
			}
		}
		_, err = decoder.Token()
		return err == nil
	}
	if !read() {
		return false
	}
	_, err := decoder.Token()
	return err == io.EOF
}

func Digest(b []byte) string       { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (p Profile) Revision() string { return Digest(p.Rules()) }

// Use 240 bits for the Kubernetes label value. The launcher verifies all 256.
func (p Profile) Selector() string { return p.Revision()[:60] }
