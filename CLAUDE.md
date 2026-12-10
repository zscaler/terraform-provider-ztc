# Terraform Provider ZTC — Claude Code Guidelines

This file provides project-specific guidance for the `terraform-provider-ztc` Terraform provider. Follow these conventions when creating, modifying, or reviewing code.

## Project Overview

This is a Terraform provider for **Zscaler Zero Trust Cloud (ZTC)**—the Cloud & Branch Connector control plane historically exposed under ZTW APIs. The provider wraps the **ZTW REST APIs** via the shared Go SDK (`github.com/zscaler/zscaler-sdk-go/v3`). Resources and data sources use **`terraform-plugin-sdk/v2`** and live under the `ztc/` package namespace (provider type **`ztc`** on the Registry).

Important distinction from **ZIA**: configuration **activation** is not triggered automatically after every resource mutation. Operators use the dedicated **`ztc_activation_status`** resource and/or the separate **`ztcActivator`** CLI (see below).

---

## Architecture

### API surface (`ztw` in the SDK)

- SDK imports use paths under **`zscaler/ztw/services/…`** (e.g. policy resources, forwarding rules, forwarding gateways, activation, dns gateway—not `zscaler/zia/services/…`).
- The configured `*zscaler.Service` is what every resource passes into SDK calls.

### Client wrapping

```go
zClient := meta.(*Client)
service := zClient.Service
```

For **Create** contexts, prefer the type assertion with a clear diagnostic (pattern used across resources):

```go
zClient, ok := meta.(*Client)
if !ok {
    return diag.Errorf("unexpected meta type: expected *Client, got %T", meta)
}
service := zClient.Service
```

### Dual authentication: OneAPI vs legacy ZTW

`ztc/config.go` + `provider.go` support:

1. **OneAPI** (default): OAuth-style credentials — `client_id` / `client_secret` (+ optional `vanity_domain`, **`zscaler_cloud`** optional; env fallbacks **`ZSCALER_*`**).
2. **Legacy ZTW**: session-based — `username` / `password` / `api_key` mapped to **`ZTC_USERNAME`**, **`ZTC_PASSWORD`**, **`ZTC_API_KEY`**, and cloud/base URL via **`ztc_cloud`** / **`ZTC_CLOUD`**. Enable with provider argument **`use_legacy_client`** or env **`ZSCALER_USE_LEGACY_CLIENT=true`**.

`private_key` is an alternate OneAPI credential path (conflicts with `client_secret` in schema).

### Request concurrency — do not add a throttle

`provider.go` previously allocated a global `apiSemaphore` from a `parallelism` provider argument. It was never acquired by any resource (dead code) and has been removed; the `parallelism` argument is now deprecated and ignored.

Do not reintroduce a global semaphore or any provider-wide concurrency throttle. Rate limiting is handled in the request layer, which honours the `Retry-After` header on a `429` and retries transparently. A global throttle is both unnecessary and harmful — it serializes unrelated resources and, for rule-based resources, defeats the batching that the order-reconciliation loop depends on.

If a specific endpoint genuinely cannot tolerate concurrent writes, add a mutex keyed to that one resource type at its call site. Never a global one, and never a user-facing knob.

---

## Project Structure

```
ztc/
  provider.go                    # Provider registration, schema, semaphore init
  config.go                     # Credential loading, OneAPI + legacy client wiring
  client.go                     # Client type(s) surfaced to resources
  common.go                     # Shared schema helpers, reorder engine, flatten/expand utilities
  utils.go                      # General helpers, DetachRuleIDNameExtensions, etc.
  validator.go                  # Validation helpers
  provider_test.go             # Acceptance test globals, sweep registration, PreCheck
  provider_sweeper_test.go      # Sweeper implementations
  resource_ztc_<name>.go       # Resources
  data_source_ztc_<name>.go     # Data sources
  *_test.go                     # Acceptance tests (TF_ACC=1)
  common/
    version.go                   # Provider version string (releases)
    resourcetype/resource_type.go  # Test + sweeper constants for Terraform type names
    testing/method/, testing/variable/  # Test name generators / shared literals
cli/
  ztcActivator.go               # Standalone binary: OneAPI activation (make ztcActivator)
docs/resources/, docs/data-sources/ # Registry-facing docs (terraform-plugin-docs)
docs/guides/                  # Operational guides (release-notes, activator, etc.)
examples/<resource>/          # Referenced snippets
.claude/skills/               # plan-tf-resource, troubleshoot-resource workflows
.cursor/rules/                # Maintainer rules (provider + troubleshooting)
```

