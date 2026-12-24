package httputil

import (
	"net"
	"net/http"
	"slices"
	"strings"
)

// ClientIP returns the request's client IP. Forwarding headers are only
// believed from trustedProxies, since anyone can send X-Forwarded-For.
// X-Forwarded-For is walked right to left, as each proxy appends its peer, and
// the first entry that isn't a trusted proxy is the client; X-Real-IP is used
// when it's absent.
//
// It returns nil if the deciding address doesn't parse, which an allowlist must
// treat as not allowed.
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

// PeerInSubnets reports whether r's direct peer is in subnets, whatever its
// forwarding headers say. An empty list matches nothing.
func PeerInSubnets(r *http.Request, subnets []*net.IPNet) bool {
	return ipInAnySubnet(remoteIP(r), subnets)
}

func remoteIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return net.ParseIP(r.RemoteAddr)
	}

	return net.ParseIP(host)
}

// A proxy may add its own header line instead of appending to an existing one,
// so every line counts.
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

// Unlike IPInSubnets, an empty list matches nothing.
func ipInAnySubnet(ip net.IP, subnets []*net.IPNet) bool {
	for _, subnet := range subnets {
		if subnet.Contains(ip) {
			return true
		}
	}

	return false
}

// IPInSubnets treats an empty subnets list as unrestricted. A nil ip never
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
