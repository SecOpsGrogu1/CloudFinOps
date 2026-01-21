package reporter

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/cloudfinops/cloudfinops/pkg/analyzer"
	"github.com/cloudfinops/cloudfinops/pkg/gcp"
	"github.com/olekukonko/tablewriter"
)

type Reporter struct {
	format string
}

func New(format string) *Reporter {
	return &Reporter{format: format}
}

func (r *Reporter) RenderCostSummary(summary *gcp.CostSummary) error {
	switch r.format {
	case "json":
		return r.renderJSON(summary)
	case "csv":
		return r.renderCostSummaryCSV(summary)
	default:
		return r.renderCostSummaryTable(summary)
	}
}

func (r *Reporter) renderCostSummaryTable(summary *gcp.CostSummary) error {
	fmt.Printf("\n📊 Cost Summary for %s\n", summary.ProjectID)
	fmt.Printf("   Period: %s to %s\n\n", summary.StartDate.Format("2006-01-02"), summary.EndDate.Format("2006-01-02"))

	fmt.Printf("   Total Cost:        $%.2f %s\n", summary.TotalCost, summary.Currency)
	fmt.Printf("   Daily Average:     $%.2f\n", summary.DailyAverage)
	fmt.Printf("   Projected Month:   $%.2f\n", summary.ProjectedMonth)

	changeIcon := "📈"
	if summary.ChangeFromPrior < 0 {
		changeIcon = "📉"
	}
	fmt.Printf("   Change from Prior: %s %.1f%%\n\n", changeIcon, summary.ChangeFromPrior)

	if len(summary.TopServices) > 0 {
		fmt.Println("   Top Services:")
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"Service", "Cost", "% of Total"})
		table.SetBorder(false)
		table.SetColumnAlignment([]int{tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_RIGHT})

		for _, svc := range summary.TopServices {
			table.Append([]string{
				svc.ServiceName,
				fmt.Sprintf("$%.2f", svc.Cost),
				fmt.Sprintf("%.1f%%", svc.Percentage),
			})
		}
		table.Render()
	}

	return nil
}

func (r *Reporter) renderCostSummaryCSV(summary *gcp.CostSummary) error {
	w := csv.NewWriter(os.Stdout)
	defer w.Flush()

	w.Write([]string{"Service", "Cost", "Percentage"})
	for _, svc := range summary.TopServices {
		w.Write([]string{
			svc.ServiceName,
			fmt.Sprintf("%.2f", svc.Cost),
			fmt.Sprintf("%.1f", svc.Percentage),
		})
	}
	return nil
}

func (r *Reporter) RenderCostBreakdown(breakdown *gcp.CostBreakdown, groupBy string) error {
	switch r.format {
	case "json":
		return r.renderJSON(breakdown)
	case "csv":
		return r.renderCostBreakdownCSV(breakdown)
	default:
		return r.renderCostBreakdownTable(breakdown, groupBy)
	}
}