---

## Activation Model (critical)

### In Terraform: `ztc_activation_status`

- **Do not** add per-resource “activate after Create/Update/Delete” hooks in ordinary resources. Policy and routing changes typically require an explicit activation step separately from this provider’s resource CRUD.
- The **`ztc_activation_status`** resource calls `activation.UpdateActivationStatus` via the SDK. **Delete is a no-op** (`resourceFuncNoOp`); design matches “fire activation” rather than owning long-lived config objects.

### Exception: `ztc_zero_trust_gateway` activates before every write

- The ZT Gateway API rejects POST, PUT and DELETE on `/ztGateway` while the tenant has pending changes (`orgEditStatus` `EDITS_PRESENT`, or an admin `ADM_EDITING` / `ADM_ACTV_QUEUED` / `ADM_ACTIVATING`). So `ztc/resource_ztc_zero_trust_gateway.go` wraps every write in **`withZtGatewayWriteLock`**:
  1. Take **`zeroTrustGatewayLock`** (a per-resource-type mutex, allowed by the concurrency rule above — never make it global).
  2. `activation.GetActivationStatus`; if nothing is pending, skip to step 5.
  3. `activation.ForceActivationStatus` **once** (empty body). Stop on error or `ADM_ACTV_FAIL`.
  4. Poll the status every `ztGatewayActivationPollInterval` (5s) until clear, up to `ztGatewayActivationTimeout` (5m); honour `ctx` cancellation.
  5. Send the write, still holding the lock, so no other gateway write can land between activation and write.
- Any failure in steps 2–4 returns an error **without** sending the write. Logs summarize admin states by count only — never log `adminStatusMap` keys (they are admin emails).
- This is **pre-write only**; nothing activates after the write. Do not add post-write activation, and do not copy this pattern into other resources unless their API blocks writes on pending changes in the same way. Keep the user-facing note in `docs/resources/ztc_zero_trust_gateway.md` in sync.
- Unit tests: `ztc/resource_ztc_zero_trust_gateway_activation_test.go` (`TestZtGatewayActivation*`, part of `make test-unit`) use fakes for the two activation calls via `ztGatewayActivationClient`; extend them when changing this flow.

### `ztc_zero_trust_gateway` waits for the new gateway to be ready

