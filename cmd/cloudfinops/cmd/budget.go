package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/cloudfinops/cloudfinops/pkg/gcp"
	"github.com/cloudfinops/cloudfinops/pkg/reporter"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	budgetAmount   float64
	alertThreshold []int
	budgetName     string
)

var budgetCmd = &cobra.Command{
	Use:   "budget",
	Short: "Manage GCP budgets",
	Long:  `Commands for creating, viewing, and managing GCP budgets.`,
}

var budgetListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all budgets",
	Long:  `Display all budgets configured for the billing account.`,
	RunE:  runBudgetList,
}

var budgetStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check budget status",
	Long:  `Show current spending against configured budgets with visual progress indicators.`,
	RunE:  runBudgetStatus,
}

var budgetCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a new budget",
	Long: `Create a new budget with specified amount and alert thresholds.

Example:
  cloudfinops budget create --name "monthly-limit" --amount 1000 --alerts 50,80,100`,
	RunE: runBudgetCreate,
}

var budgetForecastCmd = &cobra.Command{
	Use:   "forecast",
	Short: "Forecast budget consumption",
	Long:  `Predict when budgets will be exhausted based on current spending patterns.`,
	RunE:  runBudgetForecast,
}

func init() {
	rootCmd.AddCommand(budgetCmd)
	budgetCmd.AddCommand(budgetListCmd)
	budgetCmd.AddCommand(budgetStatusCmd)
	budgetCmd.AddCommand(budgetCreateCmd)
	budgetCmd.AddCommand(budgetForecastCmd)

	budgetCreateCmd.Flags().StringVarP(&budgetName, "name", "n", "", "budget name (required)")
	budgetCreateCmd.Flags().Float64VarP(&budgetAmount, "amount", "a", 0, "budget amount in USD (required)")
	budgetCreateCmd.Flags().IntSliceVar(&alertThreshold, "alerts", []int{50, 80, 100}, "alert thresholds as percentages")
	budgetCreateCmd.MarkFlagRequired("name")
	budgetCreateCmd.MarkFlagRequired("amount")
}

func runBudgetList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Fetching budgets for %s...\n", project)

	client, err := gcp.NewBudgetClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create budget client: %w", err)
	}
	defer client.Close()

	budgets, err := client.ListBudgets(ctx)
	if err != nil {
		return fmt.Errorf("failed to list budgets: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderBudgetList(budgets)
}

func runBudgetStatus(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Checking budget status for %s...\n", project)

	client, err := gcp.NewBudgetClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create budget client: %w", err)
	}
	defer client.Close()

	billingClient, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer billingClient.Close()

	status, err := client.GetBudgetStatus(ctx, billingClient)
	if err != nil {
		return fmt.Errorf("failed to get budget status: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderBudgetStatus(status)
}

func runBudgetCreate(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Creating budget '%s' with amount $%.2f...\n", budgetName, budgetAmount)

	client, err := gcp.NewBudgetClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create budget client: %w", err)
	}
	defer client.Close()

	thresholds := make([]float64, len(alertThreshold))
	for i, t := range alertThreshold {
		thresholds[i] = float64(t) / 100.0
	}

	budget, err := client.CreateBudget(ctx, budgetName, budgetAmount, thresholds)
	if err != nil {
		return fmt.Errorf("failed to create budget: %w", err)
	}

	fmt.Printf("Successfully created budget: %s\n", budget.Name)
	return nil
}

func runBudgetForecast(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	project := viper.GetString("project")

	if project == "" {
		return fmt.Errorf("project ID is required")
	}

	fmt.Fprintf(os.Stderr, "Forecasting budget consumption for %s...\n", project)

	budgetClient, err := gcp.NewBudgetClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create budget client: %w", err)
	}
	defer budgetClient.Close()

	billingClient, err := gcp.NewBillingClient(ctx, project)
	if err != nil {
		return fmt.Errorf("failed to create billing client: %w", err)
	}
	defer billingClient.Close()

	forecast, err := budgetClient.ForecastBudgets(ctx, billingClient)
	if err != nil {
		return fmt.Errorf("failed to forecast budgets: %w", err)
	}

	rep := reporter.New(viper.GetString("output"))
	return rep.RenderBudgetForecast(forecast)
}
