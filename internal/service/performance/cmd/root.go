/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// performanceServerCmd is the subcommand name. It is local for now so this
// scaffold does not touch internal/constants; the packaging track moves it
// there when the command is registered in main.go.
const performanceServerCmd = "performance-server"

// PerformanceRootCmd is the root command for the performance server.
var PerformanceRootCmd = &cobra.Command{
	Use:   performanceServerCmd,
	Short: "All things needed for performance server",
	Run: func(_ *cobra.Command, _ []string) {
		fmt.Println("Nothing to do. Use sub-commands instead.")
	},
}

// GetPerformanceRootCmd returns the performance server root command.
func GetPerformanceRootCmd() *cobra.Command {
	return PerformanceRootCmd
}
