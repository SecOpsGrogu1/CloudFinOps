package gcp

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"
)

type BillingClient struct {
	projectID string
	bqClient  *bigquery.Client
	dataset   string
	table     string
}

type CostSummary struct {
	ProjectID       string
	TotalCost       float64
	Currency        string
	StartDate       time.Time
	EndDate         time.Time
	TopServices     []ServiceCost
	DailyAverage    float64
	ProjectedMonth  float64
	ChangeFromPrior float64
}

type ServiceCost struct {
	ServiceName string
	Cost        float64
	Percentage  float64
	SKUCount    int
}

type CostBreakdown struct {
	Items      []CostItem
	TotalCost  float64
	GroupedBy  string
}

type CostItem struct {
	Name       string
	Cost       float64
	Percentage float64
	Details    map[string]string
}

type CostTrend struct {
	DailyData       []DailyCost
	WeeklyChange    float64
	MonthlyChange   float64
	Trend           string
	ProjectedMonth  float64
}

type DailyCost struct {
	Date time.Time
	Cost float64
}

type CostAnomaly struct {
	Date           time.Time
	Service        string
	ActualCost     float64
	ExpectedCost   float64
	Deviation      float64
	Severity       string
	PossibleCauses []string
}

func NewBillingClient(ctx context.Context, projectID string) (*BillingClient, error) {
	client, err := bigquery.NewClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to create bigquery client: %w", err)
	}

	return &BillingClient{
		projectID: projectID,
		bqClient:  client,
		dataset:   "billing_export",
		table:     "gcp_billing_export_v1",
	}, nil
}

func (c *BillingClient) Close() error {
	return c.bqClient.Close()
}

func (c *BillingClient) SetBillingTable(dataset, table string) {
	c.dataset = dataset
	c.table = table
}

func (c *BillingClient) GetCostSummary(ctx context.Context, startDate, endDate time.Time) (*CostSummary, error) {
	query := fmt.Sprintf(`
		SELECT
			service.description as service_name,
			SUM(cost) as total_cost,
			COUNT(DISTINCT sku.id) as sku_count,
			currency
		FROM %s.%s.%s
		WHERE usage_start_time >= @startDate
			AND usage_start_time < @endDate
			AND project.id = @projectID
		GROUP BY service.description, currency
		ORDER BY total_cost DESC
	`, c.projectID, c.dataset, c.table)

	q := c.bqClient.Query(query)
	q.Parameters = []bigquery.QueryParameter{
		{Name: "startDate", Value: startDate},
		{Name: "endDate", Value: endDate},
		{Name: "projectID", Value: c.projectID},
	}

	it, err := q.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}

	var services []ServiceCost
	var totalCost float64
	var currency string

	for {
		var row struct {
			ServiceName string  `bigquery:"service_name"`
			TotalCost   float64 `bigquery:"total_cost"`
			SKUCount    int     `bigquery:"sku_count"`
			Currency    string  `bigquery:"currency"`
		}
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read row: %w", err)
		}

		services = append(services, ServiceCost{
			ServiceName: row.ServiceName,
			Cost:        row.TotalCost,
			SKUCount:    row.SKUCount,
		})
		totalCost += row.TotalCost
		currency = row.Currency
	}

	for i := range services {
		if totalCost > 0 {
			services[i].Percentage = (services[i].Cost / totalCost) * 100
		}
	}

	days := endDate.Sub(startDate).Hours() / 24
	dailyAverage := totalCost / days
	projectedMonth := dailyAverage * 30

	priorStart := startDate.AddDate(0, 0, -int(days))
	priorEnd := startDate
	priorTotal, _ := c.getTotalCost(ctx, priorStart, priorEnd)

	var changeFromPrior float64
	if priorTotal > 0 {
		changeFromPrior = ((totalCost - priorTotal) / priorTotal) * 100
	}

	topServices := services
	if len(topServices) > 10 {
		topServices = topServices[:10]
	}

	return &CostSummary{
		ProjectID:       c.projectID,
		TotalCost:       totalCost,
		Currency:        currency,
		StartDate:       startDate,
		EndDate:         endDate,
		TopServices:     topServices,
		DailyAverage:    dailyAverage,
		ProjectedMonth:  projectedMonth,
		ChangeFromPrior: changeFromPrior,
	}, nil
}

