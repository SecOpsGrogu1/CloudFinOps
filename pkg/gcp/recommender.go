package gcp

import (
	"context"
	"fmt"
	"strings"

	recommender "cloud.google.com/go/recommender/apiv1"
	"cloud.google.com/go/recommender/apiv1/recommenderpb"
	"google.golang.org/api/iterator"
)

type RecommenderClient struct {
	projectID string
	client    *recommender.Client
}

type Recommendation struct {
	ID              string
	Name            string
	Description     string
	Category        string
	Impact          string
	MonthlySavings  float64
	Currency        string
	Priority        string
	State           string
	ResourceType    string
	ResourceName    string
	Actions         []RecommendedAction
	AssociatedInsights []string
}

type RecommendedAction struct {
	ActionType  string
	Description string
	Path        string
	Value       string
}

type ApplyResult struct {
	Applied      bool
	Description  string
	Instructions string
}

var recommenderTypes = map[string][]string{
	"compute": {
		"google.compute.instance.MachineTypeRecommender",
		"google.compute.instance.IdleResourceRecommender",
		"google.compute.disk.IdleResourceRecommender",
		"google.compute.address.IdleResourceRecommender",
		"google.compute.commitment.UsageCommitmentRecommender",
	},
	"storage": {
		"google.storage.bucket.BucketLoggingRecommender",
		"google.bigquery.capacityCommitments.Recommender",
	},
	"network": {
		"google.compute.firewall.PolicyRecommender",
	},
	"all": {
		"google.compute.instance.MachineTypeRecommender",
		"google.compute.instance.IdleResourceRecommender",
		"google.compute.disk.IdleResourceRecommender",
		"google.compute.address.IdleResourceRecommender",
		"google.compute.commitment.UsageCommitmentRecommender",
		"google.storage.bucket.BucketLoggingRecommender",
		"google.bigquery.capacityCommitments.Recommender",
		"google.compute.firewall.PolicyRecommender",
	},
}

func NewRecommenderClient(ctx context.Context, projectID string) (*RecommenderClient, error) {
	client, err := recommender.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create recommender client: %w", err)
	}

	return &RecommenderClient{
		projectID: projectID,
		client:    client,
	}, nil
}

func (c *RecommenderClient) Close() error {
	return c.client.Close()
}

func (c *RecommenderClient) ListRecommendations(ctx context.Context, category string) ([]Recommendation, error) {
	types, ok := recommenderTypes[category]
	if !ok {
		types = recommenderTypes["all"]
	}

	var allRecommendations []Recommendation

	locations := []string{"global", "us-central1", "us-east1", "us-west1", "europe-west1", "asia-east1"}

	for _, recType := range types {
		for _, location := range locations {
			recs, err := c.listRecommendationsForType(ctx, recType, location)
			if err != nil {
				continue
			}
			allRecommendations = append(allRecommendations, recs...)
		}
	}

	return allRecommendations, nil
}

func (c *RecommenderClient) listRecommendationsForType(ctx context.Context, recommenderType, location string) ([]Recommendation, error) {
	parent := fmt.Sprintf("projects/%s/locations/%s/recommenders/%s",
		c.projectID, location, recommenderType)

	req := &recommenderpb.ListRecommendationsRequest{
		Parent: parent,
	}

	var recommendations []Recommendation
	it := c.client.ListRecommendations(ctx, req)

	for {
		rec, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}

		var monthlySavings float64
		var currency string
		if impact := rec.GetPrimaryImpact(); impact != nil {
			if costProjection := impact.GetCostProjection(); costProjection != nil {
				if cost := costProjection.GetCost(); cost != nil {
					monthlySavings = float64(cost.Units) + float64(cost.Nanos)/1e9
					monthlySavings = -monthlySavings
					currency = cost.CurrencyCode
				}
			}
		}

		var actions []RecommendedAction
		for _, opGroup := range rec.GetContent().GetOperationGroups() {
			for _, op := range opGroup.GetOperations() {
				actions = append(actions, RecommendedAction{
					ActionType:  op.GetAction(),
					Path:        op.GetPath(),
					Description: fmt.Sprintf("%s %s", op.GetAction(), op.GetResource()),
				})
			}
		}

		category := inferCategory(recommenderType)
		priority := mapPriority(rec.GetPriority())

		recommendations = append(recommendations, Recommendation{
			ID:             rec.GetName(),
			Name:           rec.GetName(),
			Description:    rec.GetDescription(),
			Category:       category,
			Impact:         rec.GetPrimaryImpact().GetCategory().String(),
			MonthlySavings: monthlySavings,
			Currency:       currency,
			Priority:       priority,
			State:          rec.GetStateInfo().GetState().String(),
			Actions:        actions,
		})
	}

	return recommendations, nil
}

