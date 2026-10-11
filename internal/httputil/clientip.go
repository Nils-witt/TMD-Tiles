package httputil

import (
	"net"
	"net/http"
	"slices"
	"strings"
)

// ClientIP returns the request's client IP. The forwarding headers are only
// believed when the connection itself comes from one of trustedProxies:
// anyone can send X-Forwarded-For, so trusting it from an arbitrary peer
// would let that peer claim any address, e.g. one inside an IP allowlist.
//
// For a request from a trusted proxy, X-Forwarded-For is walked right to
// left, since each proxy appends the address it received the request from.
// The first entry that isn't itself a trusted proxy is the client; anything
// left of it was supplied by that client and can't be trusted. X-Real-IP is
// used when there is no X-Forwarded-For. An empty trustedProxies trusts no
// one, so ClientIP is then always the connection's remote address.
//
// It returns nil if the deciding address doesn't parse, which callers using
// it for an allowlist must treat as not allowed.
func ClientIP(r *http.Request, trustedProxies []*net.IPNet) net.IP {
	remote := remoteIP(r)
	if remote == nil || !ipInAnySubnet(remote, trustedProxies) {
		return remote
	}

	hops := forwardedHops(r.Header.Values("X-Forwarded-For"))
	if len(hops) == 0 {
		if realIP := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); realIP != nil {
			return realIP
		}

		return remote
	}

	for _, hop := range slices.Backward(hops) {
		ip := net.ParseIP(hop)
		if ip == nil {
			// A trusted proxy wouldn't append garbage, so this entry and
			// everything left of it came from the client: fail closed.
			return nil
		}

		if !ipInAnySubnet(ip, trustedProxies) {
			return ip
		}
	}

	// Every hop is a trusted proxy, so the left-most one is the client (e.g.
	// a request made from the proxy host itself).
	return net.ParseIP(hops[0])
}

// remoteIP returns the IP of the request's underlying connection.
func remoteIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return net.ParseIP(r.RemoteAddr)
	}

	return net.ParseIP(host)
}

// forwardedHops flattens one or more X-Forwarded-For header values into
// their comma-separated entries, in order, with whitespace trimmed and blank
// entries dropped. A proxy may add its own header line rather than append to
// an existing one, so every line counts.
func forwardedHops(values []string) []string {
	var hops []string

	for _, value := range values {
		for entry := range strings.SplitSeq(value, ",") {
			if entry = strings.TrimSpace(entry); entry != "" {
				hops = append(hops, entry)
			}
		}
	}

	return hops
}

// ipInAnySubnet reports whether ip falls within one of subnets. Unlike
// IPInSubnets, an empty list matches nothing.
func ipInAnySubnet(ip net.IP, subnets []*net.IPNet) bool {
	for _, subnet := range subnets {
		if subnet.Contains(ip) {
			return true
		}
	}

	return false
}

// IPInSubnets reports whether ip falls within one of subnets. An empty
// subnets list means unrestricted and always reports true; a nil ip never
// matches a non-empty list.
func IPInSubnets(ip net.IP, subnets []*net.IPNet) bool {
	if len(subnets) == 0 {
		return true
	}

	if ip == nil {
		return false
	}

	return ipInAnySubnet(ip, subnets)
}