func (c *BillingClient) getTotalCost(ctx context.Context, startDate, endDate time.Time) (float64, error) {
	query := fmt.Sprintf(`
		SELECT SUM(cost) as total_cost
		FROM %s.%s.%s
		WHERE usage_start_time >= @startDate
			AND usage_start_time < @endDate
			AND project.id = @projectID
	`, c.projectID, c.dataset, c.table)

	q := c.bqClient.Query(query)
	q.Parameters = []bigquery.QueryParameter{
		{Name: "startDate", Value: startDate},
		{Name: "endDate", Value: endDate},
		{Name: "projectID", Value: c.projectID},
	}

	it, err := q.Read(ctx)
	if err != nil {
		return 0, err
	}

	var row struct {
		TotalCost float64 `bigquery:"total_cost"`
	}
	if err := it.Next(&row); err != nil && err != iterator.Done {
		return 0, err
	}

	return row.TotalCost, nil
}

func (c *BillingClient) GetCostBreakdown(ctx context.Context, startDate, endDate time.Time, groupBy string) (*CostBreakdown, error) {
	var groupField string
	switch groupBy {
	case "service":
		groupField = "service.description"
	case "sku":
		groupField = "sku.description"
	case "region":
		groupField = "location.region"
	case "label":
		groupField = "TO_JSON_STRING(labels)"
	default:
		groupField = "service.description"
	}

	query := fmt.Sprintf(`
		SELECT
			%s as group_name,
			SUM(cost) as total_cost
		FROM %s.%s.%s
		WHERE usage_start_time >= @startDate
			AND usage_start_time < @endDate
			AND project.id = @projectID
		GROUP BY group_name
		ORDER BY total_cost DESC
		LIMIT 50
	`, groupField, c.projectID, c.dataset, c.table)

	q := c.bqClient.Query(query)
	q.Parameters = []bigquery.QueryParameter{
		{Name: "startDate", Value: startDate},
		{Name: "endDate", Value: endDate},
		{Name: "projectID", Value: c.projectID},
	}

	it, err := q.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}

	var items []CostItem
	var totalCost float64

	for {
		var row struct {
			GroupName string  `bigquery:"group_name"`
			TotalCost float64 `bigquery:"total_cost"`
		}
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read row: %w", err)
		}

		items = append(items, CostItem{
			Name: row.GroupName,
			Cost: row.TotalCost,
		})
		totalCost += row.TotalCost
	}

	for i := range items {
		if totalCost > 0 {
			items[i].Percentage = (items[i].Cost / totalCost) * 100
		}
	}

	return &CostBreakdown{
		Items:     items,
		TotalCost: totalCost,
		GroupedBy: groupBy,
	}, nil
}

func (c *BillingClient) GetCostTrend(ctx context.Context, startDate, endDate time.Time) (*CostTrend, error) {
	query := fmt.Sprintf(`
		SELECT
			DATE(usage_start_time) as date,
			SUM(cost) as daily_cost
		FROM %s.%s.%s
		WHERE usage_start_time >= @startDate
			AND usage_start_time < @endDate
			AND project.id = @projectID
		GROUP BY date
		ORDER BY date
	`, c.projectID, c.dataset, c.table)

	q := c.bqClient.Query(query)
	q.Parameters = []bigquery.QueryParameter{
		{Name: "startDate", Value: startDate},
		{Name: "endDate", Value: endDate},
		{Name: "projectID", Value: c.projectID},
	}

	it, err := q.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}

	var dailyData []DailyCost

	for {
		var row struct {
			Date      bigquery.NullDate `bigquery:"date"`
			DailyCost float64           `bigquery:"daily_cost"`
		}
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read row: %w", err)
		}

		date := time.Date(row.Date.Date.Year, row.Date.Date.Month, row.Date.Date.Day, 0, 0, 0, 0, time.UTC)
		dailyData = append(dailyData, DailyCost{
			Date: date,
			Cost: row.DailyCost,
		})
	}

	trend := analyzeTrend(dailyData)

	return trend, nil
}

func analyzeTrend(data []DailyCost) *CostTrend {
	if len(data) < 2 {
		return &CostTrend{
			DailyData: data,
			Trend:     "insufficient_data",
		}
	}

	var weeklyChange, monthlyChange float64

	if len(data) >= 14 {
		lastWeekSum := sumCosts(data[len(data)-7:])
		priorWeekSum := sumCosts(data[len(data)-14 : len(data)-7])
		if priorWeekSum > 0 {
			weeklyChange = ((lastWeekSum - priorWeekSum) / priorWeekSum) * 100
		}
	}

	if len(data) >= 60 {
		lastMonthSum := sumCosts(data[len(data)-30:])
		priorMonthSum := sumCosts(data[len(data)-60 : len(data)-30])
		if priorMonthSum > 0 {
			monthlyChange = ((lastMonthSum - priorMonthSum) / priorMonthSum) * 100
		}
	}

	avgDaily := sumCosts(data) / float64(len(data))
	projectedMonth := avgDaily * 30

	var trendDirection string
	switch {
	case weeklyChange > 10:
		trendDirection = "increasing"
	case weeklyChange < -10:
		trendDirection = "decreasing"
	default:
		trendDirection = "stable"
	}

	return &CostTrend{
		DailyData:      data,
		WeeklyChange:   weeklyChange,
		MonthlyChange:  monthlyChange,
		Trend:          trendDirection,
		ProjectedMonth: projectedMonth,
	}
}

