package gcp

import (
	"context"
	"fmt"
	"strings"

	compute "cloud.google.com/go/compute/apiv1"
	"cloud.google.com/go/compute/apiv1/computepb"
	"google.golang.org/api/iterator"
)

type ComputeClient struct {
	projectID       string
	instancesClient *compute.InstancesClient
	disksClient     *compute.DisksClient
	addressClient   *compute.AddressesClient
	snapshotClient  *compute.SnapshotsClient
}

type VMInstance struct {
	Name        string
	Zone        string
	MachineType string
	Status      string
	CPUs        int64
	MemoryMB    int64
	Labels      map[string]string
	Created     string
}

type Disk struct {
	Name       string
	Zone       string
	SizeGB     int64
	Type       string
	Status     string
	Users      []string
	IsAttached bool
	Created    string
}

type IPAddress struct {
	Name    string
	Region  string
	Address string
	Status  string
	Users   []string
	InUse   bool
}

type Snapshot struct {
	Name       string
	SizeGB     int64
	SourceDisk string
	Status     string
	Created    string
	Age        int
}

func NewComputeClient(ctx context.Context, projectID string) (*ComputeClient, error) {
	instancesClient, err := compute.NewInstancesRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create instances client: %w", err)
	}

	disksClient, err := compute.NewDisksRESTClient(ctx)
	if err != nil {
		instancesClient.Close()
		return nil, fmt.Errorf("failed to create disks client: %w", err)
	}

	addressClient, err := compute.NewAddressesRESTClient(ctx)
	if err != nil {
		instancesClient.Close()
		disksClient.Close()
		return nil, fmt.Errorf("failed to create address client: %w", err)
	}

	snapshotClient, err := compute.NewSnapshotsRESTClient(ctx)
	if err != nil {
		instancesClient.Close()
		disksClient.Close()
		addressClient.Close()
		return nil, fmt.Errorf("failed to create snapshot client: %w", err)
	}

	return &ComputeClient{
		projectID:       projectID,
		instancesClient: instancesClient,
		disksClient:     disksClient,
		addressClient:   addressClient,
		snapshotClient:  snapshotClient,
	}, nil
}

func (c *ComputeClient) Close() error {
	var errs []error
	if err := c.instancesClient.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := c.disksClient.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := c.addressClient.Close(); err != nil {
		errs = append(errs, err)
	}
	if err := c.snapshotClient.Close(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return fmt.Errorf("errors closing clients: %v", errs)
	}
	return nil
}

func (c *ComputeClient) ListInstances(ctx context.Context) ([]VMInstance, error) {
	req := &computepb.AggregatedListInstancesRequest{
		Project: c.projectID,
	}

	var instances []VMInstance
	it := c.instancesClient.AggregatedList(ctx, req)

	for {
		pair, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list instances: %w", err)
		}

		if pair.Value.Instances == nil {
			continue
		}

		for _, inst := range pair.Value.Instances {
			zone := extractZoneFromURL(inst.GetZone())
			machineType := extractMachineType(inst.GetMachineType())

			instances = append(instances, VMInstance{
				Name:        inst.GetName(),
				Zone:        zone,
				MachineType: machineType,
				Status:      inst.GetStatus(),
				Labels:      inst.GetLabels(),
				Created:     inst.GetCreationTimestamp(),
			})
		}
	}

	return instances, nil
}

func (c *ComputeClient) ListDisks(ctx context.Context) ([]Disk, error) {
	req := &computepb.AggregatedListDisksRequest{
		Project: c.projectID,
	}

	var disks []Disk
	it := c.disksClient.AggregatedList(ctx, req)

	for {
		pair, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list disks: %w", err)
		}

		if pair.Value.Disks == nil {
			continue
		}

		for _, disk := range pair.Value.Disks {
			zone := extractZoneFromURL(disk.GetZone())
			diskType := extractDiskType(disk.GetType())

			disks = append(disks, Disk{
				Name:       disk.GetName(),
				Zone:       zone,
				SizeGB:     disk.GetSizeGb(),
				Type:       diskType,
				Status:     disk.GetStatus(),
				Users:      disk.GetUsers(),
				IsAttached: len(disk.GetUsers()) > 0,
				Created:    disk.GetCreationTimestamp(),
			})
		}
	}

	return disks, nil
}

func (c *ComputeClient) ListUnattachedDisks(ctx context.Context) ([]Disk, error) {
	allDisks, err := c.ListDisks(ctx)
	if err != nil {
		return nil, err
	}

	var unattached []Disk
	for _, disk := range allDisks {
		if !disk.IsAttached {
			unattached = append(unattached, disk)
		}
	}

	return unattached, nil
}

func (c *ComputeClient) ListAddresses(ctx context.Context) ([]IPAddress, error) {
	req := &computepb.AggregatedListAddressesRequest{
		Project: c.projectID,
	}

	var addresses []IPAddress
	it := c.addressClient.AggregatedList(ctx, req)

	for {
		pair, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list addresses: %w", err)
		}

		if pair.Value.Addresses == nil {
			continue
		}

		for _, addr := range pair.Value.Addresses {
			region := extractRegionFromURL(addr.GetRegion())

			addresses = append(addresses, IPAddress{
				Name:    addr.GetName(),
				Region:  region,
				Address: addr.GetAddress(),
				Status:  addr.GetStatus(),
				Users:   addr.GetUsers(),
				InUse:   len(addr.GetUsers()) > 0,
			})
		}
	}

	return addresses, nil
}

func (c *ComputeClient) ListUnusedAddresses(ctx context.Context) ([]IPAddress, error) {
	allAddresses, err := c.ListAddresses(ctx)
	if err != nil {
		return nil, err
	}

	var unused []IPAddress
	for _, addr := range allAddresses {
		if !addr.InUse && addr.Status == "RESERVED" {
			unused = append(unused, addr)
		}
	}

	return unused, nil
}

func (c *ComputeClient) ListSnapshots(ctx context.Context) ([]Snapshot, error) {
	req := &computepb.ListSnapshotsRequest{
		Project: c.projectID,
	}

	var snapshots []Snapshot
	it := c.snapshotClient.List(ctx, req)

	for {
		snap, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to list snapshots: %w", err)
		}

		snapshots = append(snapshots, Snapshot{
			Name:       snap.GetName(),
			SizeGB:     snap.GetStorageBytes() / (1024 * 1024 * 1024),
			SourceDisk: extractDiskName(snap.GetSourceDisk()),
			Status:     snap.GetStatus(),
			Created:    snap.GetCreationTimestamp(),
		})
	}

	return snapshots, nil
}

func (c *ComputeClient) GetInstance(ctx context.Context, zone, name string) (*VMInstance, error) {
	req := &computepb.GetInstanceRequest{
		Project:  c.projectID,
		Zone:     zone,
		Instance: name,
	}

	inst, err := c.instancesClient.Get(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance: %w", err)
	}

	return &VMInstance{
		Name:        inst.GetName(),
		Zone:        zone,
		MachineType: extractMachineType(inst.GetMachineType()),
		Status:      inst.GetStatus(),
		Labels:      inst.GetLabels(),
		Created:     inst.GetCreationTimestamp(),
	}, nil
}

func extractZoneFromURL(url string) string {
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return url
}

func extractRegionFromURL(url string) string {
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return url
}

func extractMachineType(url string) string {
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return url
}

func extractDiskType(url string) string {
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return url
}

func extractDiskName(url string) string {
	parts := strings.Split(url, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return url
}