- The API provisions a gateway after the POST returns; until then `healthStatus`, `endpointServiceName` and `interceptDeploymentGroup` read `NOT_AVAILABLE`. Create calls **`waitForZtGatewayReady`** after the write, **outside** `zeroTrustGatewayLock`, and polls `ztgateway.Get` every `ztGatewayReadyPollInterval` (15s) until **`ztGatewayIsReady`**: `HEALTHY` plus `endpointServiceName` (AWS) or `interceptDeploymentGroup` (GCP).
- The wait is bounded by **`ztGatewayCreateTimeout`** (30m), a fixed deadline that covers the whole create (pre-write activation, POST and wait). Create is registered as **`CreateWithoutTimeout`** and sets that deadline itself, and the resource declares no `Timeouts`, so users get no `timeouts` block. Don't add a `Timeouts` declaration or any user-facing knob for it back: declaring one is what exposes the block. The ID is set before the wait, so a timeout leaves the gateway in state as tainted. `TestZtGatewayHealth_NoUserTimeouts` checks this.
- No terminal-failure statuses are assumed (the API documents only Healthy, Unhealthy, Not Available); `UNHEALTHY` keeps waiting and the timeout ends it.
- Create only. Update, Delete and import don't wait, and nothing activates after the gateway is ready. Keep the wait in the resource on top of the SDK's `Get`; don't add wait helpers to the SDK or a provider-local copy of the SDK package.
- **The resource never reads from the cache.** The provider caches GET responses for 10 minutes (`config.go`), and a read served from cache returns a copy up to that old: a poll keeps seeing the first status it read, and plan or refresh show stale state. So every operation of `ztc_zero_trust_gateway` (Create, Read, Update, Delete and import) is registered through **`ztGatewaySkipCache`** / **`ztGatewaySkipCacheImport`**, which wrap `ctx` in **`zscaler.ContextWithFreshCache`**. Every GET the resource sends skips the cache lookup, and its responses are still cached. `activatePendingChangesBeforeZtGatewayWrite` and `waitForZtGatewayReady` also apply it themselves, so the polls stay live whoever calls them. This is scoped to this resource only: never disable or shorten the cache globally (low API rate limits are why it exists), and don't extend it to other resources or the `ztc_zero_trust_gateway` data source unless asked. `TestZtGatewayCache_*` (`ztc/resource_ztc_zero_trust_gateway_cache_test.go`, part of `make test-unit`) fail if an operation isn't wrapped; `TestZtGatewayActivation_StatusReadsBypassCache` and `TestZtGatewayHealth_WaitsUntilReady` check the polls.
- **`prov_data` is a oneOf in the API** (`AwsZTGatewayContentRequest` / `GcpZTGatewayContentRequest`). The SDK models both variants as one `ProvData` struct with `omitempty` fields, so the provider schema is one `prov_data` block. AWS only: `account_groups`, `allowed_accounts`, `additional_aws_accounts`. GCP only: `iam_principals` (`type` + `value`; `addedOn` is API-assigned and kept out of the resource so the set hash stays stable). Shared: `location_template`, `global_profile`, `location_name` and `dr_testing_mode`; the last three are `Optional + Computed` so values the API assigns don't drift. `dr_testing_mode = false` is never sent, because the SDK field is a `bool` with `omitempty`. Don't reject AWS fields on GCP or the other way round in the provider; the API enforces that. `TestZtGatewayProvData_*` (`ztc/resource_ztc_zero_trust_gateway_prov_data_test.go`, part of `make test-unit`) check the JSON sent for each variant.
- **Don't fill in or check request fields on the user's behalf.** The API requires `prov_data.location_template` on every create (default or custom template). If it's omitted, the provider sends nothing, and the API's own 400 reaches the user. Don't look up a template and inject it, and don't add provider-side checks that hide or pre-empt API enforcement. The same applies to every resource.
- Unit tests: `ztc/resource_ztc_zero_trust_gateway_health_test.go` (`TestZtGatewayHealth*`, part of `make test-unit`) use a fake getter (`ztGatewayGetter`).

### Out-of-band: `ztcActivator` CLI

- Built with **`make ztcActivator`** (see `GNUmakefile`). Same credential story as the provider: OneAPI env vars (with **`ZSCALER_CLOUD` optional**, matching `cli/ziaActivator.go` / `ztc/config.go`) or legacy ZTW env vars when `ZSCALER_USE_LEGACY_CLIENT=true`.
- Used when teams want **`terraform apply && ztcActivator`** without managing `ztc_activation_status` in HCL. Documented in `docs/guides/ztc-activator-overview.md` and `docs/guides/ztc_activator.md`.

---

## Ordered rule resources (traffic forwarding)

These resources participate in a **shared reorder coordinator** in `ztc/common.go`:

- `ztc_traffic_forwarding_rule`
- `ztc_traffic_forwarding_dns_rule`
- `ztc_traffic_forwarding_log_rule`

### How reordering works (high level)

