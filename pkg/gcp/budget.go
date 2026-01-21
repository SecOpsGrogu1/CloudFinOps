package gcp

import (
	"context"
	"fmt"
	"time"

	billing "cloud.google.com/go/billing/budgets/apiv1"
	"cloud.google.com/go/billing/budgets/apiv1/budgetspb"
	"google.golang.org/api/iterator"
	"google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

type BudgetClient struct {
	projectID      string
	billingAccount string
	client         *billing.BudgetClient
}

type Budget struct {
	Name           string
	DisplayName    string
	Amount         float64
	Currency       string
	SpentAmount    float64
	SpentPercent   float64
	ThresholdRules []ThresholdRule
}

type ThresholdRule struct {
	Percent      float64
	SpendBasis   string
	AlertEnabled bool
}

type BudgetStatus struct {
	Budget        Budget
	CurrentSpend  float64
	DaysRemaining int
	DailyBurn     float64
	Forecast      float64
	Status        string
}

type BudgetForecast struct {
	Budget          Budget
	CurrentSpend    float64
	ProjectedSpend  float64
	DaysUntilExhaust int
	RiskLevel       string
}

func NewBudgetClient(ctx context.Context, projectID string) (*BudgetClient, error) {
	client, err := billing.NewBudgetClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create budget client: %w", err)
	}

	return &BudgetClient{
		projectID: projectID,
		client:    client,
	}, nil
}

func (c *BudgetClient) Close() error {
	return c.client.Close()
}

func (c *BudgetClient) SetBillingAccount(account string) {
	c.billingAccount = account
}

func (c *BudgetClient) ListBudgets(ctx context.Context) ([]Budget, error) {
	if c.billingAccount == "" {
		return nil, fmt.Errorf("billing account not set. Use SetBillingAccount() or CLOUDFINOPS_BILLING_ACCOUNT env var")
	}

	req := &budgetspb.ListBudgetsRequest{
		Parent: fmt.Sprintf("billingAccounts/%s", c.billingAccount),
	}

	var budgets []Budget
	it := c.client.ListBudgets(ctx, req)

	for {
		budget, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list budgets: %w", err)
		}

		var amount float64
		if spec := budget.GetAmount().GetSpecifiedAmount(); spec != nil {
			amount = float64(spec.Units) + float64(spec.Nanos)/1e9
		}

		var rules []ThresholdRule
		for _, rule := range budget.GetThresholdRules() {
			rules = append(rules, ThresholdRule{
				Percent:    rule.ThresholdPercent * 100,
				SpendBasis: rule.SpendBasis.String(),
			})
		}

		budgets = append(budgets, Budget{
			Name:           budget.Name,
			DisplayName:    budget.DisplayName,
			Amount:         amount,
			ThresholdRules: rules,
		})
	}

	return budgets, nil
}

func (c *BudgetClient) GetBudget(ctx context.Context, budgetName string) (*Budget, error) {
	req := &budgetspb.GetBudgetRequest{
		Name: budgetName,
	}

	budget, err := c.client.GetBudget(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get budget: %w", err)
	}

	var amount float64
	if spec := budget.GetAmount().GetSpecifiedAmount(); spec != nil {
		amount = float64(spec.Units) + float64(spec.Nanos)/1e9
	}

	var rules []ThresholdRule
	for _, rule := range budget.GetThresholdRules() {
		rules = append(rules, ThresholdRule{
			Percent:    rule.ThresholdPercent * 100,
			SpendBasis: rule.SpendBasis.String(),
		})
	}

	return &Budget{
		Name:           budget.Name,
		DisplayName:    budget.DisplayName,
		Amount:         amount,
		ThresholdRules: rules,
	}, nil
}

func (c *BudgetClient) CreateBudget(ctx context.Context, displayName string, amount float64, thresholds []float64) (*Budget, error) {
	if c.billingAccount == "" {
		return nil, fmt.Errorf("billing account not set")
	}

	var rules []*budgetspb.ThresholdRule
	for _, t := range thresholds {
		rules = append(rules, &budgetspb.ThresholdRule{
			ThresholdPercent: t,
			SpendBasis:       budgetspb.ThresholdRule_CURRENT_SPEND,
		})
	}

	req := &budgetspb.CreateBudgetRequest{
		Parent: fmt.Sprintf("billingAccounts/%s", c.billingAccount),
		Budget: &budgetspb.Budget{
			DisplayName: displayName,
			BudgetFilter: &budgetspb.Filter{
				Projects: []string{fmt.Sprintf("projects/%s", c.projectID)},
			},
			Amount: &budgetspb.BudgetAmount{
				BudgetAmount: &budgetspb.BudgetAmount_SpecifiedAmount{
					SpecifiedAmount: &money.Money{
						CurrencyCode: "USD",
						Units:        int64(amount),
						Nanos:        int32((amount - float64(int64(amount))) * 1e9),
					},
				},
			},
			ThresholdRules: rules,
		},
	}

	budget, err := c.client.CreateBudget(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create budget: %w", err)
	}

	return &Budget{
		Name:        budget.Name,
		DisplayName: budget.DisplayName,
		Amount:      amount,
	}, nil
}

