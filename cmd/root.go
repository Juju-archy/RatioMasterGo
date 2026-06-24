package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "ratiomasterplus",
	Short: "BitTorrent tracker announce tool for ratio testing (C411 defense research)",
	Long: `RatioMasterPlus sends fake BitTorrent tracker announces to test
tracker-side detection of artificial ratio inflation.

For authorized security research and tracker defense testing only.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(loopCmd)
}