func (c *RecommenderClient) GetRecommendation(ctx context.Context, name string) (*Recommendation, error) {
	req := &recommenderpb.GetRecommendationRequest{
		Name: name,
	}

	rec, err := c.client.GetRecommendation(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get recommendation: %w", err)
	}

	var monthlySavings float64
	var currency string
	if impact := rec.GetPrimaryImpact(); impact != nil {
		if costProjection := impact.GetCostProjection(); costProjection != nil {
			if cost := costProjection.GetCost(); cost != nil {
				monthlySavings = float64(cost.Units) + float64(cost.Nanos)/1e9
				monthlySavings = -monthlySavings
				currency = cost.CurrencyCode
			}
		}
	}

	var actions []RecommendedAction
	for _, opGroup := range rec.GetContent().GetOperationGroups() {
		for _, op := range opGroup.GetOperations() {
			actions = append(actions, RecommendedAction{
				ActionType:  op.GetAction(),
				Path:        op.GetPath(),
				Description: fmt.Sprintf("%s %s", op.GetAction(), op.GetResource()),
			})
		}
	}

	return &Recommendation{
		ID:             rec.GetName(),
		Name:           rec.GetName(),
		Description:    rec.GetDescription(),
		MonthlySavings: monthlySavings,
		Currency:       currency,
		Priority:       mapPriority(rec.GetPriority()),
		State:          rec.GetStateInfo().GetState().String(),
		Actions:        actions,
	}, nil
}

func (c *RecommenderClient) ApplyRecommendation(ctx context.Context, recommendationID string) (*ApplyResult, error) {
	rec, err := c.GetRecommendation(ctx, recommendationID)
	if err != nil {
		return nil, err
	}

	var instructions strings.Builder
	instructions.WriteString(fmt.Sprintf("Recommendation: %s\n\n", rec.Description))
	instructions.WriteString("Required actions:\n")
	for i, action := range rec.Actions {
		instructions.WriteString(fmt.Sprintf("%d. %s\n", i+1, action.Description))
	}
	instructions.WriteString("\nPlease apply these changes manually via the GCP Console or gcloud CLI.")

	return &ApplyResult{
		Applied:      false,
		Description:  rec.Description,
		Instructions: instructions.String(),
	}, nil
}

func (c *RecommenderClient) MarkRecommendationClaimed(ctx context.Context, name string, etag string) error {
	req := &recommenderpb.MarkRecommendationClaimedRequest{
		Name: name,
		Etag: etag,
	}

	_, err := c.client.MarkRecommendationClaimed(ctx, req)
	return err
}

func (c *RecommenderClient) MarkRecommendationSucceeded(ctx context.Context, name string, etag string) error {
	req := &recommenderpb.MarkRecommendationSucceededRequest{
		Name: name,
		Etag: etag,
	}

	_, err := c.client.MarkRecommendationSucceeded(ctx, req)
	return err
}

func inferCategory(recommenderType string) string {
	switch {
	case strings.Contains(recommenderType, "compute"):
		return "compute"
	case strings.Contains(recommenderType, "storage"):
		return "storage"
	case strings.Contains(recommenderType, "bigquery"):
		return "storage"
	case strings.Contains(recommenderType, "firewall"):
		return "network"
	default:
		return "other"
	}
}

func mapPriority(p recommenderpb.Recommendation_Priority) string {
	switch p {
	case recommenderpb.Recommendation_P1:
		return "critical"
	case recommenderpb.Recommendation_P2:
		return "high"
	case recommenderpb.Recommendation_P3:
		return "medium"
	case recommenderpb.Recommendation_P4:
		return "low"
	default:
		return "unknown"
	}
}
