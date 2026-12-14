/*
SPDX-FileCopyrightText: Red Hat

SPDX-License-Identifier: Apache-2.0
*/

// Package thanos runs PromQL instant and range queries against a Thanos (or
// Prometheus) HTTP query API. It is deliberately HTTP-only: the O-RAN
// performance MVP reads through /api/v1/query and /api/v1/query_range, and
// StoreAPI is deferred until a mapping proves it needs store-level reads.
package thanos
