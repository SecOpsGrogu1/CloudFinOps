# CloudFinOps

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![GCP](https://img.shields.io/badge/GCP-FinOps-4285F4?style=flat&logo=google-cloud)](https://cloud.google.com/)

A powerful CLI tool for Google Cloud Platform cost optimization and financial operations. Analyze spending, detect unused resources, get rightsizing recommendations, and manage budgets - all from your terminal.

## Features

- **Cost Analysis** - Detailed breakdown of cloud spending by service, SKU, region, or labels
- **Trend Detection** - Identify spending patterns and forecast monthly costs
- **Anomaly Detection** - Automatically detect unusual spending spikes
- **Unused Resource Finder** - Find unattached disks, unused IPs, and orphaned snapshots
- **Idle Resource Detection** - Identify VMs with consistently low utilization
- **Rightsizing Recommendations** - Get suggestions to downsize over-provisioned resources
- **Budget Management** - Create, monitor, and forecast budget consumption
- **Multiple Output Formats** - Table, JSON, or CSV output for easy integration

## Installation

### From Source

```bash
git clone https://github.com/cloudfinops/cloudfinops.git
cd cloudfinops
go build -o cloudfinops ./cmd/cloudfinops
sudo mv cloudfinops /usr/local/bin/
```

### Using Go Install

```bash
go install github.com/cloudfinops/cloudfinops/cmd/cloudfinops@latest
```

## Prerequisites

1. **GCP Authentication** - Ensure you have authenticated with GCP:
   ```bash
   gcloud auth application-default login
   ```

2. **Required APIs** - Enable the following APIs in your GCP project:
   - BigQuery API
   - Compute Engine API
   - Cloud Monitoring API
   - Cloud Billing API
   - Recommender API

3. **Billing Export** - Set up billing export to BigQuery:
   - Go to Billing > Billing export in GCP Console
   - Configure BigQuery dataset for detailed billing data

## Configuration

Create a config file at `~/.cloudfinops.yaml`:

```yaml
project: "your-project-id"
billing_account: "XXXXXX-XXXXXX-XXXXXX"
billing_dataset: "billing_export"
billing_table: "gcp_billing_export_v1"
output: "table"
default_days: 30
```

Or use environment variables:
```bash
export CLOUDFINOPS_PROJECT="your-project-id"
export CLOUDFINOPS_BILLING_ACCOUNT="XXXXXX-XXXXXX-XXXXXX"
```

## Usage

### Cost Analysis

```bash
# Get cost summary for the last 30 days
cloudfinops cost summary -p your-project-id

# Cost breakdown by service
cloudfinops cost breakdown -p your-project-id --group-by service

# Cost breakdown by region
cloudfinops cost breakdown -p your-project-id --group-by region -d 60

# Analyze cost trends
cloudfinops cost trend -p your-project-id -d 90

# Detect cost anomalies
cloudfinops cost anomaly -p your-project-id --threshold 2.5
```

### Resource Optimization

```bash
# Find unused resources (disks, IPs, snapshots)
cloudfinops resources unused -p your-project-id

# Find idle VMs with low utilization
cloudfinops resources idle -p your-project-id --idle-days 14

# Get rightsizing recommendations
cloudfinops resources rightsize -p your-project-id
```

### Recommendations

```bash
# Get all cost optimization recommendations
cloudfinops recommend -p your-project-id

# Filter by category
cloudfinops recommend -p your-project-id --category compute

# Only show recommendations with significant savings
cloudfinops recommend -p your-project-id --min-savings 50

# Export recommendations to file
cloudfinops recommend export -p your-project-id -o json
```

### Budget Management

```bash
# List all budgets
cloudfinops budget list -p your-project-id

# Check budget status with visual progress
cloudfinops budget status -p your-project-id

# Create a new budget
cloudfinops budget create -p your-project-id --name "monthly-limit" --amount 1000 --alerts 50,80,100

# Forecast budget consumption
cloudfinops budget forecast -p your-project-id
```

### Output Formats

```bash
# Table output (default)
cloudfinops cost summary -p your-project-id -o table

# JSON output for scripting
cloudfinops cost summary -p your-project-id -o json

# CSV output for spreadsheets
cloudfinops cost breakdown -p your-project-id -o csv > costs.csv
```

## Example Output

```
📊 Cost Summary for my-project
   Period: 2024-01-01 to 2024-01-31

   Total Cost:        $1,234.56 USD
   Daily Average:     $39.82
   Projected Month:   $1,234.56
   Change from Prior: 📈 12.5%

   Top Services:
   SERVICE                         COST       % OF TOTAL
   Compute Engine                  $567.89    46.0%
   Cloud Storage                   $234.56    19.0%
   BigQuery                        $123.45    10.0%
   Cloud SQL                       $98.76     8.0%
   Networking                      $87.65     7.1%
```

## Required IAM Permissions

The service account or user running CloudFinOps needs the following roles:

- `roles/bigquery.dataViewer` - Read billing data from BigQuery
- `roles/compute.viewer` - List compute resources
- `roles/monitoring.viewer` - Access monitoring metrics
- `roles/billing.viewer` - View billing account information
- `roles/recommender.viewer` - Access optimization recommendations

## Architecture

```
cloudfinops/
├── cmd/cloudfinops/       # CLI entry point and commands
│   └── cmd/
│       ├── root.go        # Root command setup
│       ├── cost.go        # Cost analysis commands
│       ├── resources.go   # Resource optimization commands
│       ├── budget.go      # Budget management commands
│       └── recommend.go   # Recommendation commands
├── pkg/
│   ├── gcp/               # GCP API clients
│   │   ├── billing.go     # BigQuery billing data
│   │   ├── compute.go     # Compute Engine resources
│   │   ├── monitoring.go  # Cloud Monitoring metrics
│   │   ├── budget.go      # Budget management
│   │   └── recommender.go # Recommender API
│   ├── analyzer/          # Analysis logic
│   │   ├── resources.go   # Resource analysis
│   │   └── recommendations.go
│   └── reporter/          # Output formatting
│       └── reporter.go    # Table/JSON/CSV output
└── internal/config/       # Configuration management
```

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request. For major changes, please open an issue first to discuss what you would like to change.

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Acknowledgments

- Built with [Cobra](https://github.com/spf13/cobra) for CLI framework
- Uses [Google Cloud Go SDK](https://github.com/googleapis/google-cloud-go) for GCP integration
- Table formatting by [tablewriter](https://github.com/olekukonko/tablewriter)