func sumCosts(data []DailyCost) float64 {
	var sum float64
	for _, d := range data {
		sum += d.Cost
	}
	return sum
}

func (c *BillingClient) DetectAnomalies(ctx context.Context, startDate, endDate time.Time, threshold float64) ([]CostAnomaly, error) {
	query := fmt.Sprintf(`
		SELECT
			DATE(usage_start_time) as date,
			service.description as service_name,
			SUM(cost) as daily_cost
		FROM %s.%s.%s
		WHERE usage_start_time >= @startDate
			AND usage_start_time < @endDate
			AND project.id = @projectID
		GROUP BY date, service_name
		ORDER BY date, service_name
	`, c.projectID, c.dataset, c.table)

	q := c.bqClient.Query(query)
	q.Parameters = []bigquery.QueryParameter{
		{Name: "startDate", Value: startDate},
		{Name: "endDate", Value: endDate},
		{Name: "projectID", Value: c.projectID},
	}

	it, err := q.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}

	serviceCosts := make(map[string][]DailyCost)

	for {
		var row struct {
			Date        bigquery.NullDate `bigquery:"date"`
			ServiceName string            `bigquery:"service_name"`
			DailyCost   float64           `bigquery:"daily_cost"`
		}
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read row: %w", err)
		}

		date := time.Date(row.Date.Date.Year, row.Date.Date.Month, row.Date.Date.Day, 0, 0, 0, 0, time.UTC)
		serviceCosts[row.ServiceName] = append(serviceCosts[row.ServiceName], DailyCost{
			Date: date,
			Cost: row.DailyCost,
		})
	}

	var anomalies []CostAnomaly

	for service, costs := range serviceCosts {
		if len(costs) < 7 {
			continue
		}

		mean, stdDev := calculateStats(costs)

		for _, dc := range costs {
			deviation := (dc.Cost - mean) / stdDev
			if math.Abs(deviation) > threshold {
				severity := "low"
				if math.Abs(deviation) > threshold*1.5 {
					severity = "medium"
				}
				if math.Abs(deviation) > threshold*2 {
					severity = "high"
				}

				anomalies = append(anomalies, CostAnomaly{
					Date:         dc.Date,
					Service:      service,
					ActualCost:   dc.Cost,
					ExpectedCost: mean,
					Deviation:    deviation,
					Severity:     severity,
					PossibleCauses: inferCauses(service, deviation),
				})
			}
		}
	}

	sort.Slice(anomalies, func(i, j int) bool {
		return math.Abs(anomalies[i].Deviation) > math.Abs(anomalies[j].Deviation)
	})

	return anomalies, nil
}

func calculateStats(costs []DailyCost) (mean, stdDev float64) {
	n := float64(len(costs))
	var sum float64
	for _, c := range costs {
		sum += c.Cost
	}
	mean = sum / n

	var variance float64
	for _, c := range costs {
		variance += math.Pow(c.Cost-mean, 2)
	}
	stdDev = math.Sqrt(variance / n)

	if stdDev == 0 {
		stdDev = 1
	}

	return
}

func inferCauses(service string, deviation float64) []string {
	causes := []string{}

	if deviation > 0 {
		causes = append(causes, "Increased usage or new resources")
		switch {
		case contains(service, "Compute"):
			causes = append(causes, "New VM instances launched", "Increased compute usage")
		case contains(service, "Storage"):
			causes = append(causes, "Data growth", "Increased storage operations")
		case contains(service, "BigQuery"):
			causes = append(causes, "Large queries executed", "Increased data scanned")
		case contains(service, "Network"):
			causes = append(causes, "Increased egress traffic", "Cross-region transfers")
		}
	} else {
		causes = append(causes, "Reduced usage or terminated resources")
	}

	return causes
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func (c *BillingClient) GetCurrentMonthSpend(ctx context.Context) (float64, error) {
	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return c.getTotalCost(ctx, startOfMonth, now)
}
