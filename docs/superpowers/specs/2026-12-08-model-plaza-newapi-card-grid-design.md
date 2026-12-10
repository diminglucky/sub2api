# Model Plaza New API-Style Card Grid Design

Date: 2026-12-08
Status: Approved direction, pending user spec review

## Context

Sub2API currently presents the model plaza as a group-first page. Each group is a section and its models are rendered in a dense pricing table. New API presents a model-first page with a filter sidebar, a model card grid, a compact table mode, and model-level performance signals.

The desired outcome is to adopt the stronger New API information architecture and interaction model while preserving Sub2API's existing group, subscription, user-rate, and billing semantics.

## Goals

- Replace the primary model plaza experience with a model-first card grid.
- Keep existing `/api/v1/model-plaza` visibility and pricing behavior.
- Preserve full group-level pricing details in a model detail drawer.
- Show real model performance from the existing Channel Monitor V2 aggregation.
- Support search, group/platform/billing-type/rate filters, pricing sort, token unit switching, and card/table views.
- Work on desktop and mobile, in standalone and embedded layouts.
- Avoid fabricated metrics, new monitoring writes, or a database migration.

## Non-Goals

- Replacing the backend model plaza with New API's `/api/pricing` schema.
- Adding model tags, capability filters, or model metadata that Sub2API does not currently have.
- Creating synthetic throughput (`tokens/s`).
- Adding a separate public monitoring service.
- Reworking billing, channel routing, or subscription logic.

## UX Design

### Page structure

1. Public navigation / embedded app layout remains in place.
2. Hero area contains the model plaza title, short description, current model count, and a prominent search field.
3. Main content uses a two-column desktop layout:
   - Sticky left filter sidebar.
   - Right content area with toolbar and model grid.
4. On mobile, filters move into a left-side drawer and the grid becomes one column.
5. The existing global Markdown pricing description remains visible below the hero or above the grid.

### Filter sidebar

Initial facets, limited to data that already exists:

- Group: all, individual group names, display effective rate.
- Platform/provider: all concrete platforms present in visible groups.
- Billing type: all, token-based, per-request, image.
- Rate: all and effective rate values.

Facet options are derived from the visible group data. Selecting a group changes the card pricing shown to that group's price. Without a group selection, cards show the lowest visible paid price and indicate additional groups.

### Toolbar

- Filtered model count / total model count.
- Token unit toggle: `/1M`, `/1K`.
- Sort menu:
  - Recommended: server/default model order, followed by name.
  - Input price ascending/descending.
  - Output price ascending/descending.
  - Success rate descending.
  - TTFT P50 ascending.
- View toggle: cards and table.
- Mobile filter button with active-filter count.

### Model card

Each card contains:

- Provider icon or stable initial fallback.
- Model name and copy-model-ID action.
- Provider/platform display name.
- Billing-type badge.
- Description if available; otherwise a deterministic provider/model category label derived from existing platform and pricing data.
- Paid price summary for input, output, and cache, using the selected group when present and the cheapest visible group otherwise.
- Official reference price summary only if already present in the existing response.
- Up to three group chips with rate information.
- Billing/endpoint chips only when they can be derived from existing platform data.
- Performance row:
  - Availability percentage.
  - P50 TTFT in milliseconds.
  - P50 duration in milliseconds.
  - "No data" per metric when the monitor has no samples.
- "Details" action opening the detail drawer.

### Model detail drawer

The drawer is keyed by `platform + model name` and contains:

- Model identity, platform, billing type, and copy action.
- Performance summary for the same fixed monitoring window used by the cards.
- Group selector chips.
- Existing group pricing table for the selected group, preserving:
  - paid and official input/output/cache prices,
  - long-context tiers,
  - time-based pricing,
  - peak-rate notes,
  - image/video independent multipliers,
  - subscription/exclusive badges.
- Empty state when no visible group contains the model.

### Table mode

A compact model-first table replaces the card grid when selected:

- Model
- Platform
- Billing type
- Paid input/output/cache
- Groups
- Availability
- P50 TTFT
- P50 duration
- Details action

The existing group pricing table remains exclusive to the detail drawer.

## Backend/API Design

### Compatibility

Keep the existing `/api/v1/model-plaza` response fields unchanged:

- `description`
- `groups[]`
- all existing model and pricing fields inside each group

Add an optional top-level `models[]` field for model-first consumers. Existing clients can ignore it.

### Added response shape

```json
{
  "description": "...",
  "models": [
    {
      "name": "gpt-5.6",
      "platform": "openai",
      "group_ids": [1, 3],
      "performance": {
        "window": "24h",
        "active_users": 100,
        "success_rate": 0.9975,
        "ttft_p50_ms": 860,
        "duration_p50_ms": 12300
      }
    }
  ],
  "groups": []
}
```

Rules:

- `models` is aggregated by `(platform, lower(name))`.
- `group_ids` contains visible groups that contain the model.
- `performance` is `null` when Channel Monitor V2 is disabled or no model samples exist.
- No absolute request, token, RPM, TPM, or latency sample-count volume is added to the model plaza contract; a metric is considered present when its visibility-safe percentage or percentile exists.

### Performance source

