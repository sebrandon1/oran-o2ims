/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

package cmd

import (
	"log/slog"
	"os"

	"github.com/spf13/cobra"
)

// performanceServe is a placeholder. The CLI/API track replaces it with the
// real serve command once the OpenAPI bindings, repository interfaces and
// config loader exist; the catalog/scope/Thanos internals it will call are
// already in internal/.
var performanceServe = &cobra.Command{
	Use:   "serve",
	Short: "Start performance server",
	Run: func(_ *cobra.Command, _ []string) {
		slog.Error("performance server is not implemented yet",
			slog.String("next", "wire api, persistence, catalog/scope/thanos and delivery per internal/service/performance/README.md"))
		os.Exit(1)
	},
}

func init() {
	PerformanceRootCmd.AddCommand(performanceServe)
}
