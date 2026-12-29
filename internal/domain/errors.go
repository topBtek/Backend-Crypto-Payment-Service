package domain

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrInvalidInput      = errors.New("invalid input")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrMerchantSuspended = errors.New("merchant is suspended")
	ErrUnsupportedAsset  = errors.New("unsupported asset/network")
	ErrPaymentExpired    = errors.New("payment expired")
	ErrPaymentImmutable  = errors.New("payment can no longer be modified")
	ErrInsufficientAmt   = errors.New("received amount below invoice")
)
