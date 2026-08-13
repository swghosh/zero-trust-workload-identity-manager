# agents.md — Zero Trust Workload Identity Manager Operator

## Repository layout

| Directory | Purpose |
|-----------|---------|
| `api/v1alpha1/` | CRD type definitions (SpireServer, SpireAgent, ZeroTrustWorkloadIdentityManager, etc.) |
| `cmd/zero-trust-workload-identity-manager/` | Operator entrypoint |
| `pkg/controller/spire-server/` | SpireServer reconciler — StatefulSet, ConfigMap, Service, RBAC, Routes, Webhooks |
| `pkg/controller/spire-agent/` | SpireAgent reconciler — DaemonSet generation |
| `pkg/controller/spire-oidc-discovery-provider/` | OIDC Discovery Provider reconciler — Deployment generation |
| `pkg/controller/spiffe-csi-driver/` | SPIFFE CSI Driver reconciler — DaemonSet generation |
| `pkg/controller/zero-trust-workload-identity-manager/` | Top-level operator reconciler |
| `pkg/controller/status/` | Status condition management utilities |
| `pkg/controller/utils/` | Shared utilities (labels, images, namespace, proxy, resource helpers) |
| `pkg/client/fakes/` | Fake client implementations for unit tests |
| `config/` | Kustomize manifests, RBAC, CRDs, manager deployment |
| `bundle/` | OLM bundle manifests |
| `test/e2e/` | End-to-end tests |
| `hack/` | Build and CI scripts |
| `vendor/` | Vendored Go dependencies |

## Architecture patterns

- **Framework**: controller-runtime (kubebuilder-based operator)
- **Reconciliation**: Each CRD has a dedicated reconciler in `pkg/controller/<component>/`
- **Resource generation**: Controllers generate Kubernetes resources (StatefulSet, DaemonSet, Deployment, ConfigMap, Service, etc.) via pure Go functions (`Generate*` pattern)
- **Testing**: Unit tests use `testing` stdlib + fake clients; no envtest for unit tests
- **Probes**: Health endpoints exposed per container; probes reference ports by name
- **Labels**: Standardized via `utils.SpireServerLabels()`, `utils.SpireAgentLabels()`, etc.
- **Namespace**: Resolved via `utils.GetOperatorNamespace()` (env var `OPERATOR_NAMESPACE`)

## Execution agent roster

| Agent ID | Owns |
|----------|------|
| `API_Agent` | `api/v1alpha1/` — CRD types, validation, field definitions |
| `SpireServer_Agent` | `pkg/controller/spire-server/` — all SpireServer sub-resources |
| `SpireAgent_Agent` | `pkg/controller/spire-agent/` — SpireAgent DaemonSet and config |
| `OIDCProvider_Agent` | `pkg/controller/spire-oidc-discovery-provider/` — OIDC Deployment |
| `CSIDriver_Agent` | `pkg/controller/spiffe-csi-driver/` — CSI DaemonSet |
| `Operator_Agent` | `pkg/controller/zero-trust-workload-identity-manager/` — top-level CR |
| `Testing_Agent` | `*_test.go` files across all packages |

## Test exemplar

Unit tests follow the pattern:
- File: `<resource>_test.go` adjacent to `<resource>.go`
- Framework: `testing` stdlib with `t.Run()` subtests
- Assertions: Direct comparison via `reflect.DeepEqual`, explicit field checks, `t.Errorf`
- Fake client: `pkg/client/fakes.FakeCustomCtrlClient` (counterfeiter-generated)
- No envtest dependency for unit tests (envtest used only in `make test` for integration)

Example (from `statefulset_test.go`):
```go
func TestGenerateSpireServerStatefulSet(t *testing.T) {
    config := &v1alpha1.SpireServerSpec{...}
    statefulSet := GenerateSpireServerStatefulSet(config, "hash1", "hash2")
    t.Run("Validates container ports", func(t *testing.T) {
        // assertions
    })
}
```

## Per-task verification matrix

| Task type | Verification command |
|-----------|---------------------|
| Code Fix | `go build ./...` && `go vet ./...` |
| Unit Test | `OPERATOR_NAMESPACE=zero-trust-workload-identity-manager go test ./pkg/controller/spire-server/ -v -run <TestName>` |
| All Unit Tests | `make test` |
| Lint | `make lint` |
| Build | `make build-operator` |
| Full Verify | `make verify` |

## Validation Stage Hints

### Project-specific ecosystem evaluation

**Trigger**: Bug reports involving Kubernetes resource generation (StatefulSet, DaemonSet, Deployment, Service, ConfigMap).

**Pillars** (in addition to generic rubric):
- Port naming uniqueness across containers in a pod
- Probe configuration correctness (port references, paths)
- Volume mount consistency
- Label/selector alignment
- SecurityContext compliance

### JSON Schema Extension

```json
{
  "project_ecosystem": {
    "affects_resource_generation": true,
    "affected_controller": "string",
    "affected_resource_type": "string",
    "has_unit_test_coverage": true,
    "requires_probe_update": true,
    "requires_service_update": false,
    "gaps": ["string"]
  }
}
```
