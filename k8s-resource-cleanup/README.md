# k8s-resource-cleanup

A small Go CLI that deletes selected kinds of Kubernetes resources from a single namespace.

You choose the namespace and the resource kinds. The tool lists every object of those kinds in the namespace and deletes them. Nothing else in the namespace is touched.

By default the tool runs as a **dry run** and only prints what it would delete. Nothing is deleted until you pass `-apply`.

## Prerequisites

- Go (see [go.mod](go.mod) for the version).
- A kubeconfig with access to the target cluster (`$KUBECONFIG` or `~/.kube/config` by default).
- Permission to `list` and `delete` the chosen resource kinds in the namespace.

## Usage

Run it from this directory.

```bash
# Dry run: lists what would be deleted
go run main.go -namespace <namespace_name> -resource configmap,deployment,GCPBackendPolicy,hpa,HealthCheckPolicy,HTTPRoute,pdb,vs

# Apply: actually deletes the resources
go run main.go -namespace <namespace_name> -resource configmap,deployment,GCPBackendPolicy,hpa,HealthCheckPolicy,HTTPRoute,pdb,vs -apply
```

Always run the dry run first and check the output, including the `context=` shown on the first line, before adding `-apply`.

### Flags

| Flag          | Required | Description                                                                                          |
| ------------- | -------- | ---------------------------------------------------------------------------------------------------- |
| `-namespace`  | yes      | Namespace (workspace) to clean up.                                                                   |
| `-resource`   | yes      | Resource kinds to delete. Repeatable or comma-separated, e.g. `deployment,svc` or `-resource a -resource b`. |
| `-apply`      | no       | Delete the resources. Without it, the tool only prints what it would delete.                         |
| `-context`    | no       | Kubeconfig context to use. Defaults to the current context.                                          |
| `-kubeconfig` | no       | Path to a kubeconfig file. Defaults to `$KUBECONFIG` or `~/.kube/config`.                            |

## Resource names

Each `-resource` value is resolved through the cluster's API discovery, so you can use any of:

- Plural or singular names: `deployments`, `deployment`
- Kinds: `HTTPRoute`, `GCPBackendPolicy`
- Short names: `hpa`, `pdb`, `cm`, `svc`, `vs`

Custom resources (CRDs) work as long as they are installed in the cluster. Short names such as `vs` depend on what the cluster defines, so a name that is ambiguous or unknown is reported and skipped.

## Behaviour

- Both `-namespace` and `-resource` are required. With no `-resource` the tool exits with an error, so it can never delete everything in a namespace.
- Cluster-scoped kinds (nodes, CRDs, and so on) are rejected. Only namespaced resources are supported.
- A resource name that cannot be resolved is reported and skipped, and the remaining kinds are still processed.
- A failed delete is reported and does not stop the run.
- The dry run lists matching objects but sends no delete requests to the cluster.
- At the end the tool prints a summary of how many resources were processed and how many errors occurred. It exits with a non-zero status if there were any errors.

## Example output

```
[DRY RUN] context=my-cluster namespace=my-ws resources=[configmap deployment hpa]
Would delete: configmaps/app-config
Would delete: deployments.apps/app
horizontalpodautoscalers.autoscaling: nothing found
Done: 2 resource(s) would be deleted, 0 error(s)
Dry run only. Re-run with -apply to delete.
```
