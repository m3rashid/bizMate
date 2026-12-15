// Package contracts holds the API shapes shared with the web client. Only
// these types are serialized to clients, and their TypeScript mirror is
// generated with tygo (`make gen-types`) - never hand-edited.
package contracts

// PublicConfig is the non-sensitive deployment flags the web app renders.
type PublicConfig struct {
	PasskeysEnabled    bool `json:"passkeysEnabled"`
	GoogleOauthEnabled bool `json:"googleOauthEnabled"`
}