func (r *Reporter) renderCostBreakdownTable(breakdown *gcp.CostBreakdown, groupBy string) error {
	fmt.Printf("\n💰 Cost Breakdown by %s\n", strings.Title(groupBy))
	fmt.Printf("   Total: $%.2f\n\n", breakdown.TotalCost)

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{strings.Title(groupBy), "Cost", "% of Total"})
	table.SetBorder(false)
	table.SetColumnAlignment([]int{tablewriter.ALIGN_LEFT, tablewriter.ALIGN_RIGHT, tablewriter.ALIGN_RIGHT})

	for _, item := range breakdown.Items {
		name := item.Name
		if len(name) > 50 {
			name = name[:47] + "..."
		}
		table.Append([]string{
			name,
			fmt.Sprintf("$%.2f", item.Cost),
			fmt.Sprintf("%.1f%%", item.Percentage),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) renderCostBreakdownCSV(breakdown *gcp.CostBreakdown) error {
	w := csv.NewWriter(os.Stdout)
	defer w.Flush()

	w.Write([]string{"Name", "Cost", "Percentage"})
	for _, item := range breakdown.Items {
		w.Write([]string{
			item.Name,
			fmt.Sprintf("%.2f", item.Cost),
			fmt.Sprintf("%.1f", item.Percentage),
		})
	}
	return nil
}

func (r *Reporter) RenderCostTrend(trend *gcp.CostTrend) error {
	switch r.format {
	case "json":
		return r.renderJSON(trend)
	default:
		return r.renderCostTrendTable(trend)
	}
}

func (r *Reporter) renderCostTrendTable(trend *gcp.CostTrend) error {
	fmt.Printf("\n📈 Cost Trend Analysis\n\n")

	trendIcon := "➡️"
	switch trend.Trend {
	case "increasing":
		trendIcon = "📈"
	case "decreasing":
		trendIcon = "📉"
	}

	fmt.Printf("   Trend:           %s %s\n", trendIcon, strings.Title(trend.Trend))
	fmt.Printf("   Weekly Change:   %.1f%%\n", trend.WeeklyChange)
	fmt.Printf("   Monthly Change:  %.1f%%\n", trend.MonthlyChange)
	fmt.Printf("   Projected Month: $%.2f\n\n", trend.ProjectedMonth)

	if len(trend.DailyData) > 0 {
		fmt.Println("   Recent Daily Costs:")
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"Date", "Cost"})
		table.SetBorder(false)

		start := 0
		if len(trend.DailyData) > 14 {
			start = len(trend.DailyData) - 14
		}

		for _, dc := range trend.DailyData[start:] {
			table.Append([]string{
				dc.Date.Format("2006-01-02"),
				fmt.Sprintf("$%.2f", dc.Cost),
			})
		}
		table.Render()
	}

	return nil
}

func (r *Reporter) RenderAnomalies(anomalies []gcp.CostAnomaly) error {
	switch r.format {
	case "json":
		return r.renderJSON(anomalies)
	default:
		return r.renderAnomaliesTable(anomalies)
	}
}

