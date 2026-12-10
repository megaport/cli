// Package clients creates authenticated Megaport API clients for commands.
package clients

import (
	"context"
	"fmt"
	"time"

	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

// loginOptions holds the optional settings for Login.
type loginOptions struct {
	timeout time.Duration
	login   utils.LoginFunc
}

// LoginOption changes how Login creates the context and logs in.
type LoginOption = utils.Option[loginOptions]

// WithTimeout sets the default context timeout. The --timeout flag overrides it when set.
func WithTimeout(d time.Duration) LoginOption {
	return func(o *loginOptions) { o.timeout = d }
}

// WithLoginFunc replaces the login function. Use it in tests that do not use config.SetLoginFunc.
func WithLoginFunc(login utils.LoginFunc) LoginOption {
	return func(o *loginOptions) { o.login = login }
}

// Login creates a context from the command and logs in to the Megaport API.
// By default it uses utils.DefaultRequestTimeout and config.Login.
// It returns the context, cancel function, and authenticated client.
// The caller must defer cancel().
func Login(cmd *cobra.Command, opts ...LoginOption) (context.Context, context.CancelFunc, *megaport.Client, error) {
	o := loginOptions{
		timeout: utils.DefaultRequestTimeout,
		login:   config.Login,
	}
	utils.ApplyOptions(&o, opts...)

	ctx, cancel := utils.ContextFromCmdWithDefault(cmd, o.timeout)
	client, err := o.login(ctx)
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("failed to log in: %w", err)
	}
	return ctx, cancel, client, nil
}
