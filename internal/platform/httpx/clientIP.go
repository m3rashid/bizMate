package httpx

import (
	"bizMate/internal/platform/env"
	"net"
	"net/http"
	"strings"
)

// ClientIP trusts proxy headers only from TRUSTED_PROXIES, reading X-Forwarded-For right-to-left to prevent spoofing.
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
	for _, trusted := range env.Env.TrustedProxies {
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
