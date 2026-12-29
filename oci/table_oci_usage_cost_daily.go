package oci

import (
	"context"
	"fmt"
	"time"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/usageapi"
	"github.com/turbot/steampipe-plugin-sdk/v6/grpc/proto"
	"github.com/turbot/steampipe-plugin-sdk/v6/plugin"
	"github.com/turbot/steampipe-plugin-sdk/v6/plugin/transform"
)

func tableUsageCostDaily(_ context.Context) *plugin.Table {
	return &plugin.Table{
		Name:        "oci_usage_cost_daily",
		Description: "Daily OCI costs by tenancy, compartment, service and SKU.",
		List: &plugin.ListConfig{
			Hydrate: listUsageCostDaily,
			KeyColumns: []*plugin.KeyColumn{
				{
					Name:       "usage_day",
					Operators:  []string{"=", ">", ">=", "<", "<="},
					Require:    plugin.Optional,
					CacheMatch: "exact",
				},
			},
		},
		Columns: []*plugin.Column{
			{
				Name:        "usage_day",
				Description: "Start of the daily billing interval at midnight UTC.",
				Type:        proto.ColumnType_TIMESTAMP,
				Transform:   transform.FromField("TimeUsageStarted.Time"),
			},
			{
				Name:        "service",
				Description: "The OCI service that incurred the cost.",
				Type:        proto.ColumnType_STRING,
			},
			{
				Name:        "sku_name",
				Description: "The name of the billed product or SKU.",
				Type:        proto.ColumnType_STRING,
				Transform:   transform.FromField("SkuName"),
			},
			{
				Name:        "computed_amount",
				Description: "Cost reported by OCI for this group in the specified currency.",
				Type:        proto.ColumnType_DOUBLE,
			},
			{
				Name:        "currency",
				Description: "The currency of the computed amount.",
				Type:        proto.ColumnType_STRING,
			},
			{
				Name:        "compartment_id",
				Description: ColumnDescriptionCompartment,
				Type:        proto.ColumnType_STRING,
				Transform:   transform.FromField("CompartmentId"),
			},
			{
				Name:        "tenant_id",
				Description: ColumnDescriptionTenantId,
				Type:        proto.ColumnType_STRING,
				Transform:   transform.FromField("TenantId"),
			},
		},
	}
}

func listUsageCostDaily(ctx context.Context, d *plugin.QueryData, _ *plugin.HydrateData) (interface{}, error) {
	start, end := usageCostWindow(d.Quals["usage_day"], time.Now())
	if !start.Before(end) {
		return nil, nil
	}
	if end.Sub(start) > 90*24*time.Hour {
		return nil, fmt.Errorf("OCI daily cost queries support at most 90 days; narrow the usage_day range")
	}

	sess, err := usageAPIService(ctx, d)
	if err != nil {
		return nil, err
	}
	request := usageapi.RequestSummarizedUsagesRequest{
		RequestSummarizedUsagesDetails: usageapi.RequestSummarizedUsagesDetails{
			TenantId:         &sess.TenancyID,
			TimeUsageStarted: &common.SDKTime{Time: start},
			TimeUsageEnded:   &common.SDKTime{Time: end},
			QueryType:        usageapi.RequestSummarizedUsagesDetailsQueryTypeCost,
			Granularity:      usageapi.RequestSummarizedUsagesDetailsGranularityDaily,
			GroupBy:          []string{"tenantId", "compartmentId", "service", "skuName"},
			CompartmentDepth: common.Float32(6),
		},
		RequestMetadata: common.RequestMetadata{RetryPolicy: getDefaultRetryPolicy(d.Connection)},
	}

	err = streamUsageCosts(ctx, sess.UsageAPIClient, request, func(item usageapi.UsageSummary) bool {
		d.StreamListItem(ctx, item)
		return d.RowsRemaining(ctx) != 0
	})
	return nil, err
}

// OCI accepts [start, end) in whole UTC days. Only midnight timestamps occur
// in usage_day, so both sides of a non-midnight bound round up to the next day.
func usageCostWindow(filter *plugin.KeyColumnQuals, now time.Time) (time.Time, time.Time) {
	const day = 24 * time.Hour
	end := now.UTC().Truncate(day).Add(day)
	var start time.Time
	if filter != nil {
		for _, q := range filter.Quals {
			ts := q.Value.GetTimestampValue()
			if ts == nil {
				continue
			}
			t := ts.AsTime()
			midnight := t.Truncate(day)
			ceil := midnight
			if t.After(midnight) {
				ceil = midnight.Add(day)
			}
			switch q.Operator {
			case "=":
				if !t.Equal(midnight) {
					return t, t
				}
				if t.After(start) {
					start = t
				}
				if t.Add(day).Before(end) {
					end = t.Add(day)
				}
			case ">", ">=":
				if q.Operator == ">" {
					ceil = midnight.Add(day)
				}
				if ceil.After(start) {
					start = ceil
				}
			case "<", "<=":
				if q.Operator == "<=" {
					ceil = midnight.Add(day)
				}
				if ceil.Before(end) {
					end = ceil
				}
			}
		}
	}
	if start.IsZero() {
		start = end.Add(-30 * day)
	}
	return start, end
}

type usageCostClient interface {
	RequestSummarizedUsages(context.Context, usageapi.RequestSummarizedUsagesRequest) (usageapi.RequestSummarizedUsagesResponse, error)
}

func streamUsageCosts(ctx context.Context, client usageCostClient, request usageapi.RequestSummarizedUsagesRequest, emit func(usageapi.UsageSummary) bool) error {
	seen := make(map[string]bool)
	for {
		response, err := client.RequestSummarizedUsages(ctx, request)
		if err != nil {
			return err
		}
		for _, item := range response.Items {
			if !emit(item) {
				return nil
			}
		}
		next := response.OpcNextPage
		if next == nil || *next == "" {
			return nil
		}
		if seen[*next] {
			return fmt.Errorf("OCI Usage API returned a repeated page token")
		}
		seen[*next] = true
		request.Page = next
	}
}
