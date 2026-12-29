---
title: "Steampipe Table: oci_usage_cost_daily - Query daily OCI costs using SQL"
description: "Query daily Oracle Cloud Infrastructure costs by tenancy, compartment, service and SKU."
---

# Table: oci_usage_cost_daily - Query daily OCI costs using SQL

The [OCI Usage API](https://docs.oracle.com/en-us/iaas/api/#/en/usage/20200107/UsageSummary/RequestSummarizedUsages) reports costs across the tenancy. Each row represents a UTC day, tenancy, compartment, service and SKU. A connection with multiple regions queries the tenancy once.

## Table Usage Guide

The connection needs permission to read usage reports in the tenancy. For example, an IAM policy for a group could grant `Allow group <group_name> to read usage-report in tenancy`.

- By default the table returns the last 30 UTC days, including today. Recent costs may be incomplete.
- Filter on `usage_day` to request a different window of up to 90 days. Each day starts at midnight UTC. Use an inclusive start and an exclusive end to select whole days.
- With only a lower bound, the window runs through today. With only an upper bound, the window covers the 30 days ending at that bound, capped at today.
- Group totals by `currency` to avoid adding amounts in different currencies.

## Examples

### Find the daily cost of each service

```sql+postgres
select
  usage_day,
  service,
  currency,
  sum(computed_amount) as cost
from
  oci_usage_cost_daily
group by
  usage_day, service, currency
order by
  usage_day desc, cost desc;
```

```sql+sqlite
select
  usage_day,
  service,
  currency,
  sum(computed_amount) as cost
from
  oci_usage_cost_daily
group by
  usage_day, service, currency
order by
  usage_day desc, cost desc;
```

### Compare costs by compartment and SKU for the previous seven UTC days

```sql+postgres
select
  compartment_id,
  sku_name,
  currency,
  sum(computed_amount) as cost
from
  oci_usage_cost_daily
where
  usage_day >= date_trunc('day', now(), 'UTC') - interval '168 hours'
  and usage_day < date_trunc('day', now(), 'UTC')
group by
  compartment_id, sku_name, currency
order by
  cost desc;
```

```sql+sqlite
select
  compartment_id,
  sku_name,
  currency,
  sum(computed_amount) as cost
from
  oci_usage_cost_daily
where
  usage_day >= datetime('now', 'start of day', '-7 days')
  and usage_day < datetime('now', 'start of day')
group by
  compartment_id, sku_name, currency
order by
  cost desc;
```
