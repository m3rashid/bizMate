// Package contracts holds the API shapes shared with the web client. Only
// these types are serialized to clients, and their TypeScript mirror is
// generated with tygo (`make types`) - never hand-edited.
package contracts

import "github.com/google/uuid"

// PublicConfig is the non-sensitive deployment flags the web app renders.
type PublicConfig struct {
	PasskeysEnabled    bool `json:"passkeysEnabled"`
	GoogleOauthEnabled bool `json:"googleOauthEnabled"`
}

// AssetUpload is one presigned direct upload: where to PUT the bytes, with
// which headers, and the asset id the caller stores afterwards.
type AssetUpload struct {
	AssetID   uuid.UUID         `json:"asset_id"`
	UploadURL string            `json:"upload_url"`
	Headers   map[string]string `json:"headers"`
}
