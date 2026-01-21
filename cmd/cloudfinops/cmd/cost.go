package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/cloudfinops/cloudfinops/pkg/gcp"
	"github.com/cloudfinops/cloudfinops/pkg/reporter"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	days      int
	groupBy   string
	threshold float64
)

var costCmd = &cobra.Command{
	Use:   "cost",
	Short: "Analyze GCP costs",
	Long:  `Commands for analyzing and reporting on GCP cloud costs.`,
}

var costSummaryCmd = &cobra.Command{
	Use:   "summary",
	Short: "Get cost summary for your GCP projects",
	Long: `Display a summary of costs across your GCP projects.

This includes total spend, top services, and cost trends.`,
	RunE: runCostSummary,
}

var costBreakdownCmd = &cobra.Command{
	Use:   "breakdown",
	Short: "Get detailed cost breakdown",
	Long: `Get a detailed breakdown of costs by service, SKU, or label.

Use --group-by to specify the grouping dimension:
  - service: Group by GCP service (default)
  - sku: Group by SKU
  - label: Group by resource labels
  - region: Group by region`,
	RunE: runCostBreakdown,
}

var costTrendCmd = &cobra.Command{
	Use:   "trend",
	Short: "Show cost trends over time",
	Long:  `Display cost trends over the specified time period to identify spending patterns.`,
	RunE:  runCostTrend,
}

var costAnomalyCmd = &cobra.Command{
	Use:   "anomaly",
	Short: "Detect cost anomalies",
	Long: `Detect unusual spending patterns that may indicate misconfigurations or unexpected usage.

Uses statistical analysis to identify costs that deviate significantly from normal patterns.`,
	RunE: runCostAnomaly,
}

func init() {
	rootCmd.AddCommand(costCmd)
	costCmd.AddCommand(costSummaryCmd)
	costCmd.AddCommand(costBreakdownCmd)
	costCmd.AddCommand(costTrendCmd)
	costCmd.AddCommand(costAnomalyCmd)

	costCmd.PersistentFlags().IntVarP(&days, "days", "d", 30, "number of days to analyze")
	costBreakdownCmd.Flags().StringVarP(&groupBy, "group-by", "g", "service", "group by dimension (service, sku, label, region)")
	costAnomalyCmd.Flags().Float64VarP(&threshold, "threshold", "t", 2.0, "standard deviation threshold for anomaly detection")
}

func runCostSummary(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required. Use --project flag or set CLOUDFINOPS_PROJECT env var")
	}

	client, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer client.Close()

	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -days)

	fmt.Fprintf(os.Stderr, "Fetching cost data for %s (%d days)...\n", project, days)

	summary, err := client.GetCostSummary(ctx, startDate, endDate)
	if err != nil {
		return fmt.Errorf("failed to get cost summary: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderCostSummary(summary)
}

func runCostBreakdown(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required. Use --project flag or set CLOUDFINOPS_PROJECT env var")
	}

	client, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer client.Close()

	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -days)

	fmt.Fprintf(os.Stderr, "Fetching cost breakdown for %s (grouped by %s)...\n", project, groupBy)

	breakdown, err := client.GetCostBreakdown(ctx, startDate, endDate, groupBy)
	if err != nil {
		return fmt.Errorf("failed to get cost breakdown: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderCostBreakdown(breakdown, groupBy)
}

func runCostTrend(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required. Use --project flag or set CLOUDFINOPS_PROJECT env var")
	}

	client, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer client.Close()

	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -days)

	fmt.Fprintf(os.Stderr, "Analyzing cost trends for %s...\n", project)

	trend, err := client.GetCostTrend(ctx, startDate, endDate)
	if err != nil {
		return fmt.Errorf("failed to get cost trend: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderCostTrend(trend)
}

func runCostAnomaly(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required. Use --project flag or set CLOUDFINOPS_PROJECT env var")
	}

	client, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer client.Close()

	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -days)

	fmt.Fprintf(os.Stderr, "Detecting cost anomalies for %s (threshold: %.1f std dev)...\n", project, threshold)

	anomalies, err := client.DetectAnomalies(ctx, startDate, endDate, threshold)
	if err != nil {
		return fmt.Errorf("failed to detect anomalies: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderAnomalies(anomalies)
}
