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
	category   string
	minSavings float64
)

var recommendCmd = &cobra.Command{
	Use:     "recommend",
	Aliases: []string{"rec"},
	Short:   "Get cost optimization recommendations",
	Long: `Generate actionable recommendations to reduce GCP costs.

Categories:
  - compute: VM rightsizing, committed use discounts, preemptible VMs
  - storage: Lifecycle policies, storage class optimization
  - network: NAT optimization, egress reduction
  - all: All categories (default)`,
	RunE: runRecommend,
}

var recommendExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export recommendations to file",
	Long:  `Export all recommendations to a file in the specified format.`,
	RunE:  runRecommendExport,
}

var recommendApplyCmd = &cobra.Command{
	Use:   "apply [recommendation-id]",
	Short: "Apply a recommendation",
	Long: `Apply a specific recommendation. Some recommendations can be applied automatically,
while others will provide step-by-step instructions.`,
	Args: cobra.ExactArgs(1),
	RunE: runRecommendApply,
}

func init() {
	rootCmd.AddCommand(recommendCmd)
	recommendCmd.AddCommand(recommendExportCmd)
	recommendCmd.AddCommand(recommendApplyCmd)

	recommendCmd.Flags().StringVarP(&category, "category", "c", "all", "recommendation category (compute, storage, network, all)")
	recommendCmd.Flags().Float64VarP(&minSavings, "min-savings", "m", 0, "minimum monthly savings to include (USD)")
}

func runRecommend(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Generating recommendations for %s (category: %s)...\n", project, category)

	recommenderClient, err := gcp.NewRecommenderClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create recommender client: %w", err)
	}
	defer recommenderClient.Close()

	computeClient, err := gcp.NewComputeClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create compute client: %w", err)
	}
	defer computeClient.Close()

	billingClient, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer billingClient.Close()

	az := analyzer.NewRecommendationEngine(recommenderClient, computeClient, billingClient)
	recommendations, err := az.GenerateRecommendations(ctx, category, minSavings)
	if err != nil {
		return fmt.Errorf("failed to generate recommendations: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderRecommendations(recommendations)
}

func runRecommendExport(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	recommenderClient, err := gcp.NewRecommenderClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create recommender client: %w", err)
	}
	defer recommenderClient.Close()

	computeClient, err := gcp.NewComputeClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create compute client: %w", err)
	}
	defer computeClient.Close()

	billingClient, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer billingClient.Close()

	az := analyzer.NewRecommendationEngine(recommenderClient, computeClient, billingClient)
	recommendations, err := az.GenerateRecommendations(ctx, "all", 0)
	if err != nil {
		return fmt.Errorf("failed to generate recommendations: %w", err)
	}

	outputFormat := viper.GetString("output")
	filename := fmt.Sprintf("recommendations-%s.%s", project, outputFormat)

	rep := reporter.New(outputFormat)
	if err := rep.ExportRecommendations(recommendations, filename); err != nil {
		return fmt.Errorf("failed to export recommendations: %w", err)
	}

	fmt.Printf("Recommendations exported to %s\n", filename)
	return nil
}

func runRecommendApply(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")
	recommendationID := args[0]

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Applying recommendation %s...\n", recommendationID)

	recommenderClient, err := gcp.NewRecommenderClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create recommender client: %w", err)
	}
	defer recommenderClient.Close()

	result, err := recommenderClient.ApplyRecommendation(ctx, recommendationID)
	if err != nil {
		return fmt.Errorf("failed to apply recommendation: %w", err)
	}

	if result.Applied {
		fmt.Printf("Successfully applied recommendation: %s\n", result.Description)
	} else {
		fmt.Printf("Manual steps required:\n\n%s\n", result.Instructions)
	}

	return nil
}
