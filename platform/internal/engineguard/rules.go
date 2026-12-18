package engineguard

import (
	"fmt"
	"strings"
)

func (p Profile) Rules() []byte {
	var b strings.Builder
	b.WriteString(`# loomspan guard v1
table inet loomspan {
 chain egress {
  type filter hook output priority filter; policy drop;
  meta nfproto != ipv4 drop
  ct direction reply ct state established accept
  oifname "lo" ip daddr 127.0.0.1 tcp dport 8443 accept
  fib daddr type local drop
  meta l4proto { tcp, udp } th dport 2049 drop
`)
	fmt.Fprintf(&b, "  ip daddr %s meta l4proto { tcp, udp } th dport 53 accept\n", p.DNS)
	if p.Ingress.IsValid() {
		fmt.Fprintf(&b, "  ip daddr %s tcp dport 443 accept\n", p.Ingress)
	}
	for _, s := range p.Exclusions() {
		fmt.Fprintf(&b, "  ip daddr %s drop\n", s)
	}
	b.WriteString("  meta l4proto { tcp, udp } accept\n }\n}\n")
	return []byte(b.String())
}
