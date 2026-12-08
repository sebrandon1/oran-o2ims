#!/usr/bin/env bash
# SPDX-FileCopyrightText: Red Hat
#
# SPDX-License-Identifier: Apache-2.0
#
# smoke-test.sh verifies that a live oran-o2ims deployment is functional.
# It works against any OpenShift cluster with the operator installed (either
# through `make deploy` or through the smoke-quick-ocp workflow), not just CRC.
#
# The alarm server starts by syncing alerts from ACM Alertmanager. Without ACM
# Observability that sync fails and the alarm server exits, so on clusters
# without ACM the alarm server is expected to be the only unhealthy component.
# --require-acm turns that tolerance into a hard failure.

set -uo pipefail

NS="oran-o2ims"
INVENTORY="default"
TIMEOUT=900
REQUIRE_ACM=false
DO_API=true
DIAG_DIR="${RUNNER_TEMP:-/tmp}/o2ims-smoke-diag"
OC="${OC:-oc}"

ACM_NAMESPACE="open-cluster-management-observability"
ACM_MCO_NAME="observability"

EXPECTED_DEPLOYMENTS=(
  postgres-server
  resource-server
  cluster-server
  alarms-server
  artifacts-server
  provisioning-server
  hardwaremanager-server
)

EXPECTED_CRDS=(
  inventories.ocloud.openshift.io
  locations.ocloud.openshift.io
  ocloudsites.ocloud.openshift.io
  resourcepools.ocloud.openshift.io
  hardwareprofiles.clcm.openshift.io
  nodeallocationrequests.clcm.openshift.io
  allocatednodes.clcm.openshift.io
  clustertemplates.clcm.openshift.io
  provisioningrequests.clcm.openshift.io
)

# Added after some releases, so an older installed build legitimately lacks it.
OPTIONAL_CRDS=(
  firmwarecatalogs.clcm.openshift.io
)

PF_PIDS=()

usage() {
  cat <<'EOF'
Usage: hack/smoke-test.sh [options]

Options:
  --namespace NAME        Operator namespace (default: oran-o2ims)
  --inventory NAME        Inventory CR name (default: default)
  --require-acm           Fail when ACM Observability is absent
  --timeout SECONDS       Overall deadline (default: 900)
  --diagnostics-dir DIR   Where to write diagnostics on failure
  --no-api                Skip the authenticated API check
  -h, --help              Show this help
EOF
}

log() {
  printf '[smoke] %s\n' "$*"
}

stop_port_forwards() {
  local pid
  for pid in "${PF_PIDS[@]:-}"; do
    if [[ -n "${pid}" ]]; then
      kill "${pid}" 2>/dev/null || true
      wait "${pid}" 2>/dev/null || true
    fi
  done
  PF_PIDS=()
}

dump_diagnostics() {
  mkdir -p "${DIAG_DIR}"
  log "Writing diagnostics to ${DIAG_DIR}"

  "${OC}" -n "${NS}" get deploy,po,svc,ingress,events -o wide \
    >"${DIAG_DIR}/resources.txt" 2>&1 || true
  "${OC}" -n "${NS}" get inventory "${INVENTORY}" -o yaml \
    >"${DIAG_DIR}/inventory.yaml" 2>&1 || true

  local deploy
  for deploy in "${EXPECTED_DEPLOYMENTS[@]}" oran-o2ims-controller-manager; do
    "${OC}" -n "${NS}" logs "deploy/${deploy}" --all-containers --tail=300 \
      >"${DIAG_DIR}/${deploy}.log" 2>&1 || true
    "${OC}" -n "${NS}" logs "deploy/${deploy}" --all-containers --previous --tail=300 \
      >>"${DIAG_DIR}/${deploy}.log" 2>&1 || true
  done

  "${OC}" adm inspect "ns/${NS}" --dest-dir="${DIAG_DIR}/inspect" >/dev/null 2>&1 || true
}

fail() {
  log "FAIL: $*"
  stop_port_forwards
  dump_diagnostics
  exit 1
}

check_deadline() {
  if ((SECONDS >= TIMEOUT)); then
    fail "overall timeout of ${TIMEOUT}s exceeded"
  fi
}

PF_PORT=""

