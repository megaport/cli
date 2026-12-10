package utils

import (
	"context"

	megaport "github.com/megaport/megaportgo"
)

// LoginFunc is the function signature for authenticating with the Megaport API.
type LoginFunc func(ctx context.Context) (*megaport.Client, error)
