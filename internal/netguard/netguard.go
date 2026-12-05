// Package netguard keeps requests to addresses someone else supplied off the
// home network.
package netguard

import (
	"bytes"
	"net"
	"net/netip"
)

// notPublic lists address ranges that are not ordinary internet hosts but
// that net.IP's own checks let through: carrier-grade NAT (also used by
// overlay networks), benchmarking and protocol-assignment blocks, reserved
// space and broadcast.
var notPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/128", "::1/128", "100::/64", "2001:db8::/32",
		// Local-use NAT64 and Teredo carry another address inside.
		"64:ff9b:1::/48", "2001::/32",
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

// PublicIP reports whether ip is an ordinary address on the public internet.
// IPv6 forms that carry an IPv4 address (mapped, compatible, NAT64, 6to4) are
// judged by the address inside them.
func PublicIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if addr.Is6() {
		b := addr.As16()
		var inner []byte
		switch {
		case bytes.Equal(b[:12], make([]byte, 12)): // ::a.b.c.d
			inner = b[12:]
		case bytes.Equal(b[:12], []byte{0, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0}): // 64:ff9b::/96
			inner = b[12:]
		case b[0] == 0x20 && b[1] == 0x02: // 2002::/16
			inner = b[2:6]
		}
		if inner != nil {
			v4, _ := netip.AddrFromSlice(inner)
			return PublicIP(v4.AsSlice())
		}
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() || addr.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}
