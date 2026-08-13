# agents.md — ZTWIM Operator Agent Routing

## Repository layout

| Directory | Purpose |
|-----------|---------|
| `api/v1alpha1/` | CRD types, conditions constants, deep copy |
| `cmd/` | Operator binary entrypoint |
| `pkg/controller/zero-trust-workload-identity-manager/` | Main ZTWIM CR controller — aggregates operand status |
| `pkg/controller/spire-server/` | SpireServer operand controller |
| `pkg/controller/spire-agent/` | SpireAgent operand controller |
| `pkg/controller/spiffe-csi-driver/` | SpiffeCSIDriver operand controller |
| `pkg/controller/spire-oidc-discovery-provider/` | SpireOIDCDiscoveryProvider operand controller |
| `pkg/controller/status/` | Shared status manager — condition helpers, workload health checks |
| `pkg/controller/utils/` | Constants, validation helpers, create-only mode detection |
| `pkg/client/` | Custom controller-runtime client wrapper |
| `config/` | Kustomize manifests, CRDs, RBAC |
| `bindata/` | Embedded asset YAML files for operand resources |
| `test/` | Integration and e2e tests |
| `hack/` | Build and CI scripts |

## Architecture patterns

- **Framework**: controller-runtime (kubebuilder-based operator)
- **CRD hierarchy**: Singleton `ZeroTrustWorkloadIdentityManager` (name: "cluster") manages four operand CRDs — `SpireServer`, `SpireAgent`, `SpiffeCSIDriver`, `SpireOIDCDiscoveryProvider`
- **Reconciliation flow**: Each operand controller reconciles its own CR independently. The main ZTWIM controller aggregates status from all operand CRs into the main CR's `.status.conditions` and `.status.operands[]`.
- **Status conditions**: Uses `metav1.Condition` with types `Ready`, `Degraded`, `Upgradeable`, `OperandsAvailable`, `CreateOnlyMode`
- **Status manager** (`pkg/controller/status/`): Shared utility — controllers add conditions via `AddCondition()`, then `ApplyStatus()` applies them. `SetReadyCondition()` auto-derives Ready from other conditions (skipping Ready, Degraded, CreateOnlyMode).
- **Create-only mode**: Env var `CREATE_ONLY_MODE=true` restricts operands to create-only operations. Surfaced as `CreateOnlyMode` condition on operand and main CRs. Affects `Upgradeable` on OperatorCondition.
- **OLM integration**: `Upgradeable` condition is set on `OperatorCondition` (OLM resource), NOT on the ZTWIM CR itself.
- **Testing**: Uses Go `testing` package with table-driven tests, `gomega`/`ginkgo` for integration tests, `envtest` for controller tests with a real API server.

## Agent roster

| Agent ID | Owns |
|----------|------|
| `API_Agent` | `api/v1alpha1/` — CRD types, conditions constants, `meta.go` (ConditionalStatus) |
| `ZTWIMController_Agent` | `pkg/controller/zero-trust-workload-identity-manager/controller.go` — main CR reconciler, operand status aggregation, CreateOnlyMode propagation, OperatorCondition updates |
| `StatusManager_Agent` | `pkg/controller/status/status.go` — status manager, `SetReadyCondition()`, workload health checks (StatefulSet, DaemonSet, Deployment) |
| `SpireServerController_Agent` | `pkg/controller/spire-server/` — SpireServer operand reconciler |
| `SpireAgentController_Agent` | `pkg/controller/spire-agent/` — SpireAgent operand reconciler |
| `SpiffeCSIDriverController_Agent` | `pkg/controller/spiffe-csi-driver/` — SpiffeCSIDriver operand reconciler |
| `OIDCController_Agent` | `pkg/controller/spire-oidc-discovery-provider/` — SpireOIDCDiscoveryProvider operand reconciler |
| `Utils_Agent` | `pkg/controller/utils/` — constants, validation helpers, create-only mode detection |
| `Testing_Agent` | `pkg/controller/status/status_test.go`, `pkg/controller/*/..._test.go`, `test/` — unit and integration tests |

## Test exemplar

- **Unit tests**: Table-driven tests using `testing.T` in `*_test.go` files alongside source. Example: `pkg/controller/status/status_test.go` tests `SetReadyCondition()`, health check functions.
- **Framework**: `go test ./...` with `-race` flag. Uses `gomega` matchers, `ginkgo` test runner for integration.
- **envtest**: Controller integration tests use `envtest` (real etcd + API server). Defined in `test/` directory.
- **Mocking**: Uses `counterfeiter` for generating fakes.

## Per-task verification matrix

| Task type | Make target | Test command |
|-----------|-------------|--------------|
| API type changes | `make manifests generate` | `go test ./api/...` |
| Controller logic | `make build-operator` | `go test ./pkg/controller/zero-trust-workload-identity-manager/...` |
| Status manager | `make build-operator` | `go test ./pkg/controller/status/...` |
| Operand controllers | `make build-operator` | `go test ./pkg/controller/<operand>/...` |
| Utils changes | `make build-operator` | `go test ./pkg/controller/utils/...` |
| Full test suite | `make test` | `go test ./... -race` |
| Linting | `make lint` | `make lint` |
| CRD generation | `make manifests` | verify CRD YAML in `config/crd/` |
