package utils

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP mirrors Fiber's c.IP(): the proxy header is honored only when the
// direct peer is in TRUSTED_PROXIES, so a client cannot spoof its address.
// X-Forwarded-For is read right-to-left: each proxy appends the address it saw,
// so the leftmost entry is whatever the client claimed and only the first
// untrusted address walking backwards is real.
func ClientIP(r *http.Request) string {
	remote := hostPart(r.RemoteAddr)
	if !isTrustedProxy(remote) {
		return remote
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		if net.ParseIP(ip) == nil || isTrustedProxy(ip) {
			continue
		}
		return ip
	}
	return remote
}

func hostPart(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}

func isTrustedProxy(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, trusted := range Env.TrustedProxies {
		if _, cidr, err := net.ParseCIDR(trusted); err == nil {
			if cidr.Contains(parsed) {
				return true
			}
			continue
		}
		if trustedIP := net.ParseIP(trusted); trustedIP != nil && trustedIP.Equal(parsed) {
			return true
		}
	}
	return false
}


