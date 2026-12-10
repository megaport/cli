package dci

import (
	"github.com/megaport/megaport-cli/internal/base/registry"
	"github.com/spf13/cobra"
)

var _ registry.Module = (*Module)(nil)

type Module struct{}

func (m *Module) Name() string {
	return "dci"
}

func (m *Module) RegisterCommands(rootCmd *cobra.Command) {
	AddCommandsTo(rootCmd)
}

func NewModule() *Module {
	return &Module{}
}