func (r *Reporter) renderAnomaliesTable(anomalies []gcp.CostAnomaly) error {
	if len(anomalies) == 0 {
		fmt.Println("\n✅ No cost anomalies detected")
		return nil
	}

	fmt.Printf("\n⚠️  Cost Anomalies Detected: %d\n\n", len(anomalies))

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Date", "Service", "Actual", "Expected", "Severity"})
	table.SetBorder(false)

	for _, a := range anomalies {
		severityIcon := "🟡"
		switch a.Severity {
		case "high":
			severityIcon = "🔴"
		case "medium":
			severityIcon = "🟠"
		}

		table.Append([]string{
			a.Date.Format("2006-01-02"),
			a.Service,
			fmt.Sprintf("$%.2f", a.ActualCost),
			fmt.Sprintf("$%.2f", a.ExpectedCost),
			fmt.Sprintf("%s %s", severityIcon, a.Severity),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) RenderUnusedResources(resources []analyzer.UnusedResource) error {
	switch r.format {
	case "json":
		return r.renderJSON(resources)
	default:
		return r.renderUnusedResourcesTable(resources)
	}
}

func (r *Reporter) renderUnusedResourcesTable(resources []analyzer.UnusedResource) error {
	if len(resources) == 0 {
		fmt.Println("\n✅ No unused resources found")
		return nil
	}

	var totalSavings float64
	for _, res := range resources {
		totalSavings += res.EstimatedCost
	}

	fmt.Printf("\n🗑️  Unused Resources Found: %d\n", len(resources))
	fmt.Printf("   Potential Monthly Savings: $%.2f\n\n", totalSavings)

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Type", "Name", "Details", "Est. Monthly Cost"})
	table.SetBorder(false)

	for _, res := range resources {
		table.Append([]string{
			res.Type,
			res.Name,
			res.Details,
			fmt.Sprintf("$%.2f", res.EstimatedCost),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) RenderIdleResources(resources []analyzer.IdleResource) error {
	switch r.format {
	case "json":
		return r.renderJSON(resources)
	default:
		return r.renderIdleResourcesTable(resources)
	}
}

func (r *Reporter) renderIdleResourcesTable(resources []analyzer.IdleResource) error {
	if len(resources) == 0 {
		fmt.Println("\n✅ No idle resources found")
		return nil
	}

	var totalSavings float64
	for _, res := range resources {
		totalSavings += res.MonthlyCost
	}

	fmt.Printf("\n😴 Idle Resources Found: %d\n", len(resources))
	fmt.Printf("   Potential Monthly Savings: $%.2f\n\n", totalSavings)

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Type", "Name", "CPU Usage", "Monthly Cost"})
	table.SetBorder(false)

	for _, res := range resources {
		table.Append([]string{
			res.Type,
			res.Name,
			fmt.Sprintf("%.1f%%", res.CPUUsage),
			fmt.Sprintf("$%.2f", res.MonthlyCost),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) RenderRightsizingRecommendations(recs []analyzer.RightsizeRecommendation) error {
	switch r.format {
	case "json":
		return r.renderJSON(recs)
	default:
		return r.renderRightsizingTable(recs)
	}
}

func (r *Reporter) renderRightsizingTable(recs []analyzer.RightsizeRecommendation) error {
	if len(recs) == 0 {
		fmt.Println("\n✅ No rightsizing recommendations")
		return nil
	}

	var totalSavings float64
	for _, rec := range recs {
		totalSavings += rec.MonthlySavings
	}

	fmt.Printf("\n📐 Rightsizing Recommendations: %d\n", len(recs))
	fmt.Printf("   Potential Monthly Savings: $%.2f\n\n", totalSavings)

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Resource", "Current", "Recommended", "Monthly Savings"})
	table.SetBorder(false)

	for _, rec := range recs {
		table.Append([]string{
			rec.ResourceName,
			rec.CurrentConfig,
			rec.RecommendedConfig,
			fmt.Sprintf("$%.2f", rec.MonthlySavings),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) RenderBudgetList(budgets []gcp.Budget) error {
	switch r.format {
	case "json":
		return r.renderJSON(budgets)
	default:
		return r.renderBudgetListTable(budgets)
	}
}

func (r *Reporter) renderBudgetListTable(budgets []gcp.Budget) error {
	if len(budgets) == 0 {
		fmt.Println("\n📋 No budgets configured")
		return nil
	}

	fmt.Printf("\n📋 Budgets: %d\n\n", len(budgets))

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Name", "Amount", "Alert Thresholds"})
	table.SetBorder(false)

	for _, b := range budgets {
		var thresholds []string
		for _, t := range b.ThresholdRules {
			thresholds = append(thresholds, fmt.Sprintf("%.0f%%", t.Percent))
		}

		table.Append([]string{
			b.DisplayName,
			fmt.Sprintf("$%.2f", b.Amount),
			strings.Join(thresholds, ", "),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) RenderBudgetStatus(statuses []gcp.BudgetStatus) error {
	switch r.format {
	case "json":
		return r.renderJSON(statuses)
	default:
		return r.renderBudgetStatusTable(statuses)
	}
}

func (r *Reporter) renderBudgetStatusTable(statuses []gcp.BudgetStatus) error {
	if len(statuses) == 0 {
		fmt.Println("\n📋 No budgets configured")
		return nil
	}

	fmt.Printf("\n📊 Budget Status\n\n")

	for _, s := range statuses {
		statusIcon := "✅"
		switch s.Status {
		case "exceeded":
			statusIcon = "🔴"
		case "at_risk":
			statusIcon = "🟠"
		case "warning":
			statusIcon = "🟡"
		}

		pct := (s.CurrentSpend / s.Budget.Amount) * 100
		barLen := int(pct / 5)
		if barLen > 20 {
			barLen = 20
		}
		bar := strings.Repeat("█", barLen) + strings.Repeat("░", 20-barLen)

		fmt.Printf("   %s %s\n", statusIcon, s.Budget.DisplayName)
		fmt.Printf("      Budget: $%.2f | Spent: $%.2f (%.1f%%)\n", s.Budget.Amount, s.CurrentSpend, pct)
		fmt.Printf("      [%s]\n", bar)
		fmt.Printf("      Forecast: $%.2f | Days Remaining: %d\n\n", s.Forecast, s.DaysRemaining)
	}

	return nil
}

func (r *Reporter) RenderBudgetForecast(forecasts []gcp.BudgetForecast) error {
	switch r.format {
	case "json":
		return r.renderJSON(forecasts)
	default:
		return r.renderBudgetForecastTable(forecasts)
	}
}

func (r *Reporter) renderBudgetForecastTable(forecasts []gcp.BudgetForecast) error {
	if len(forecasts) == 0 {
		fmt.Println("\n📋 No budgets to forecast")
		return nil
	}

	fmt.Printf("\n🔮 Budget Forecasts\n\n")

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Budget", "Current", "Projected", "Days Until Exhaust", "Risk"})
	table.SetBorder(false)

	for _, f := range forecasts {
		riskIcon := "🟢"
		switch f.RiskLevel {
		case "critical":
			riskIcon = "🔴"
		case "high":
			riskIcon = "🟠"
		case "medium":
			riskIcon = "🟡"
		}

		daysStr := "N/A"
		if f.DaysUntilExhaust > 0 {
			daysStr = fmt.Sprintf("%d", f.DaysUntilExhaust)
		}

		table.Append([]string{
			f.Budget.DisplayName,
			fmt.Sprintf("$%.2f", f.CurrentSpend),
			fmt.Sprintf("$%.2f", f.ProjectedSpend),
			daysStr,
			fmt.Sprintf("%s %s", riskIcon, f.RiskLevel),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) RenderRecommendations(recs []analyzer.AggregatedRecommendation) error {
	switch r.format {
	case "json":
		return r.renderJSON(recs)
	default:
		return r.renderRecommendationsTable(recs)
	}
}

func (r *Reporter) renderRecommendationsTable(recs []analyzer.AggregatedRecommendation) error {
	if len(recs) == 0 {
		fmt.Println("\n✅ No recommendations at this time")
		return nil
	}

	var totalSavings float64
	for _, rec := range recs {
		totalSavings += rec.MonthlySavings
	}

	fmt.Printf("\n💡 Cost Optimization Recommendations: %d\n", len(recs))
	fmt.Printf("   Total Potential Monthly Savings: $%.2f\n\n", totalSavings)

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Priority", "Category", "Recommendation", "Monthly Savings"})
	table.SetBorder(false)
	table.SetColWidth(50)

	for _, rec := range recs {
		priorityIcon := "⚪"
		switch rec.Priority {
		case "critical":
			priorityIcon = "🔴"
		case "high":
			priorityIcon = "🟠"
		case "medium":
			priorityIcon = "🟡"
		case "low":
			priorityIcon = "🟢"
		}

		title := rec.Title
		if len(title) > 45 {
			title = title[:42] + "..."
		}

		table.Append([]string{
			fmt.Sprintf("%s %s", priorityIcon, rec.Priority),
			rec.Category,
			title,
			fmt.Sprintf("$%.2f", rec.MonthlySavings),
		})
	}
	table.Render()

	return nil
}

func (r *Reporter) ExportRecommendations(recs []analyzer.AggregatedRecommendation, filename string) error {
	switch r.format {
	case "json":
		return r.exportJSON(recs, filename)
	case "csv":
		return r.exportRecommendationsCSV(recs, filename)
	default:
		return r.exportJSON(recs, filename)
	}
}

func (r *Reporter) exportRecommendationsCSV(recs []analyzer.AggregatedRecommendation, filename string) error {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	w.Write([]string{"ID", "Title", "Category", "Priority", "Monthly Savings", "Description"})

	for _, rec := range recs {
		w.Write([]string{
			rec.ID,
			rec.Title,
			rec.Category,
			rec.Priority,
			fmt.Sprintf("%.2f", rec.MonthlySavings),
			rec.Description,
		})
	}

	return nil
}

func (r *Reporter) renderJSON(data interface{}) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

func (r *Reporter) exportJSON(data interface{}, filename string) error {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}