start_port_forward() {
  # start_port_forward <resource> <remote-port>
  # Picks a free local port chosen by oc and leaves it in PF_PORT.
  local resource="$1"
  local remote="$2"
  local log pid port
  log="$(mktemp)"
  "${OC}" -n "${NS}" port-forward "${resource}" ":${remote}" >"${log}" 2>&1 &
  pid=$!
  PF_PIDS+=("${pid}")
  port=""
  for _ in $(seq 1 60); do
    port="$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9][0-9]*\) ->.*/\1/p' "${log}" | head -n1)"
    [[ -n "${port}" ]] && break
    if ! kill -0 "${pid}" 2>/dev/null; then
      cat "${log}" >&2
      rm -f "${log}"
      fail "port-forward to ${resource} exited"
    fi
    sleep 0.5
  done
  rm -f "${log}"
  [[ -n "${port}" ]] || fail "could not determine the local port for ${resource}"
  PF_PORT="${port}"
}

wait_for() {
  # wait_for <description> <timeout-seconds> <command...>
  local description="$1"
  local limit="$2"
  shift 2
  local waited=0
  until "$@" >/dev/null 2>&1; do
    sleep 5
    waited=$((waited + 5))
    check_deadline
    if ((waited >= limit)); then
      fail "timed out after ${limit}s waiting for ${description}"
    fi
  done
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --namespace)
      NS="$2"
      shift 2
      ;;
    --inventory)
      INVENTORY="$2"
      shift 2
      ;;
    --require-acm)
      REQUIRE_ACM=true
      shift
      ;;
    --timeout)
      TIMEOUT="$2"
      shift 2
      ;;
    --diagnostics-dir)
      DIAG_DIR="$2"
      shift 2
      ;;
    --no-api)
      DO_API=false
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      usage >&2
      exit 2
      ;;
  esac
done

trap stop_port_forwards EXIT

mkdir -p "${DIAG_DIR}"

for tool in "${OC}" curl jq; do
  command -v "${tool}" >/dev/null 2>&1 || fail "required tool not found: ${tool}"
done

"${OC}" whoami >/dev/null 2>&1 || fail "cannot reach a cluster with ${OC}"

log "Checking CRDs"
for crd in "${EXPECTED_CRDS[@]}"; do
  check_deadline
  "${OC}" wait --for=condition=Established "crd/${crd}" --timeout=120s \
    >/dev/null 2>&1 || fail "CRD ${crd} did not become Established"
done
for crd in "${OPTIONAL_CRDS[@]}"; do
  if ! "${OC}" get "crd/${crd}" >/dev/null 2>&1; then
    log "WARN: optional CRD ${crd} is not installed (older build?)"
  fi
done

log "Waiting for the controller manager"
"${OC}" -n "${NS}" rollout status deploy/oran-o2ims-controller-manager --timeout=600s \
  >/dev/null 2>&1 || fail "controller manager did not become available"

log "Waiting for the Inventory status"
CLUSTER_ID=""
INGRESS_HOST=""
waited=0
while [[ -z "${CLUSTER_ID}" || -z "${INGRESS_HOST}" ]]; do
  CLUSTER_ID="$("${OC}" -n "${NS}" get inventory "${INVENTORY}" \
    -o jsonpath='{.status.clusterID}' 2>/dev/null || true)"
  INGRESS_HOST="$("${OC}" -n "${NS}" get inventory "${INVENTORY}" \
    -o jsonpath='{.status.ingressHost}' 2>/dev/null || true)"
  [[ -n "${CLUSTER_ID}" && -n "${INGRESS_HOST}" ]] && break
  sleep 5
  waited=$((waited + 5))
  check_deadline
  ((waited >= 420)) && fail "Inventory ${INVENTORY} status was not populated within 420s"
done

CLUSTER_VERSION_ID="$("${OC}" get clusterversion version -o jsonpath='{.spec.clusterID}' 2>/dev/null || true)"
[[ -n "${CLUSTER_VERSION_ID}" ]] || fail "cannot read clusterversion/version spec.clusterID"
[[ "${CLUSTER_ID}" == "${CLUSTER_VERSION_ID}" ]] ||
  fail "Inventory clusterID ${CLUSTER_ID} does not match cluster ${CLUSTER_VERSION_ID}"
[[ "${INGRESS_HOST}" == o2ims.apps.* ]] ||
  fail "unexpected Inventory ingressHost: ${INGRESS_HOST}"
log "Inventory clusterID=${CLUSTER_ID} ingressHost=${INGRESS_HOST}"

