# helm-common

> This repository is part of the open source project ILM. You can find more information about the project at the [ILM](https://github.com/OmniTrustILM/ilm) repository, including the contribution guide.

This repository holds `chart-lib`, the [Helm](https://helm.sh/) library chart with the helpers shared by the ILM charts.

## Use the library

Add the dependency to the `Chart.yaml` of your chart:

```yaml
dependencies:
  - name: chart-lib
    version: 2.1.0
    repository: oci://hub.omnitrustregistry.com/ilm-helm
```

Then run `helm dependency update` and call the helpers with `include`. The comment above most helpers in [`charts/chart-lib/templates`](charts/chart-lib/templates) shows an example call, and the templates in [`tests/consumer`](tests/consumer) and [`tests/connector`](tests/connector) call every helper.

### Upgrade from 2.1.0 or older

Up to 2.1.0, a pull secret named both in `global.image.pullSecrets` and in the pull secrets of an image is rendered twice. If such a release was installed with Helm 3, or with Helm 4 and `--server-side=false`, the first upgrade to a chart with a newer library removes this pull secret from the live Deployment, although Helm reports success. The same happens to an environment variable that the old chart renders twice, when the chart moves to the [connector templates](#connector-charts-1): a variable in `global.additionalEnv.variables` and in `additionalEnv.variables`, or one that the chart sets itself and the values set again, such as `LOG_LEVEL`. The library cannot prevent this, because the upgrade removes the second entry by its name, and both have the same one.

To keep these entries, use Helm 4 with `--server-side=true` for this upgrade, or run the same upgrade twice. Then check the Deployment:

```bash
kubectl get deployment <name> -o jsonpath='{.spec.template.spec.imagePullSecrets}'
kubectl set env deployment/<name> --list
```

## Helpers

### Connector charts

`chart-lib.connector` renders the whole chart of a connector: Deployment, Service, ServiceAccount, Secrets, NetworkPolicy, PodDisruptionBudget, ServiceMonitor, registration Job and test pod. See [Connector charts](#connector-charts-1).

### Images

| Helper | Result |
|---|---|
| `chart-lib.images.image` | Image reference from the image values, with the global registry and repository taking precedence |
| `chart-lib.images.pullSecrets` | `imagePullSecrets` from the global values and a list of images, each name once |

### Values with templates

| Helper | Result |
|---|---|
| `chart-lib.tplvalues.render` | A value with the templates inside it rendered, optionally within a scope |
| `chart-lib.tplvalues.merge` | A list of values rendered and merged; the first value that is not empty wins |
| `chart-lib.tplvalues.merge-overwrite` | A list of values rendered and merged; the last value wins, even when it is empty |

### Customizations

| Helper | Result |
|---|---|
| `chart-lib.customizations.render.yaml` | YAML from a list of values, with the templates inside them rendered |
| `chart-lib.customizations.render.configMapEnv` | `configMapRef` entries of `envFrom` from lists of ConfigMap names |
| `chart-lib.customizations.render.secretEnv` | `secretRef` entries of `envFrom` from lists of Secret names |

### Database connection

| Helper | Result |
|---|---|
| `chart-lib.util.format.jdbcUrl` | JDBC URL from the database values |
| `chart-lib.util.format.jdbcSocketTimeout` | JDBC URL suffix for `database.socketTimeoutSeconds`, for the application or a migration connection |
| `chart-lib.util.format.netUrl` | .NET connection string from the database values |

### Trusted certificates

| Helper | Result |
|---|---|
| `chart-lib.trusted.certificates.secret` | Secret `trusted-certificates`, merged with a template of the calling chart |
| `chart-lib.trusted.certificates.secret.tpl` | Base of the Secret above |
| `chart-lib.trusted.certificates.secret.local` | Secret `trusted-certificates-<chart name>`, merged with a template of the calling chart |
| `chart-lib.trusted.certificates.secret.local.tpl` | Base of the Secret above |
| `chart-lib.trusted.certificates.secret.global` | Secret `trusted-certificates` from `global.trusted.certificates` |

### Storage

| Helper | Result |
|---|---|
| `chart-lib.volumes.ephemeral` | Ephemeral volume of type `memory`, `storage` or `custom` |
| `chart-lib.persistence.spec.template` | Spec of a persistent volume claim |

### Other

| Helper | Result |
|---|---|
| `chart-lib.util.replicaCount` | The first replica count of a list that is set, zero included, or 1 |
| `chart-lib.util.merge` | Two YAML templates merged; the first one wins, except where its value is empty |
| `chart-lib.secrets.generate_static_password` | Random password, the same for every call with the same name in one render |

## Connector charts

A connector chart needs one template:

```yaml
{{ include "chart-lib.connector" (list . "example-connector.settings") }}
```

### Settings

The second argument is optional. It names a template of the chart that returns, as YAML, what is fixed for the connector and not a choice of the user:

```yaml
{{- define "example-connector.settings" -}}
env:
  - name: LOG_LEVEL
    value: {{ .Values.logging.level | quote }}
database:
  env: jdbc
{{- end -}}
```

| Setting | Meaning |
|---|---|
| `names` | Names of the objects that differ from the full name: `deployment`, `service`, `secret`, `networkPolicy`, `podDisruptionBudget` |
| `containerName` | Name of the container and value of the label `otilm.com/connector`, by default the chart name. A chart that another chart uses under an alias needs it, see below |
| `legacyValues` | `true` for a chart with `image.securityContext` and `serviceAccount.create` in its `values.yaml`, see [Values of older connector charts](#values-of-older-connector-charts) |
| `proxy` | `true` for a chart with `httpProxy`, `httpsProxy` and `noProxy` in its `values.yaml` |
| `strategy` | Update strategy that applies when the values have none, such as `type: Recreate` |
| `env` | Variables of the connector |
| `probePaths` | Default path of the `liveness`, `readiness` and `startup` probes |
| `testPath` | Path that `helm test` requests, by default `/v2/health/readiness` |
| `database.env` | `jdbc` sets `JDBC_URL`, `JDBC_USERNAME` and `JDBC_PASSWORD`; `fields` sets `DATABASE_HOST`, `DATABASE_PORT` and so on |
| `database.usernameKey`, `database.passwordKey` | Keys of the JDBC credentials in the Secret, by default `username` and `password` |
| `secret.data` | Further data of the Secret with the credentials, as text |
| `secret.env` | Variables read from that Secret, a list of `name`, `key` and `optional` |
| `trustedCertificates.fixedNames` | Keep the certificates in `trusted-certificates-<chart name>` and read the global ones from `trusted-certificates`, which another chart creates |
| `trustedCertificates.env` | Variable with the certificates, by default `TRUSTED_CERTIFICATES` when they are not mounted |
| `trustedCertificates.mountPath`, `trustedCertificates.mountPathEnv` | File the certificates are mounted as, and a variable with its path |
| `networkPolicy.ingressFrom` | Sources the NetworkPolicy always admits, by default the pods of the release namespace; `[]` leaves only those of the values |
| `automountServiceAccountToken` | Sets the field of the pod |

An unknown setting, or an unknown key in one of these groups, stops the render.

Helm gives the alias of a dependency as the chart name. Without `containerName`, the container and the label get the alias, and Kubernetes refuses a container name with capital letters such as `exampleConnector`.

### Values

The values have the names of the `Connector` resource of the [operator](https://github.com/OmniTrustILM/operator): `image`, `service`, `additionalPorts`, `replicas`, `strategy`, `resources`, `securityContext`, `podLabels`, `podAnnotations`, `commonLabels`, `commonAnnotations`, `probes`, `env`, `secretRefs`, `configMapRefs`, `volumes`, `lifecycle`, `metrics`, `nodeSelector`, `tolerations`, `initContainers`, `sidecars`, `affinity`, `serviceAccount`, `networkPolicy` and `registration`. Not every field behaves as in the operator:

- `networkPolicy.enabled` is off by default. `networkPolicy.ingress` replaces the sources that are always admitted, unless it is empty, and `networkPolicy.egress` takes a list of egress rules.
- `additionalPorts` are added to the Service and the NetworkPolicy, not to the container.
- `podLabels` can replace `app.kubernetes.io/component` and the `otilm.com` labels of the pod. In the operator, its own labels win. The selector labels cannot be replaced.
- `healthCheck` has no effect, because the operator runs this check itself.
- `registration` creates a Job that registers the connector with each install and upgrade. It needs `curl.image` and supports only the authentication type `none`. `authAttributes`, `customAttributes` and `removeOnDelete` stop the render. The address of the connector ends in `svc.cluster.local`, as in the operator.
- A failed registration does not fail the release. Helm does not wait for the Job, so this also holds when its pod cannot start. Only with `--wait` and `--wait-for-jobs` together does Helm wait, and then such a pod fails the release. The Job tries for up to 4 minutes and writes the result to its log. A connector that needs longer to start is registered with the next upgrade. Its name is new with each upgrade, so select its pod by the labels `app.kubernetes.io/component=registration` and `otilm.com/connector`.
- `Name or address already registered` in the log means that the platform already has a connector with this name, or with this address and version. It follows with the answer of the platform. If the name belongs to a connector at another address, for example after a move to another namespace, the platform keeps the old address: change it there.
- In Argo CD, neither the Job of an earlier version nor an open registration changes the state of the application. Without pruning, the earlier Jobs stay in the cluster until you delete them.

The values that only charts have:

| Value | Meaning |
|---|---|
| `existingSecret` | Secret to read the credentials from instead of the one the chart creates |
| `secret.data`, `secret.existingSecret` | Variables from a Secret of the chart or from an existing one |
| `trusted.certificates`, `trusted.existingSecret` | Trusted certificates as text, or the `name` and `key` (by default `ca.crt`) of an existing Secret |
| `database`, `httpProxy`, `httpsProxy`, `noProxy`, `otel`, `tracing` | Database connection, outbound proxy and tracing |
| `curl.image` | Image of the registration Job and of the test pod; without it there is no test pod |
| `global.*` | Values shared by the charts of a release; they win over the values of the chart, and lists are joined |

A chart reads the global proxy and the global trusted certificates only when its own `values.yaml` has the keys `httpProxy`, `httpsProxy`, `noProxy` or `trusted`. The setting `proxy` stands for the three keys of the proxy.

With `global.trusted.platformSecret: true`, a chart with the setting `trustedCertificates.fixedNames` reads the Secret `trusted-certificates`, key `ca.crt`, also when neither `global.trusted.certificates` nor its own `trusted` values are set. The `ilm` chart creates this Secret and sets the value. The connector chart does not know the content, so a change of certificates that are set only under `core` does not restart the connector.

### A chart with its own workload

The library renders only a Deployment. A chart that needs another workload, such as a StatefulSet, keeps its own template for the workload, and for every other object that the library does not render as needed. For the rest, it includes single templates of the library instead of `chart-lib.connector`. This example shows only the parts that come from the library:

```yaml
{{- $context := dict "root" . "settings" (include "chart-lib.connector.settings" (list . "example-connector.settings") | fromJson) }}
apiVersion: apps/v1
kind: StatefulSet
metadata:
  {{- include "chart-lib.connector.metadata" (dict "context" $context "name" "example") | nindent 2 }}
spec:
  template:
    metadata:
      {{- include "chart-lib.connector.podMetadata" $context | nindent 6 }}
---
{{ include "chart-lib.connector.networkPolicy" $context }}
```

| Template | Argument | Result |
|---|---|---|
| `chart-lib.connector.networkPolicy`, `.podDisruptionBudget`, `.serviceMonitor`, `.registrationJob` | the context | The whole object, or nothing when the values do not enable it |
| `chart-lib.connector.metadata` | `context`, `name`, optionally `labels` and `annotations` | Name, labels and annotations of an object |
| `chart-lib.connector.podMetadata` | the context | Labels and annotations of the pod |
| `chart-lib.connector.selectorLabels` | the root, `.` | The two labels for the selector of the workload and of the Service |
| `chart-lib.connector.replicas` | the context | Number of replicas from the values, or nothing with autoscaling |
| `chart-lib.connector.curlPodLabels` | `context`, `component` | Labels of a pod that the Service must not select, such as a test pod |

These objects fit the workload of the chart under these conditions:

- The pod has the labels of `chart-lib.connector.podMetadata`, and the Service those of `chart-lib.connector.metadata`. The objects select them by `app.kubernetes.io/name` and `app.kubernetes.io/instance`.
- The selector of the Service matches the pod: use `chart-lib.connector.selectorLabels`.
- The connector listens on `service.port`, and the Service publishes the same port under the name `http`.
- The Service has the full name of the library with `-` for each dot, or the setting `names.service` holds its name.
- The workload takes its number of replicas from `chart-lib.connector.replicas`. The registration Job uses the same template and is left out for 0.

Do not use `chart-lib.connector.metadata` in `volumeClaimTemplates`: its labels change with the chart version, and Kubernetes refuses a change of a claim template.

### Values of older connector charts

The values that the connector charts had before keep working. When both are set, the new one wins. An empty map or list counts as not set.

| Older value | New value |
|---|---|
| `replicaCount` | `replicas` |
| `image.resources` | `resources` |
| `image.probes` | `probes`; a probe in it replaces the default one as a whole |
| `image.securityContext`, `podSecurityContext` | `securityContext` |
| `podDisruptionBudget`, `terminationGracePeriodSeconds` | `lifecycle` |
| `additionalEnv.variables` | `env` |
| `additionalEnv.secrets`, `additionalEnv.configMaps` | `secretRefs`, `configMapRefs` |
| `additionalVolumes`, `additionalVolumeMounts` | `volumes` as a list |
| `sidecarContainers` | `sidecars` |

For the lists, both are rendered. In `env`, a variable replaces an older one with the same name. It can extend the value it replaces: `NO_PROXY` with the value `$(NO_PROXY),vault.internal` adds a host. The replaced value is then in the container as `NO_PROXY_PREVIOUS_1`.

Each variable stands behind those it refers to with `$(NAME)`, so a reference gets the last value that the chart or the values give `NAME`. In the older charts, a reference before that value got an earlier one, for example from a ConfigMap. To refer to the earlier value, give the two variables different names.

The username and the password in `database` and the setting `secret.data` take only UTF-8 text; other bytes are changed. Put such a value in a Secret of your own and use `existingSecret`.

Helm removes a key that a user sets to `null`, and the templates cannot tell this from a chart without the key. A chart without `image.securityContext` gets the restricted security context, one without `serviceAccount.create` gets a ServiceAccount, and one without `httpProxy` does not get the global proxy. A chart that has these keys therefore sets `legacyValues` and `proxy` to `true`. Then `null` means not set, as before: no security context, no ServiceAccount, and the proxy of `global`. With `legacyValues`, an empty `image.pullPolicy` is left to Kubernetes, as before.

A chart that has `image.securityContext` in its values keeps its security contexts as they are. Once `securityContext` has a field, every container, sidecars and init containers included, gets a context that meets the restricted Pod Security Standard, as with the operator.

The update strategy comes from `strategy`. A chart that needs `Recreate` also has it in the setting `strategy`, because `helm upgrade --reuse-values` does not read a new default of `values.yaml`.

## Test

[`tests/consumer`](tests/consumer) is a chart that calls every helper except the connector templates. [`tests/connector`](tests/connector) is a connector chart, and [`tests/alias`](tests/alias) has it as a dependency under an alias. The tests need the [helm-unittest](https://github.com/helm-unittest/helm-unittest) plugin:

```bash
helm dependency update tests/consumer
helm unittest --strict tests/consumer
helm dependency update tests/connector
helm unittest --strict tests/connector
helm dependency update tests/alias
helm unittest --strict tests/alias
```

[`tests/operator`](tests/operator) renders the same input with the connector templates and with the builders of the operator, and compares the objects. It needs Go and a checkout of the operator:

```bash
tests/operator/run.sh ../operator
```

`Check PR` runs it against the operator commit pinned in [`check_pr.yml`](.github/workflows/check_pr.yml). When the `Connector` resource changes, update the commit there.

The expected output is kept in `tests/consumer/tests/__snapshot__`. When a change of the output is intended, run the tests with `--update-snapshot` and commit the snapshots.

## Release

`chart-lib` uses semantic versions. A change that breaks a calling chart, such as a renamed helper or a changed argument, needs a major version.

A push to `main` that changes the chart publishes its `-develop` version. To release:

1. Open a pull request from a branch whose name starts with `release` that removes `-develop` from `version` in `charts/chart-lib/Chart.yaml`. After the merge, the `Publish Chart` run on `main` passes without publishing the chart, because only `-develop` versions are published from a branch.
2. Tag the merged commit with exactly that version, for example `2.0.0`. The tag run publishes the chart and signs it with cosign.
3. Set the next `-develop` version with the next change of the chart.

The charts are released in this order, each only when it changed:

1. `chart-lib` in this repository
2. [`messaging-rabbitmq`](https://github.com/OmniTrustILM/messaging-rabbitmq), which `scheduler-service` and `provisioning-rabbitmq` also use
3. the charts of the other components and connectors in their own repositories, in any order
4. the umbrella chart `ilm` in [helm-charts](https://github.com/OmniTrustILM/helm-charts)

## License

[Apache License 2.0](LICENSE.md)
