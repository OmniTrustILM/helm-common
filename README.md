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

Then run `helm dependency update` and call the helpers with `include`. The comment above most helpers in [`charts/chart-lib/templates`](charts/chart-lib/templates) shows an example call, and the templates in [`tests/consumer`](tests/consumer) call every helper.

### Upgrade from 2.1.0 or older

Up to 2.1.0, a pull secret named both in `global.image.pullSecrets` and in the pull secrets of an image is rendered twice. If such a release was installed with Helm 3, or with Helm 4 and `--server-side=false`, the first upgrade to a chart with a newer library removes this pull secret from the live Deployment, although Helm reports success. To keep it, use Helm 4 with `--server-side=true` for this upgrade, or run the same upgrade twice. Then check the Deployment:

```bash
kubectl get deployment <name> -o jsonpath='{.spec.template.spec.imagePullSecrets}'
```

## Helpers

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

## Test

[`tests/consumer`](tests/consumer) is a chart that calls every helper. Its tests need the [helm-unittest](https://github.com/helm-unittest/helm-unittest) plugin:

```bash
helm dependency update tests/consumer
helm unittest --strict tests/consumer
```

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
