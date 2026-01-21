package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile   string
	projectID string
	output    string
)

var rootCmd = &cobra.Command{
	Use:   "cloudfinops",
	Short: "GCP FinOps CLI - Optimize your cloud costs",
	Long: `CloudFinOps is a powerful CLI tool for Google Cloud Platform cost optimization.

It helps you:
  - Analyze cloud spending across projects and services
  - Detect unused and idle resources
  - Get actionable cost optimization recommendations
  - Monitor budgets and set up alerts
  - Export detailed cost reports

Get started by running 'cloudfinops cost summary' to see your current spending.`,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.cloudfinops.yaml)")
	rootCmd.PersistentFlags().StringVarP(&projectID, "project", "p", "", "GCP project ID")
	rootCmd.PersistentFlags().StringVarP(&output, "output", "o", "table", "output format (table, json, csv)")

	viper.BindPFlag("project", rootCmd.PersistentFlags().Lookup("project"))
	viper.BindPFlag("output", rootCmd.PersistentFlags().Lookup("output"))
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		viper.AddConfigPath(home)
		viper.AddConfigPath(".")
		viper.SetConfigName(".cloudfinops")
		viper.SetConfigType("yaml")
	}

	viper.SetEnvPrefix("CLOUDFINOPS")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}
