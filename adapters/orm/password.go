package orm

import (
	"context"

	"go.laravel.com/hash"

	"mosaic/application/ports"
)

type BcryptPasswordHasher struct{}

var _ ports.PasswordHasher = BcryptPasswordHasher{}

func (BcryptPasswordHasher) Make(ctx context.Context, plain string) (string, error) {
	return hash.Make(ctx, plain)
}

func (BcryptPasswordHasher) Check(plain, hashed string) bool {
	return hash.Check(plain, hashed)
}
