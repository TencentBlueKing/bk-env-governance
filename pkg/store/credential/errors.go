package credential

import "errors"

var (
	// ErrCredentialTypeNotFound is returned when a credential type record does not exist.
	ErrCredentialTypeNotFound = errors.New("credential type not found")
	// ErrCredentialTypeImmutableField is returned when code or provider is changed on a credential type definition.
	ErrCredentialTypeImmutableField = errors.New("credential_types.code and credential_types.provider cannot be updated")

	// ErrCredentialNotFound is returned when a credential record does not exist.
	ErrCredentialNotFound = errors.New("credential not found")
	// ErrCredentialImmutableField is returned when type or provider is changed on a credential record.
	ErrCredentialImmutableField = errors.New("credentials.type and credentials.provider cannot be updated")
)
