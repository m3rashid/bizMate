package mcp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Capabilities is what the client advertised at initialize. It travels in a
// signed, stateless session token so no server storage is needed.
type Capabilities struct {
	Elicitation bool
}

func encodeCapabilities(capabilities Capabilities) string {
	if capabilities.Elicitation {
		return "e=1"
	}
	return "e=0"
}

func sign(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignSession returns the Mcp-Session-Id value for these capabilities.
func SignSession(secret string, capabilities Capabilities) string {
	payload := encodeCapabilities(capabilities)
	return payload + "." + sign(secret, payload)
}

// ParseSession verifies a session token and returns its capabilities.
func ParseSession(secret, token string) (Capabilities, bool) {
	if secret == "" {
		return Capabilities{}, false
	}
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 || !hmac.Equal([]byte(parts[1]), []byte(sign(secret, parts[0]))) {
		return Capabilities{}, false
	}
	return Capabilities{Elicitation: parts[0] == "e=1"}, true
}
