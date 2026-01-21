package analyzer

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudfinops/cloudfinops/pkg/gcp"
)

type ResourceAnalyzer struct {
	computeClient    *gcp.ComputeClient
	monitoringClient *gcp.MonitoringClient
}

type UnusedResource struct {
	Type           string
	Name           string
	Zone           string
	Details        string
	EstimatedCost  float64
	LastUsed       time.Time
	Recommendation string
}

type IdleResource struct {
	Type         string
	Name         string
	Zone         string
	CPUUsage     float64
	MemoryUsage  float64
	IdleDays     int
	MonthlyCost  float64
	Recommendation string
}

type RightsizeRecommendation struct {
	ResourceType    string
	ResourceName    string
	Zone            string
	CurrentConfig   string
	RecommendedConfig string
	CurrentCost     float64
	ProjectedCost   float64
	MonthlySavings  float64
	Reason          string
}

func NewResourceAnalyzer(computeClient *gcp.ComputeClient) *ResourceAnalyzer {
	return &ResourceAnalyzer{
		computeClient: computeClient,
	}
}

func (a *ResourceAnalyzer) SetMonitoringClient(client *gcp.MonitoringClient) {
	a.monitoringClient = client
}

func (a *ResourceAnalyzer) FindUnusedResources(ctx context.Context, resourceType string) ([]UnusedResource, error) {
	var unused []UnusedResource

	if resourceType == "all" || resourceType == "storage" {
		disks, err := a.findUnusedDisks(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to find unused disks: %w", err)
		}
		unused = append(unused, disks...)
	}

	if resourceType == "all" || resourceType == "network" {
		ips, err := a.findUnusedIPs(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to find unused IPs: %w", err)
		}
		unused = append(unused, ips...)
	}

	if resourceType == "all" || resourceType == "storage" {
		snapshots, err := a.findOldSnapshots(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to find old snapshots: %w", err)
		}
		unused = append(unused, snapshots...)
	}

	return unused, nil
}

func (a *ResourceAnalyzer) findUnusedDisks(ctx context.Context) ([]UnusedResource, error) {
	disks, err := a.computeClient.ListUnattachedDisks(ctx)
	if err != nil {
		return nil, err
	}

	var unused []UnusedResource
	for _, disk := range disks {
		monthlyCost := estimateDiskCost(disk.SizeGB, disk.Type)

		unused = append(unused, UnusedResource{
			Type:           "Persistent Disk",
			Name:           disk.Name,
			Zone:           disk.Zone,
			Details:        fmt.Sprintf("%dGB %s", disk.SizeGB, disk.Type),
			EstimatedCost:  monthlyCost,
			Recommendation: "Delete if no longer needed, or attach to an instance",
		})
	}

	return unused, nil
}

func (a *ResourceAnalyzer) findUnusedIPs(ctx context.Context) ([]UnusedResource, error) {
	addresses, err := a.computeClient.ListUnusedAddresses(ctx)
	if err != nil {
		return nil, err
	}

	var unused []UnusedResource
	for _, addr := range addresses {
		unused = append(unused, UnusedResource{
			Type:           "Static IP Address",
			Name:           addr.Name,
			Zone:           addr.Region,
			Details:        addr.Address,
			EstimatedCost:  7.20,
			Recommendation: "Release if no longer needed",
		})
	}

	return unused, nil
}

func (a *ResourceAnalyzer) findOldSnapshots(ctx context.Context) ([]UnusedResource, error) {
	snapshots, err := a.computeClient.ListSnapshots(ctx)
	if err != nil {
		return nil, err
	}

	var unused []UnusedResource
	thirtyDaysAgo := time.Now().AddDate(0, 0, -30)

	for _, snap := range snapshots {
		created, err := time.Parse(time.RFC3339, snap.Created)
		if err != nil {
			continue
		}

		if created.Before(thirtyDaysAgo) {
			monthlyCost := float64(snap.SizeGB) * 0.026

			unused = append(unused, UnusedResource{
				Type:           "Snapshot",
				Name:           snap.Name,
				Zone:           "global",
				Details:        fmt.Sprintf("%dGB, from %s", snap.SizeGB, snap.SourceDisk),
				EstimatedCost:  monthlyCost,
				LastUsed:       created,
				Recommendation: "Review and delete if no longer needed for recovery",
			})
		}
	}

	return unused, nil
}

