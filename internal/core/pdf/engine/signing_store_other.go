//go:build !darwin && !windows

package engine

import "context"

func systemSigningIdentities(context.Context) ([]SigningIdentity, error) {
	return nil, ErrSystemSigningUnavailable
}
