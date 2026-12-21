package passkeys

import "errors"

var ErrInvalidCeremony = errors.New("invalid or expired passkey ceremony")
