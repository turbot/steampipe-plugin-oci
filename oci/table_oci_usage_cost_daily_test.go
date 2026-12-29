package oci

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/usageapi"
	"github.com/turbot/steampipe-plugin-sdk/v6/grpc/proto"
	"github.com/turbot/steampipe-plugin-sdk/v6/plugin"
	"github.com/turbot/steampipe-plugin-sdk/v6/plugin/quals"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestUsageCostWindow(t *testing.T) {
	const day = 24 * time.Hour
	today := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	now := today.Add(21 * time.Hour).In(time.FixedZone("UTC+5", 5*3600))
	yesterday := today.Add(-day)
	tomorrow := today.Add(day)
	bound := func(op string, value time.Time) *quals.Qual {
		return &quals.Qual{Operator: op, Value: proto.NewQualValue(timestamppb.New(value))}
	}

	for _, tc := range []struct {
		name       string
		bounds     quals.QualSlice
		start, end time.Time
	}{
		{"default", nil, tomorrow.Add(-30 * day), tomorrow},
		{"single day", quals.QualSlice{bound("=", yesterday)}, yesterday, today},
		{"lower only", quals.QualSlice{bound(">=", yesterday)}, yesterday, tomorrow},
		{"upper only", quals.QualSlice{bound("<", today)}, today.Add(-30 * day), today},
		{"inclusive end", quals.QualSlice{bound(">", yesterday), bound("<=", today)}, today, tomorrow},
		{"partial days", quals.QualSlice{bound(">=", yesterday.Add(time.Hour)), bound("<", now)}, today, tomorrow},
		{"empty", quals.QualSlice{bound(">=", today), bound("<", today)}, today, today},
		{"future end", quals.QualSlice{bound("<", tomorrow.Add(day)), bound(">=", today)}, today, tomorrow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var filter *plugin.KeyColumnQuals
			if tc.bounds != nil {
				filter = &plugin.KeyColumnQuals{Quals: tc.bounds}
			}
			start, end := usageCostWindow(filter, now)
			if !start.Equal(tc.start) || !end.Equal(tc.end) {
				t.Fatalf("got [%s, %s), want [%s, %s)", start, end, tc.start, tc.end)
			}
		})
	}
}

type usageCostStub struct {
	calls int
	err   error
}

func (s *usageCostStub) RequestSummarizedUsages(_ context.Context, req usageapi.RequestSummarizedUsagesRequest) (usageapi.RequestSummarizedUsagesResponse, error) {
	s.calls++
	resp := usageapi.RequestSummarizedUsagesResponse{}
	if s.calls == 1 {
		resp.OpcNextPage = common.String("next")
	} else if req.Page == nil || *req.Page != "next" {
		return resp, errors.New("missing page token")
	} else if s.err != nil {
		return resp, s.err
	}
	resp.Items = []usageapi.UsageSummary{{}}
	return resp, nil
}

func TestStreamUsageCosts(t *testing.T) {
	pageError := errors.New("second page failed")
	for _, tc := range []struct {
		name               string
		limit, calls, rows int
		err                error
	}{
		{"all pages", 10, 2, 2, nil},
		{"limit", 1, 1, 1, nil},
		{"page error", 10, 2, 1, pageError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &usageCostStub{err: tc.err}
			rows := 0
			err := streamUsageCosts(context.Background(), client, usageapi.RequestSummarizedUsagesRequest{}, func(usageapi.UsageSummary) bool {
				rows++
				return rows < tc.limit
			})
			if err != tc.err || client.calls != tc.calls || rows != tc.rows {
				t.Fatalf("got %d calls, %d rows, error %v", client.calls, rows, err)
			}
		})
	}
}
