package analyzer

import (
	"context"
	"sort"

	"github.com/cloudfinops/cloudfinops/pkg/gcp"
)

type RecommendationEngine struct {
	recommenderClient *gcp.RecommenderClient
	computeClient     *gcp.ComputeClient
	billingClient     *gcp.BillingClient
}

type AggregatedRecommendation struct {
	ID              string
	Title           string
	Description     string
	Category        string
	Priority        string
	MonthlySavings  float64
	Currency        string
	Effort          string
	ResourceCount   int
	Resources       []string
	Actions         []string
}

func NewRecommendationEngine(
	recommenderClient *gcp.RecommenderClient,
	computeClient *gcp.ComputeClient,
	billingClient *gcp.BillingClient,
) *RecommendationEngine {
	return &RecommendationEngine{
		recommenderClient: recommenderClient,
		computeClient:     computeClient,
		billingClient:     billingClient,
	}
}

func (e *RecommendationEngine) GenerateRecommendations(ctx context.Context, category string, minSavings float64) ([]AggregatedRecommendation, error) {
	gcpRecs, err := e.recommenderClient.ListRecommendations(ctx, category)
	if err != nil {
		return nil, err
	}

	var recommendations []AggregatedRecommendation

	for _, rec := range gcpRecs {
		if rec.MonthlySavings < minSavings {
			continue
		}

		var actions []string
		for _, action := range rec.Actions {
			actions = append(actions, action.Description)
		}

		recommendations = append(recommendations, AggregatedRecommendation{
			ID:             rec.ID,
			Title:          summarizeRecommendation(rec),
			Description:    rec.Description,
			Category:       rec.Category,
			Priority:       rec.Priority,
			MonthlySavings: rec.MonthlySavings,
			Currency:       rec.Currency,
			Effort:         estimateEffort(rec),
			ResourceCount:  1,
			Resources:      []string{rec.ResourceName},
			Actions:        actions,
		})
	}

	customRecs, err := e.generateCustomRecommendations(ctx, category, minSavings)
	if err == nil {
		recommendations = append(recommendations, customRecs...)
	}

	sort.Slice(recommendations, func(i, j int) bool {
		return recommendations[i].MonthlySavings > recommendations[j].MonthlySavings
	})

	return recommendations, nil
}

func (e *RecommendationEngine) generateCustomRecommendations(ctx context.Context, category string, minSavings float64) ([]AggregatedRecommendation, error) {
	var recommendations []AggregatedRecommendation

	if category == "all" || category == "storage" {
		disks, err := e.computeClient.ListUnattachedDisks(ctx)
		if err == nil && len(disks) > 0 {
			var totalSavings float64
			var resources []string
			for _, disk := range disks {
				cost := estimateDiskCost(disk.SizeGB, disk.Type)
				totalSavings += cost
				resources = append(resources, disk.Name)
			}

			if totalSavings >= minSavings {
				recommendations = append(recommendations, AggregatedRecommendation{
					ID:             "custom-unattached-disks",
					Title:          "Delete unattached persistent disks",
					Description:    "Found persistent disks that are not attached to any VM instance",
					Category:       "storage",
					Priority:       "medium",
					MonthlySavings: totalSavings,
					Currency:       "USD",
					Effort:         "low",
					ResourceCount:  len(disks),
					Resources:      resources,
					Actions:        []string{"Review disk contents", "Delete unnecessary disks"},
				})
			}
		}
	}

	if category == "all" || category == "network" {
		addresses, err := e.computeClient.ListUnusedAddresses(ctx)
		if err == nil && len(addresses) > 0 {
			totalSavings := float64(len(addresses)) * 7.20
			var resources []string
			for _, addr := range addresses {
				resources = append(resources, addr.Name)
			}

			if totalSavings >= minSavings {
				recommendations = append(recommendations, AggregatedRecommendation{
					ID:             "custom-unused-ips",
					Title:          "Release unused static IP addresses",
					Description:    "Found static IP addresses that are reserved but not in use",
					Category:       "network",
					Priority:       "low",
					MonthlySavings: totalSavings,
					Currency:       "USD",
					Effort:         "low",
					ResourceCount:  len(addresses),
					Resources:      resources,
					Actions:        []string{"Release unused static IPs"},
				})
			}
		}
	}

	return recommendations, nil
}

func summarizeRecommendation(rec gcp.Recommendation) string {
	switch {
	case rec.Category == "compute" && rec.Priority == "critical":
		return "Resize or stop underutilized VM"
	case rec.Category == "compute":
		return "Optimize compute resources"
	case rec.Category == "storage":
		return "Optimize storage configuration"
	case rec.Category == "network":
		return "Optimize network resources"
	default:
		return rec.Description
	}
}

func estimateEffort(rec gcp.Recommendation) string {
	switch {
	case len(rec.Actions) > 3:
		return "high"
	case len(rec.Actions) > 1:
		return "medium"
	default:
		return "low"
	}
}
