package cli

import (
	"github.com/apavanello/guided-project/internal/web"
	"github.com/spf13/cobra"
)

var servePort string
var serveDebug bool

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the web UI",
	Long:  `Starts a local web server with a browser-based interface for the guided flow.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		server := web.NewServer(servePort, Version, serveDebug)
		return server.Start()
	},
}

func init() {
	serveCmd.Flags().StringVarP(&servePort, "port", "p", "8080", "Port for the web server")
	serveCmd.Flags().BoolVar(&serveDebug, "debug", false, "Print debug info to terminal while web UI runs")
	rootCmd.AddCommand(serveCmd)
}