- Add a model-plaza-specific user summary query over the existing Channel Monitor V2 user rollups.
- Count only real non-admin users (`users.role <> 'admin'`) with gateway usage logs.
- Use the same visible group scope as the model plaza.
- Use the selected `24h`, `7d`, or `30d` window; default to `24h`.
- The query must not read raw `usage_logs`; it reads `channel_monitor_v2_user_metrics_rollup` and `channel_monitor_v2_latency_histograms_rollup`.
- Count active users with `COUNT(DISTINCT user_id)` over the selected window.
- Aggregate success counters and latency sums/counts incrementally from rollups.
- Compute percentiles from the merged latency histogram; never average precomputed averages.
- Join summary rows to aggregated models by `(platform, model)`, case-insensitively.
- If the monitor service is unavailable or returns an error, model plaza must still render pricing and show missing performance instead of failing the page.

### Performance fields

- `active_users`: distinct non-admin users with usage in the window.
- `success_rate`: aggregate user request success rate.
- `ttft_p50_ms`: P50 first-token latency across user requests.
- `duration_p50_ms`: P50 total duration across user requests.
- `window`: the selected window (`24h`, `7d`, or `30d`).

Counters and duration sums may be reused incrementally. Active users must remain a distinct count; they must not be calculated by summing per-bucket user totals. The first version uses exact distinct counts and a short response cache. HLL or another approximate sketch is a later optimization only if the measured query cost becomes material.

### Visibility and privacy

- Do not expose models from groups unavailable to the current viewer.
- Do not add a performance query parameter that can bypass existing group scoping.
- Do not expose absolute request, token, RPM, TPM, or latency sample-count volume.
- Cache public model performance for 60 seconds per window plus visible-group scope, so opening the plaza does not repeatedly aggregate rollups.
- The aggregator remains incremental: only new data and a short trailing overlap are recomputed.

## Frontend Architecture

### New/updated units

- `frontend/src/api/modelPlaza.ts`
  - Add optional `models` and performance types.
- `frontend/src/views/ModelPlazaView.vue`
  - Keep standalone/embedded switching and data loading.
- `frontend/src/components/modelPlaza/ModelPlazaContent.vue`
  - Convert from group sections to hero, sidebar, toolbar, card grid, and table mode.
- New `PlazaModelCard.vue`
  - Model-level card presentation.
- New `PlazaModelGrid.vue`
  - Responsive grid and empty state.
- New `PlazaPricingSidebar.vue`
  - Existing-data-backed facet controls.
- New `PlazaPricingToolbar.vue`
  - Count, unit, sort, view, and mobile filter trigger.
- New `PlazaModelTable.vue`
  - Compact model-first table mode.
- New `PlazaModelDetailsDrawer.vue`
  - Performance and group pricing details.
- Keep `PlazaModelPricingTable.vue`
  - Reused inside the drawer.
- New `plazaModelAggregation.ts`
  - Aggregation, group lookup, effective rate, selected-group pricing, and sorting helpers.
- New `plazaPerformance.ts`
  - Visibility-safe formatting and missing-data labels.

### State

- Search query.
- Selected group, platform, billing type, and rate.
- Selected token unit.
- Sort option.
- View mode (`cards` or `table`).
- Selected model key for the drawer.
- Mobile filter drawer state.

Selections operate client-side on the server-returned visible groups and top-level models. No URL-state requirement in the first version.

## Visual Direction

- Follow New API's clean, spacious, light-first information hierarchy.
- Use the existing Sub2API design tokens and dark-mode behavior rather than importing New API code or styles.
- White cards on a subtle gray/blue page background.
- Compact typography, restrained borders, teal/primary accents already used by Sub2API.
- Performance indicators use semantic success/warning/error colors.
- Avoid copying New API source files verbatim because its AGPL-3.0 license differs from Sub2API's current LGPL license.

## Error and Empty States

- Model plaza load failure: existing error state.
- Monitor unavailable: cards render with "No performance data".
- No samples for a model: each performance field shows "No data".
- No filtered models: clear-filters action and search guidance.
- Selected group no longer contains the model: fall back to the cheapest visible group.
- Anonymous user: preserve existing anonymous hint and visibility rules.

## Accessibility

- Card click target has a keyboard-accessible details button.
- Drawer traps focus and closes on Escape.
- Filters use labeled buttons and `aria-pressed`.
- View/sort/unit controls expose accessible names.
- Color is not the only performance signal.

## Testing

### Backend

- Aggregates models across groups by platform and case-insensitive name.
- Preserves existing group response fields.
- Joins monitor rows by platform and model.
- Handles monitor disabled, error, and no samples without failing the plaza request.
- Does not leak unavailable groups or absolute volume.
- Admin and non-admin visibility behavior remains correct.

### Frontend

- Aggregation chooses selected-group pricing and otherwise the cheapest visible price.
- Filters and sorting produce deterministic results.
- `/1M` and `/1K` units format correctly.
- Card and table modes show the same model set.
- Drawer opens the correct model and group pricing table.
- Missing performance data renders expected labels.
- Existing pricing-table regressions remain covered.

### Verification commands

- Backend: targeted `go test` packages for model plaza and monitor service/handler.
- Frontend: `npm run test:run -- <targeted specs>` from `frontend/`.
- Frontend: `npm run typecheck`.
- Frontend: `npm run build`.
- If a local backend/frontend stack is available, verify the real `/model-plaza` page anonymously and while logged in.

## Rollout

- No migration.
- The new `models[]` field is additive.
- If performance integration fails, the UI must degrade to pricing-only cards.
- Preserve current dirty working-tree changes unrelated to this feature.