func (a *ResourceAnalyzer) FindIdleResources(ctx context.Context, resourceType string, idleDays int) ([]IdleResource, error) {
	if a.monitoringClient == nil {
		return nil, fmt.Errorf("monitoring client not set")
	}

	var idle []IdleResource

	if resourceType == "all" || resourceType == "compute" {
		instances, err := a.computeClient.ListInstances(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list instances: %w", err)
		}

		for _, inst := range instances {
			if inst.Status != "RUNNING" {
				continue
			}

			metrics, err := a.monitoringClient.GetInstanceMetrics(ctx, inst.Name, idleDays)
			if err != nil {
				continue
			}

			if metrics.CPUUsage < 5 {
				idle = append(idle, IdleResource{
					Type:         "VM Instance",
					Name:         inst.Name,
					Zone:         inst.Zone,
					CPUUsage:     metrics.CPUUsage,
					MemoryUsage:  metrics.MemoryUsage,
					IdleDays:     idleDays,
					MonthlyCost:  estimateVMCost(inst.MachineType),
					Recommendation: "Consider stopping or deleting this instance",
				})
			}
		}
	}

	return idle, nil
}

func (a *ResourceAnalyzer) GetRightsizingRecommendations(ctx context.Context, resourceType string) ([]RightsizeRecommendation, error) {
	if a.monitoringClient == nil {
		return nil, fmt.Errorf("monitoring client not set")
	}

	var recommendations []RightsizeRecommendation

	if resourceType == "all" || resourceType == "compute" {
		instances, err := a.computeClient.ListInstances(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list instances: %w", err)
		}

		for _, inst := range instances {
			if inst.Status != "RUNNING" {
				continue
			}

			metrics, err := a.monitoringClient.GetInstanceMetrics(ctx, inst.Name, 14)
			if err != nil {
				continue
			}

			if metrics.CPUUsage < 30 {
				currentCost := estimateVMCost(inst.MachineType)
				recommendedType := getSmallerMachineType(inst.MachineType)
				projectedCost := estimateVMCost(recommendedType)

				if recommendedType != inst.MachineType {
					recommendations = append(recommendations, RightsizeRecommendation{
						ResourceType:      "VM Instance",
						ResourceName:      inst.Name,
						Zone:              inst.Zone,
						CurrentConfig:     inst.MachineType,
						RecommendedConfig: recommendedType,
						CurrentCost:       currentCost,
						ProjectedCost:     projectedCost,
						MonthlySavings:    currentCost - projectedCost,
						Reason:            fmt.Sprintf("Average CPU utilization: %.1f%%", metrics.CPUUsage),
					})
				}
			}
		}
	}

	return recommendations, nil
}

func estimateDiskCost(sizeGB int64, diskType string) float64 {
	pricePerGB := 0.04
	if diskType == "pd-ssd" {
		pricePerGB = 0.17
	} else if diskType == "pd-balanced" {
		pricePerGB = 0.10
	}
	return float64(sizeGB) * pricePerGB
}

func estimateVMCost(machineType string) float64 {
	prices := map[string]float64{
		"e2-micro":     6.11,
		"e2-small":     12.23,
		"e2-medium":    24.46,
		"e2-standard-2": 48.92,
		"e2-standard-4": 97.83,
		"e2-standard-8": 195.67,
		"n1-standard-1": 24.27,
		"n1-standard-2": 48.55,
		"n1-standard-4": 97.09,
		"n1-standard-8": 194.18,
		"n2-standard-2": 56.52,
		"n2-standard-4": 113.03,
		"n2-standard-8": 226.06,
	}

	if price, ok := prices[machineType]; ok {
		return price
	}
	return 50.0
}

func getSmallerMachineType(current string) string {
	downsizes := map[string]string{
		"e2-standard-8":  "e2-standard-4",
		"e2-standard-4":  "e2-standard-2",
		"e2-standard-2":  "e2-medium",
		"e2-medium":      "e2-small",
		"e2-small":       "e2-micro",
		"n1-standard-8":  "n1-standard-4",
		"n1-standard-4":  "n1-standard-2",
		"n1-standard-2":  "n1-standard-1",
		"n2-standard-8":  "n2-standard-4",
		"n2-standard-4":  "n2-standard-2",
	}

	if smaller, ok := downsizes[current]; ok {
		return smaller
	}
	return current
}
