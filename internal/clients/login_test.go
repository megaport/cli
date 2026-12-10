package clients

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newLoginTestCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().Duration("timeout", 0, "timeout")
	return cmd
}

func TestLogin_Success(t *testing.T) {
	mockClient := &megaport.Client{}
	login := func(ctx context.Context) (*megaport.Client, error) {
		return mockClient, nil
	}

	ctx, cancel, client, err := Login(newLoginTestCmd(), WithLoginFunc(login))
	require.NoError(t, err)
	defer cancel()

	assert.NotNil(t, ctx)
	assert.NotNil(t, cancel)
	assert.Equal(t, mockClient, client)
}

func TestLogin_LoginError(t *testing.T) {
	authErr := errors.New("auth failed")
	var capturedCtx context.Context
	login := func(ctx context.Context) (*megaport.Client, error) {
		capturedCtx = ctx
		return nil, authErr
	}

	ctx, cancel, client, err := Login(newLoginTestCmd(), WithLoginFunc(login))

	require.Error(t, err)
	assert.ErrorIs(t, err, authErr)
	assert.Contains(t, err.Error(), "failed to log in")
	assert.ErrorIs(t, capturedCtx.Err(), context.Canceled)
	assert.Nil(t, ctx)
	assert.Nil(t, cancel)
	assert.Nil(t, client)
}

func TestLogin_Timeout(t *testing.T) {
	tests := []struct {
		name string
		flag string // value for --timeout; empty means the flag is not set
		opts []LoginOption
		want time.Duration
	}{
		{name: "default timeout", want: utils.DefaultRequestTimeout},
		{name: "custom timeout", opts: []LoginOption{WithTimeout(5 * time.Second)}, want: 5 * time.Second},
		{name: "flag overrides default timeout", flag: "2m", want: 2 * time.Minute},
		{name: "flag overrides custom timeout", flag: "2m", opts: []LoginOption{WithTimeout(5 * time.Second)}, want: 2 * time.Minute},
		{name: "zero flag uses custom timeout", flag: "0s", opts: []LoginOption{WithTimeout(5 * time.Second)}, want: 5 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedCtx context.Context
			login := func(ctx context.Context) (*megaport.Client, error) {
				capturedCtx = ctx
				return &megaport.Client{}, nil
			}

			cmd := newLoginTestCmd()
			if tt.flag != "" {
				require.NoError(t, cmd.Flags().Set("timeout", tt.flag))
			}

			opts := append([]LoginOption{WithLoginFunc(login)}, tt.opts...)
			_, cancel, _, err := Login(cmd, opts...)
			require.NoError(t, err)
			defer cancel()

			deadline, ok := capturedCtx.Deadline()
			require.True(t, ok)
			assert.WithinDuration(t, time.Now().Add(tt.want), deadline, time.Second)
		})
	}
}

func TestLogin_DefaultsToConfigLogin(t *testing.T) {
	mockClient := &megaport.Client{}
	original := config.GetLoginFunc()
	defer config.SetLoginFunc(original)
	config.SetLoginFunc(func(ctx context.Context) (*megaport.Client, error) {
		return mockClient, nil
	})

	_, cancel, client, err := Login(newLoginTestCmd())
	require.NoError(t, err)
	defer cancel()

	assert.Equal(t, mockClient, client)
}
