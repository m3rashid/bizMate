package utils

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP mirrors Fiber's c.IP(): the proxy header is honored only when the
// direct peer is in TRUSTED_PROXIES, so a client cannot spoof its address.
func ClientIP(r *http.Request) string {
	remote := hostPart(r.RemoteAddr)
	if isTrustedProxy(remote) {
		if ip := firstValidIP(r.Header.Get("X-Forwarded-For")); ip != "" {
			return ip
		}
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

func firstValidIP(header string) string {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if net.ParseIP(part) != nil {
			return part
		}
	}
	return ""
}