HAVE_ACM=false
if "${OC}" get multiclusterobservability "${ACM_MCO_NAME}" >/dev/null 2>&1 &&
  "${OC}" -n "${ACM_NAMESPACE}" get svc alertmanager >/dev/null 2>&1; then
  HAVE_ACM=true
fi
if [[ "${REQUIRE_ACM}" == true && "${HAVE_ACM}" != true ]]; then
  fail "--require-acm was set but ACM Observability/Alertmanager was not found"
fi
log "ACM Observability present: ${HAVE_ACM}"

log "Checking runtime deployments"
for deploy in "${EXPECTED_DEPLOYMENTS[@]}"; do
  "${OC}" -n "${NS}" get "deploy/${deploy}" >/dev/null 2>&1 ||
    fail "expected deployment ${deploy} does not exist"
done

for deploy in "${EXPECTED_DEPLOYMENTS[@]}"; do
  [[ "${deploy}" == "alarms-server" ]] && continue
  check_deadline
  "${OC}" -n "${NS}" rollout status "deploy/${deploy}" --timeout=300s \
    >/dev/null 2>&1 || fail "deployment ${deploy} did not become available"
done

if [[ "${HAVE_ACM}" == true ]]; then
  "${OC}" -n "${NS}" rollout status deploy/alarms-server --timeout=300s \
    >/dev/null 2>&1 || fail "deployment alarms-server did not become available (ACM is present)"
  # The startup message may have scrolled out of the tail window on a
  # long-running deployment; the hourly sync message proves the same thing.
  alarm_logs="$("${OC}" -n "${NS}" logs deploy/alarms-server --all-containers --tail=5000 2>&1 || true)"
  grep -qE "Successfully did the first sync and configured alertmanager|Alertmanager synced successfully" \
    <<<"${alarm_logs}" || fail "alarms-server did not report a successful ACM alert sync"
else
  log "ACM absent: expecting alarms-server to crash-loop"
  restarts=0
  waited=0
  while ((restarts < 1)); do
    restarts="$("${OC}" -n "${NS}" get pods -l app=alarms-server \
      -o jsonpath='{range .items[*]}{.status.containerStatuses[*].restartCount}{"\n"}{end}' 2>/dev/null |
      awk '{total += $1} END {print total + 0}')"
    ((restarts >= 1)) && break
    sleep 5
    waited=$((waited + 5))
    check_deadline
    ((waited >= 300)) && fail "alarms-server never restarted; expected an ACM alert-sync failure"
  done
  alarm_logs="$("${OC}" -n "${NS}" logs -l app=alarms-server --tail=200 2>&1 || true)"
  grep -qE "failed to run initial alert sync|failed to create k8s client" \
    <<<"${alarm_logs}" || fail "alarms-server did not log the expected ACM alert-sync failure"
fi