func (c *BudgetClient) UpdateBudget(ctx context.Context, budgetName string, amount float64) (*Budget, error) {
	req := &budgetspb.UpdateBudgetRequest{
		Budget: &budgetspb.Budget{
			Name: budgetName,
			Amount: &budgetspb.BudgetAmount{
				BudgetAmount: &budgetspb.BudgetAmount_SpecifiedAmount{
					SpecifiedAmount: &money.Money{
						CurrencyCode: "USD",
						Units:        int64(amount),
						Nanos:        int32((amount - float64(int64(amount))) * 1e9),
					},
				},
			},
		},
		UpdateMask: &fieldmaskpb.FieldMask{
			Paths: []string{"amount"},
		},
	}

	budget, err := c.client.UpdateBudget(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to update budget: %w", err)
	}

	return &Budget{
		Name:        budget.Name,
		DisplayName: budget.DisplayName,
		Amount:      amount,
	}, nil
}

func (c *BudgetClient) DeleteBudget(ctx context.Context, budgetName string) error {
	req := &budgetspb.DeleteBudgetRequest{
		Name: budgetName,
	}

	if err := c.client.DeleteBudget(ctx, req); err != nil {
		return fmt.Errorf("failed to delete budget: %w", err)
	}

	return nil
}

func (c *BudgetClient) GetBudgetStatus(ctx context.Context, billingClient *BillingClient) ([]BudgetStatus, error) {
	budgets, err := c.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}

	currentSpend, err := billingClient.GetCurrentMonthSpend(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get current spend: %w", err)
	}

	now := time.Now()
	daysInMonth := daysInMonth(now.Year(), now.Month())
	daysPassed := now.Day()
	daysRemaining := daysInMonth - daysPassed

	dailyBurn := currentSpend / float64(daysPassed)
	forecast := currentSpend + (dailyBurn * float64(daysRemaining))

	var statuses []BudgetStatus
	for _, budget := range budgets {
		spentPercent := (currentSpend / budget.Amount) * 100

		status := "on_track"
		if spentPercent >= 100 {
			status = "exceeded"
		} else if forecast > budget.Amount {
			status = "at_risk"
		} else if spentPercent > 80 {
			status = "warning"
		}

		statuses = append(statuses, BudgetStatus{
			Budget:        budget,
			CurrentSpend:  currentSpend,
			DaysRemaining: daysRemaining,
			DailyBurn:     dailyBurn,
			Forecast:      forecast,
			Status:        status,
		})
	}

	return statuses, nil
}

func (c *BudgetClient) ForecastBudgets(ctx context.Context, billingClient *BillingClient) ([]BudgetForecast, error) {
	budgets, err := c.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}

	currentSpend, err := billingClient.GetCurrentMonthSpend(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get current spend: %w", err)
	}

	now := time.Now()
	daysInMonth := daysInMonth(now.Year(), now.Month())
	daysPassed := now.Day()
	daysRemaining := daysInMonth - daysPassed

	dailyBurn := currentSpend / float64(daysPassed)
	projectedSpend := currentSpend + (dailyBurn * float64(daysRemaining))

	var forecasts []BudgetForecast
	for _, budget := range budgets {
		remaining := budget.Amount - currentSpend
		daysUntilExhaust := -1
		if dailyBurn > 0 && remaining > 0 {
			daysUntilExhaust = int(remaining / dailyBurn)
		}

		riskLevel := "low"
		if projectedSpend > budget.Amount*1.2 {
			riskLevel = "critical"
		} else if projectedSpend > budget.Amount {
			riskLevel = "high"
		} else if projectedSpend > budget.Amount*0.9 {
			riskLevel = "medium"
		}

		forecasts = append(forecasts, BudgetForecast{
			Budget:           budget,
			CurrentSpend:     currentSpend,
			ProjectedSpend:   projectedSpend,
			DaysUntilExhaust: daysUntilExhaust,
			RiskLevel:        riskLevel,
		})
	}

	return forecasts, nil
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