1. Each rule registers its desired **`OrderRule` (`Order`, `Rank`)** and marks progress with **`markOrderRuleAsDone`** / **`reorderWithBeforeReorder`**.
2. **`reorderAll`** runs on a **ticker** (`reorderTickInterval`, default 30s; tests may shorten it). It sorts registered rules, optionally runs **`beforeReorder`**, then issues **`updateOrder`** per rule when the API-reported count allows.
3. **`waitForReorder`** must be used after rules are marked done and **before** final **Read** so Terraform state reflects post-reorder API order.
4. A per–resource-type **`reorderDone`** channel allows **finishing one reorder goroutine and starting another** when new rules arrive late (avoids races when multiple rule types or batches apply together).

### When changing reorder logic

- Prefer **extending** `reorderAll` / `reorderWithBeforeReorder` / `waitForReorder` rather than per-resource ad-hoc loops.
- Regressions to watch for: applies that **hang** waiting for reorder, **wrong final order** when many rules apply in parallel, or **duplicate PUTs**. Compare behavior with recent **CHANGELOG** / PR notes when debugging.

Rule **`order`** is **meaningful to the API**; keep schemas and validations aligned with how forwarding rules are documented (`order`/`rank`). When in doubt, mirror existing forwarding rule resources and run acceptance tests.

---

## References and deletes: `DetachRuleIDNameExtensions`

Several policy objects (**IP destination groups, IP source groups, network services, etc.**) appear on **traffic forwarding rules**. Before **Delete**, some resources must **detach** references so the API allows removal. Use **`DetachRuleIDNameExtensions`** (`ztc/utils.go`) with the appropriate getter/setter on `forwarding_rules.ForwardingRules`—follow an existing sibling resource (e.g. IP destination groups) when adding similar objects.

---

## New resources and data sources

Use **`.claude/skills/plan-tf-resource/SKILL.md`** for the full checklist. In summary:

| Step | Action |
|------|--------|
| Registration | Add to `ResourcesMap` / `DataSourcesMap` in `provider.go` |
| Constants | Add to `ztc/common/resourcetype/resource_type.go` for tests sweepers |
| Tests | Resource test with create/update/import + shared config including **paired `data`** block; separate data source test with **`TestCheckResourceAttrPair`** |
| Sweeper | `setupSweeper` in `provider_test.go` + implementation in `provider_sweeper_test.go` when the resource deletes remote objects |
| Variables | Shared strings in `ztc/common/testing/variable/variable.go` when reused |
| Docs | `docs/resources/ztc_<name>.md`, `docs/data-sources/ztc_<name>.md`, `examples/ztc_<name>/` |
| Release | Bump `ztc/common/version.go`, **`GNUmakefile`** `build13` lines (all three), **`CHANGELOG.md`**, **`docs/guides/release-notes.md`** |

**Import:** Support import by **numeric ID** and **name** where the SDK exposes `Get` + `GetByName` (standard `ResourceImporter` pattern in existing resources).

**IDs in state:** Terraform **`id`** is usually a string; many resources also expose **`<thing>_id`** or **`gateway_id`** as the integer API id—keep consistency with neighboring resources.

---

## Schema conventions

- SDK fields with **`omitempty`** on **booleans**: prefer **`Optional: true, Computed: true`** to avoid perpetual drift when the API omits `false`.
- **API-defaulted** optional fields: often **`Optional: true, Computed: true`**.
- **`description`**: follow existing **`StateFunc` / `DiffSuppressFunc`** patterns for multiline text where used.
- **Nested blocks** with API-assigned IDs: nested **`id`** **`Computed: true`**; **expand** must preserve IDs on update (`getIntFromNested`).
- Reuse helpers in **`common.go`** / **`utils.go`** / **`validator.go`** instead of duplicating.

---

## Data sources

