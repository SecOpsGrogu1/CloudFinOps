package gcp

import (
	"context"
	"fmt"
	"time"

	monitoring "cloud.google.com/go/monitoring/apiv3/v2"
	"cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"google.golang.org/api/iterator"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type MonitoringClient struct {
	projectID string
	client    *monitoring.MetricClient
}

type ResourceMetrics struct {
	ResourceName string
	ResourceType string
	CPUUsage     float64
	MemoryUsage  float64
	NetworkIn    float64
	NetworkOut   float64
	DiskReadOps  float64
	DiskWriteOps float64
}

type MetricSeries struct {
	Timestamp time.Time
	Value     float64
}

func NewMonitoringClient(ctx context.Context, projectID string) (*MonitoringClient, error) {
	client, err := monitoring.NewMetricClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create monitoring client: %w", err)
	}

	return &MonitoringClient{
		projectID: projectID,
		client:    client,
	}, nil
}

func (c *MonitoringClient) Close() error {
	return c.client.Close()
}

func (c *MonitoringClient) GetCPUUtilization(ctx context.Context, instanceName string, days int) (float64, error) {
	return c.getAverageMetric(ctx, instanceName, "compute.googleapis.com/instance/cpu/utilization", days)
}

func (c *MonitoringClient) GetMemoryUtilization(ctx context.Context, instanceName string, days int) (float64, error) {
	return c.getAverageMetric(ctx, instanceName, "agent.googleapis.com/memory/percent_used", days)
}

func (c *MonitoringClient) GetDiskUtilization(ctx context.Context, instanceName string, days int) (float64, error) {
	return c.getAverageMetric(ctx, instanceName, "compute.googleapis.com/instance/disk/read_ops_count", days)
}

func (c *MonitoringClient) GetNetworkUtilization(ctx context.Context, instanceName string, days int) (float64, float64, error) {
	inbound, err := c.getAverageMetric(ctx, instanceName, "compute.googleapis.com/instance/network/received_bytes_count", days)
	if err != nil {
		return 0, 0, err
	}

	outbound, err := c.getAverageMetric(ctx, instanceName, "compute.googleapis.com/instance/network/sent_bytes_count", days)
	if err != nil {
		return 0, 0, err
	}

	return inbound, outbound, nil
}

func (c *MonitoringClient) GetInstanceMetrics(ctx context.Context, instanceName string, days int) (*ResourceMetrics, error) {
	cpu, _ := c.GetCPUUtilization(ctx, instanceName, days)
	memory, _ := c.GetMemoryUtilization(ctx, instanceName, days)
	netIn, netOut, _ := c.GetNetworkUtilization(ctx, instanceName, days)
	diskOps, _ := c.GetDiskUtilization(ctx, instanceName, days)

	return &ResourceMetrics{
		ResourceName: instanceName,
		ResourceType: "compute_instance",
		CPUUsage:     cpu * 100,
		MemoryUsage:  memory,
		NetworkIn:    netIn,
		NetworkOut:   netOut,
		DiskReadOps:  diskOps,
	}, nil
}

func (c *MonitoringClient) getAverageMetric(ctx context.Context, instanceName, metricType string, days int) (float64, error) {
	endTime := time.Now()
	startTime := endTime.AddDate(0, 0, -days)

	req := &monitoringpb.ListTimeSeriesRequest{
		Name: fmt.Sprintf("projects/%s", c.projectID),
		Filter: fmt.Sprintf(`metric.type="%s" AND resource.labels.instance_name="%s"`,
			metricType, instanceName),
		Interval: &monitoringpb.TimeInterval{
			StartTime: timestamppb.New(startTime),
			EndTime:   timestamppb.New(endTime),
		},
		Aggregation: &monitoringpb.Aggregation{
			AlignmentPeriod:    durationpb.New(24 * time.Hour),
			PerSeriesAligner:   monitoringpb.Aggregation_ALIGN_MEAN,
			CrossSeriesReducer: monitoringpb.Aggregation_REDUCE_MEAN,
		},
		View: monitoringpb.ListTimeSeriesRequest_FULL,
	}

	it := c.client.ListTimeSeries(ctx, req)
	var sum float64
	var count int

	for {
		ts, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("failed to get time series: %w", err)
		}

		for _, point := range ts.Points {
			sum += point.Value.GetDoubleValue()
			count++
		}
	}

	if count == 0 {
		return 0, nil
	}

	return sum / float64(count), nil
}

func (c *MonitoringClient) GetMetricTimeSeries(ctx context.Context, instanceName, metricType string, days int) ([]MetricSeries, error) {
	endTime := time.Now()
	startTime := endTime.AddDate(0, 0, -days)

	req := &monitoringpb.ListTimeSeriesRequest{
		Name: fmt.Sprintf("projects/%s", c.projectID),
		Filter: fmt.Sprintf(`metric.type="%s" AND resource.labels.instance_name="%s"`,
			metricType, instanceName),
		Interval: &monitoringpb.TimeInterval{
			StartTime: timestamppb.New(startTime),
			EndTime:   timestamppb.New(endTime),
		},
		Aggregation: &monitoringpb.Aggregation{
			AlignmentPeriod:  durationpb.New(1 * time.Hour),
			PerSeriesAligner: monitoringpb.Aggregation_ALIGN_MEAN,
		},
		View: monitoringpb.ListTimeSeriesRequest_FULL,
	}

	var series []MetricSeries
	it := c.client.ListTimeSeries(ctx, req)

	for {
		ts, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get time series: %w", err)
		}

		for _, point := range ts.Points {
			series = append(series, MetricSeries{
				Timestamp: point.Interval.EndTime.AsTime(),
				Value:     point.Value.GetDoubleValue(),
			})
		}
	}

	return series, nil
}

func (c *MonitoringClient) IsInstanceIdle(ctx context.Context, instanceName string, days int, cpuThreshold float64) (bool, error) {
	cpuUsage, err := c.GetCPUUtilization(ctx, instanceName, days)
	if err != nil {
		return false, err
	}

	return cpuUsage < cpuThreshold, nil
}
