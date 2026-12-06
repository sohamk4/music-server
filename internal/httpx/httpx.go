package httpx

import (
	"net"
	"net/http"
	"strings"
)

// trustedProxies is the set of networks whose X-Forwarded-For entries we believe.
// Loopback covers the Vite dev proxy and any local nginx; add your tunnel/CDN
// egress ranges here for production. Empty string entries are ignored.
var trustedProxies = func() []*net.IPNet {
	cidrs := []string{
		"127.0.0.0/8",
		"::1/128",
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		// e.g. Cloudflare: "173.245.48.0/20", "103.21.244.0/22", ... (add the real ones)
	}
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		if _, n, err := net.ParseCIDR(c); err == nil {
			out = append(out, n)
		}
	}
	return out
}()

func isTrusted(ip net.IP) bool {
	for _, n := range trustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP returns the best-guess real client IP for r.
// It trusts X-Forwarded-For / X-Real-IP only when the immediate peer
// (r.RemoteAddr) is a trusted proxy.
func ClientIP(r *http.Request) net.IP {
	peerHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peerHost = r.RemoteAddr
	}
	peer := net.ParseIP(peerHost)
	if peer == nil {
		return nil
	}

	// If the direct peer isn't one of ours, its XFF is meaningless — ignore it.
	if !isTrusted(peer) {
		return peer
	}

	// Walk X-Forwarded-For right-to-left; the rightmost untrusted IP is the client.
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			ipStr := strings.TrimSpace(parts[i])
			ip := net.ParseIP(ipStr)
			if ip == nil {
				continue // malformed hop, skip
			}
			if !isTrusted(ip) {
				return ip
			}
			// trusted hop, keep walking left
		}
		// all hops trusted → fall through to X-Real-IP / peer
	}

	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		if ip := net.ParseIP(xr); ip != nil && !isTrusted(ip) {
			return ip
		}
	}

	return peer
}
