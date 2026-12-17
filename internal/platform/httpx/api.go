package httpx

import (
	"bizMate/internal/data/contracts"
)

const (
	_required string = "required"
	_min      string = "min"
	_max      string = "max"
	_email    string = "email"
	_phone    string = "phone"
)

// SendResponse wraps a payload in the standard success envelope.
func SendResponse[T any](data T, msg string) contracts.ApiResponse[T] {
	return contracts.ApiResponse[T]{
		Success: true,
		Message: msg,
		Data:    data,
	}
}
