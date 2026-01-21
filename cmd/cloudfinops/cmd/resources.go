package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/cloudfinops/cloudfinops/pkg/analyzer"
	"github.com/cloudfinops/cloudfinops/pkg/gcp"
	"github.com/cloudfinops/cloudfinops/pkg/reporter"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	idleDays     int
	resourceType string
)

var resourcesCmd = &cobra.Command{
	Use:   "resources",
	Short: "Analyze GCP resources for optimization opportunities",
	Long:  `Commands for finding unused, idle, and oversized resources.`,
}

var unusedCmd = &cobra.Command{
	Use:   "unused",
	Short: "Find unused resources",
	Long: `Scan for resources that are provisioned but not being used.

This includes:
  - Unattached persistent disks
  - Unused static IP addresses
  - Idle load balancers
  - Orphaned snapshots
  - Unused service accounts`,
	RunE: runUnused,
}

var idleCmd = &cobra.Command{
	Use:   "idle",
	Short: "Find idle resources",
	Long: `Identify resources with very low utilization that could be downsized or removed.

Checks CPU, memory, and network utilization over the specified period.`,
	RunE: runIdle,
}

var rightsizeCmd = &cobra.Command{
	Use:   "rightsize",
	Short: "Get rightsizing recommendations",
	Long: `Analyze resource utilization and provide recommendations for rightsizing.

This helps identify:
  - Oversized VMs that could use smaller machine types
  - Over-provisioned databases
  - Excessive storage allocations`,
	RunE: runRightsize,
}

func init() {
	rootCmd.AddCommand(resourcesCmd)
	resourcesCmd.AddCommand(unusedCmd)
	resourcesCmd.AddCommand(idleCmd)
	resourcesCmd.AddCommand(rightsizeCmd)

	idleCmd.Flags().IntVar(&idleDays, "idle-days", 14, "days of low utilization to consider resource idle")
	resourcesCmd.PersistentFlags().StringVarP(&resourceType, "type", "t", "all", "resource type to analyze (compute, storage, network, all)")
}

func runUnused(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Scanning for unused resources in %s...\n", project)

	computeClient, err := gcp.NewComputeClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create compute client: %w", err)
	}
	defer computeClient.Close()

	az := analyzer.NewResourceAnalyzer(computeClient)
	unused, err := az.FindUnusedResources(ctx, resourceType)
	if err != nil {
		return fmt.Errorf("failed to find unused resources: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderUnusedResources(unused)
}

func runIdle(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Scanning for idle resources in %s (threshold: %d days)...\n", project, idleDays)

	computeClient, err := gcp.NewComputeClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create compute client: %w", err)
	}
	defer computeClient.Close()

	monitoringClient, err := gcp.NewMonitoringClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create monitoring client: %w", err)
	}
	defer monitoringClient.Close()

	az := analyzer.NewResourceAnalyzer(computeClient)
	az.SetMonitoringClient(monitoringClient)

	idle, err := az.FindIdleResources(ctx, resourceType, idleDays)
	if err != nil {
		return fmt.Errorf("failed to find idle resources: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderIdleResources(idle)
}

func runRightsize(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Analyzing resources for rightsizing recommendations in %s...\n", project)

	computeClient, err := gcp.NewComputeClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create compute client: %w", err)
	}
	defer computeClient.Close()

	monitoringClient, err := gcp.NewMonitoringClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create monitoring client: %w", err)
	}
	defer monitoringClient.Close()

	az := analyzer.NewResourceAnalyzer(computeClient)
	az.SetMonitoringClient(monitoringClient)

	recommendations, err := az.GetRightsizingRecommendations(ctx, resourceType)
	if err != nil {
		return fmt.Errorf("failed to get rightsizing recommendations: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderRightsizingRecommendations(recommendations)
}