- Lookup pattern: optional **`id`** (int) and/or **`name`** (string), both often **Computed + Optional**; implement **Get** vs **GetByName** fallbacks like existing data sources.
- Many read-only objects are **cloud-managed**; prefer **data sources** for those per product expectations (see `.cursor/rules` and **ztc-skill** for “data-source-first” guidance).

---

## Troubleshooting workflow

Prefer **`.cursor/rules/troubleshoot-ztc-provider.md`** and **`.claude/skills/troubleshoot-resource/SKILL.md`** for structured diagnosis (drift, 400s, ordering, stale test data).

**Debug logging:**

```bash
TF_LOG=DEBUG ZSCALER_SDK_VERBOSE=true ZSCALER_SDK_LOG=true terraform apply -no-color 2>&1 | tee /tmp/tf-debug.log
```

---

## JMESPath / client-side `search`

The ZTC provider **does not** currently wire JMESPath **`search`** attributes on data sources (unlike the ZIA provider). If that is added later, mirror the ZIA pattern: `zscaler.ContextWithJMESPath`, optional schema attribute, and doc the filterable JSON field names (**camelCase**).

---

## User-facing writing conventions

Applies to **`docs/**/*.md`**, **`CHANGELOG.md`**, schema **`Description`** strings, and Registry text:

1. **Do not** name SDK packages, Go types, or internal helpers in user-facing prose (use neutral product language: “the resource returns…”, “after activation…”).
2. Reserve **“breaking change”** for real compatibility breaks—see **ZIA `CLAUDE.md`** for the same bar; argument renames with preserved capability are **inline notes**, not banners.
3. **Changelog / release-notes** entries lead with **user-visible outcomes**, name affected **`ztc_*`** resources/data sources, and link PRs as **`[PR #NNN](https://github.com/zscaler/terraform-provider-ztc/pull/NNN)`**.

---

## Build, test, and tooling

```bash
# Build (if vendor is stale, use -mod=mod)
go build ./...
go build -mod=mod ./...

# Unit tests (non-acceptance)
make test-unit

# Single acceptance test (requires ZSCALER_CLIENT_ID / ZSCALER_CLIENT_SECRET / ZSCALER_VANITY_DOMAIN, etc.)
TF_ACC=1 go test ./ztc/ -v -run TestAcc<ResourceName>_Basic -timeout 120m

# Sweepers (dangerous — dev accounts only)
go test ./ztc/ -v -sweep=global -timeout 30m
```

---

## Release versioning

Every release **must** update:

1. `ztc/common/version.go`
2. `GNUmakefile` — **all three** version strings under **`build13`**
3. `CHANGELOG.md` — new section at top
4. `docs/guides/release-notes.md` — mirror entry + **`Last updated: v…`** line

---

## Critical rules (ZTC-specific)

1. **No inline activation** in ordinary resource CRUD—use **`ztc_activation_status`** and/or **`ztcActivator`**; keep that separation when adding resources. The one exception is **`ztc_zero_trust_gateway`**, which activates pending changes *before* each write (see "Exception: `ztc_zero_trust_gateway`" under Activation Model).
2. **Never** ship a new deletable resource without **acceptance tests**, **docs**, **`examples/`**, and normally a **sweeper**.
3. **Register** everything in **`provider.go`** and test type constants in **`resourcetype/resource_type.go`** when tests/sweepers need it.
4. **Import** by **ID** and **name** where the SDK supports both.
5. **Forwarding-rule-attached objects:** use **`DetachRuleIDNameExtensions`** (or equivalent) before delete when the API requires it—copy an existing resource’s pattern.
6. **Forwarding rules:** after changes, respect **`markOrderRuleAsDone`**, **`reorderWithBeforeReorder`**, and **`waitForReorder`** so ordering stays correct under parallel applies.
7. **SDK path** is **`ztw`**, not **`zia`**.
8. Reuse **`common.go` / `utils.go`** helpers—avoid parallel implementations.
9. **User-facing** copy stays free of SDK/internal jargon; keep deep mechanics here and in `.cursor/rules` / `.claude/skills/`.
