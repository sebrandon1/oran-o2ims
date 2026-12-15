<!--
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
-->

# O-Cloud Manager

<!-- markdownlint-disable MD033 -->
<a href="https://github.com/o-ran-sc/it-test/tree/master/test_scripts/O2IMS_Compliance_Test"><img alt="100%" src="https://img.shields.io/badge/O--RAN_SC_O2_IMS_Automated_Test_Compliance-100%25-green"/></a>
<!-- markdownlint-enable MD033 -->

The O-Cloud Manager is an implementation of the O-RAN O2 IMS API on top of OpenShift
and Advanced Cluster Management (ACM). It provides lifecycle management for O-Cloud
infrastructure, including bare-metal server inventory, cluster provisioning and
configuration, firmware management, and alarm monitoring — all exposed through
O-RAN compliant REST APIs.

## Workflow Overview

The typical workflow for deploying and managing clusters with the O-Cloud Manager is:

1. **Setup** — Install prerequisites, deploy the operator, prepare the GitOps
   repository, onboard bare-metal servers, and define cluster templates.
2. **Provision** — Create a ProvisioningRequest to allocate hardware, apply firmware
   settings, and install a cluster.
3. **Operate** — Perform Day-2 configuration changes, firmware updates, and cluster
   upgrades on running clusters.
4. **Monitor** — Use the O2 IMS REST APIs to query inventory, track cluster status,
   and monitor alarms.

## User Guide

### Setup

- [Prerequisites](./docs/user-guide/prereqs.md)
- [Environment Setup](./docs/user-guide/environment-setup.md)
- [GitOps Repository Layout and Setup](./docs/user-guide/gitops-layout-and-setup.md)
- [Server Onboarding](./docs/user-guide/server-onboarding.md)
- [Handling Secrets](./docs/user-guide/secrets-management.md)
- [Template Overview](./docs/user-guide/template-overview.md)

### Cluster Provisioning

- [Cluster Provisioning](./docs/user-guide/cluster-provisioning.md)
- [Image-Based Installation (IBI)](./docs/user-guide/ibi-based-cluster-provisioning.md)

### Day-2 Operations

- [Day-2 Cluster Configuration](./docs/user-guide/cluster-configuration.md)
- [Firmware Update Workflow](./docs/user-guide/firmware-update-workflow.md)
- [Cluster Upgrade](./docs/user-guide/upgrade.md)

### APIs

- [API Overview](./docs/user-guide/api-overview.md) — authentication, filtering, field selection
- [Inventory API](./docs/user-guide/inventory-api.md) — locations, sites, pools, resources
- [Cluster API](./docs/user-guide/cluster-api.md) — node clusters, cluster resources
- [Alarms API](./docs/user-guide/alarms-user-guide.md)

### Troubleshooting

- [Troubleshooting](./docs/troubleshooting.md)
- [Must-Gather](./docs/user-guide/must-gather.md)
- [Uninstall](./docs/user-guide/uninstall.md)

### Reference

- [Glossary](./docs/user-guide/glossary.md)
- [Design proposals](./docs/proposals/README.md) — proposal index and implementation status
- [Example IBI live ISO server setup](./docs/user-guide/ibi-live-iso-server-example.md) —
  optional, unsupported example using separate server and upload accounts

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development workflow, testing requirements,
and pull request guidelines.

### Maintainer Guides

- [Seed-generation tools image](./docs/dev/seed-generation-tools-image.md) — image
  qualification, related image metadata, and digest refresh ownership

### Developer Guides

- [Local environment setup with ACM](./docs/dev/env_acm.md)
- [Local environment setup with kcli](./docs/dev/env_kcli.md)
- [Local environment setup with dev-scripts](./docs/dev/env_devscripts.md)
- [Debugging](./docs/dev/debugging.md)
- [E2E test overview](./docs/dev/e2e-test-overview.md)
- [Prometheus metrics](./docs/dev/prometheus-metrics.md)
- [TLS configuration](./docs/dev/tls-configuration.md)
- [External dependencies](./docs/dev/external-dependencies.md)
- [Logging](./docs/dev/logging/README.md) — standards, quick reference, examples,
  and the migration guide

## Submodules

This repo uses submodules to pull in konflux scripts from another repo. The
`sync-git-submodules` Makefile target runs `git submodule sync --recursive` and
`git submodule update --init --recursive`; the dependency-update targets depend
on it, so submodules are downloaded and kept up to date automatically in the
developer workflow.
If you want to skip that step — for example, while working on something related
to the submodules themselves — set `SKIP_SUBMODULE_SYNC` to `yes` on the `make`
command-line, such as:

```console
$ make SKIP_SUBMODULE_SYNC=yes ci-job
Update dependencies
hack/update_deps.sh
Skipping submodule sync
hack/install_test_deps.sh
...
```