UNHEALTHY="$("${OC}" -n "${NS}" get deploy -o json | jq -r \
  --argjson expected "$(printf '%s\n' "${EXPECTED_DEPLOYMENTS[@]}" | jq -R . | jq -s .)" '
    [.items[]
     | select(.metadata.name as $n | $expected | index($n))
     | select((([.status.conditions[]? | select(.type == "Available") | .status][0]) // "False") != "True")
     | .metadata.name] | join(" ")')"

if [[ "${HAVE_ACM}" == true ]]; then
  [[ -z "${UNHEALTHY}" ]] || fail "unhealthy deployments with ACM present: ${UNHEALTHY}"
else
  [[ "${UNHEALTHY}" == "alarms-server" ]] ||
    fail "expected alarms-server to be the only unhealthy deployment, got: '${UNHEALTHY:-none}'"
fi

log "Checking Services and Ingress"
for svc in "${EXPECTED_DEPLOYMENTS[@]}"; do
  "${OC}" -n "${NS}" get "svc/${svc}" >/dev/null 2>&1 || fail "expected Service ${svc} does not exist"
done

RESOURCE_PORT="$("${OC}" -n "${NS}" get svc/resource-server -o jsonpath='{.spec.ports[0].port}')"
[[ "${RESOURCE_PORT}" == "8443" ]] || fail "resource-server port is ${RESOURCE_PORT}, expected 8443"
DB_PORT="$("${OC}" -n "${NS}" get svc/postgres-server -o jsonpath='{.spec.ports[0].port}')"
[[ "${DB_PORT}" == "5432" ]] || fail "postgres-server port is ${DB_PORT}, expected 5432"

INGRESS_HOST_SPEC="$("${OC}" -n "${NS}" get ingress/oran-o2ims-ingress -o jsonpath='{.spec.rules[0].host}')"
[[ "${INGRESS_HOST_SPEC}" == "${INGRESS_HOST}" ]] ||
  fail "Ingress host ${INGRESS_HOST_SPEC} does not match Inventory ingressHost ${INGRESS_HOST}"
ingress_backends="$("${OC}" -n "${NS}" get ingress/oran-o2ims-ingress \
  -o jsonpath='{.spec.rules[0].http.paths[*].backend.service.name}')"
grep -q resource-server <<<"${ingress_backends}" ||
  fail "Ingress has no resource-server backend"

log "Checking controller manager health endpoints"
start_port_forward deploy/oran-o2ims-controller-manager 8081
HEALTH_PORT="${PF_PORT}"
wait_for "controller-manager /healthz" 60 \
  curl -sf "http://127.0.0.1:${HEALTH_PORT}/healthz"
[[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${HEALTH_PORT}/readyz")" == "200" ]] ||
  fail "controller-manager /readyz did not return 200"

if [[ "${DO_API}" == true ]]; then
  log "Checking the authenticated inventory API"
  "${OC}" -n "${NS}" create sa o2ims-smoke-reader --dry-run=client -o yaml |
    "${OC}" apply -f - >/dev/null
  cat <<EOF | "${OC}" apply -f - >/dev/null
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: o2ims-smoke-reader
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: oran-o2ims-reader-role
subjects:
  - kind: ServiceAccount
    name: o2ims-smoke-reader
    namespace: ${NS}
EOF

  start_port_forward svc/resource-server 8443
  API_PORT="${PF_PORT}"
  wait_for "resource-server port-forward" 60 \
    curl -sk "https://127.0.0.1:${API_PORT}/"

  # Current builds set --audience=resource-server; older builds accept the
  # default Kubernetes audience. Try the former, then fall back to the latter.
  TOKEN="$("${OC}" -n "${NS}" create token o2ims-smoke-reader \
    --audience=resource-server --duration=10m)" ||
    fail "could not mint a service-account token"
  HTTP_CODE="$(curl -sk -o "${DIAG_DIR}/api-versions.json" -w '%{http_code}' \
    -H "Authorization: Bearer ${TOKEN}" \
    "https://127.0.0.1:${API_PORT}/O2ims_infrastructureInventory/api_versions")"
  if [[ "${HTTP_CODE}" != "200" ]]; then
    log "audience=resource-server was rejected (${HTTP_CODE}); retrying with the default audience"
    TOKEN="$("${OC}" -n "${NS}" create token o2ims-smoke-reader --duration=10m)" ||
      fail "could not mint a default-audience service-account token"
    HTTP_CODE="$(curl -sk -o "${DIAG_DIR}/api-versions.json" -w '%{http_code}' \
      -H "Authorization: Bearer ${TOKEN}" \
      "https://127.0.0.1:${API_PORT}/O2ims_infrastructureInventory/api_versions")"
  fi
  [[ "${HTTP_CODE}" == "200" ]] ||
    fail "authenticated api_versions returned ${HTTP_CODE}, expected 200"
  jq -e '.apiVersions | length > 0' "${DIAG_DIR}/api-versions.json" >/dev/null 2>&1 ||
    fail "api_versions response is not JSON with apiVersions entries"

  ANON_CODE="$(curl -sk -o /dev/null -w '%{http_code}' \
    "https://127.0.0.1:${API_PORT}/O2ims_infrastructureInventory/api_versions")"
  [[ "${ANON_CODE}" == "401" ]] ||
    fail "anonymous api_versions returned ${ANON_CODE}, expected 401"

  "${OC}" delete clusterrolebinding o2ims-smoke-reader --ignore-not-found >/dev/null 2>&1 || true
  "${OC}" -n "${NS}" delete sa o2ims-smoke-reader --ignore-not-found >/dev/null 2>&1 || true
fi

stop_port_forwards

log "PASS"
log "  namespace:      ${NS}"
log "  clusterID:      ${CLUSTER_ID}"
log "  ingressHost:    ${INGRESS_HOST}"
log "  ACM present:    ${HAVE_ACM}"
if [[ "${HAVE_ACM}" == true ]]; then
  log "  deployment health: all 7 runtime deployments Available"
else
  log "  deployment health: 6 runtime deployments Available, alarms-server crash-looping (no ACM)"
fi
