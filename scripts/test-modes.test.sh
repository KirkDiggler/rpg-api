#!/bin/bash
# Check the Docker boundary with real test binaries, and Make's integration
# dispatch/exit status without starting containers. No daemon is stopped.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

# Invalid TLS configuration makes every Docker-client discovery strategy fail,
# including fallback to a local socket. DOCKER_HOST alone permits fallback.
# No -run filter: the existing Docker tests must reach their short-mode skips.
if ! (
	cd "$ROOT"
	DOCKER_HOST="unix://$WORK/no-docker.sock" \
	DOCKER_TLS_VERIFY=1 DOCKER_CERT_PATH="$WORK/missing-certs" \
		go test -v -short -count=1 ./internal/integration/character \
		./internal/integration/harness ./internal/integration/sessionpresentation
) >"$WORK/short.log" 2>&1; then
	cat "$WORK/short.log" >&2
	fail 'short-mode packages must run without a usable Docker client'
fi
# A blanket successful exit from TestMain must not masquerade as a test run.
for test in TestCharacterCreationSuite TestHarness_StartsAndConnects TestSharedThrowCrossesServerInstances; do
	grep -Fq -- "--- SKIP: $test " "$WORK/short.log" \
		|| fail "$test did not reach its short-mode skip"
done
grep -Fq -- '--- PASS: TestServer_Close_BorrowedContainer_NeverTerminates ' "$WORK/short.log" \
	|| fail 'short mode must still execute the Docker-free harness tests'

mkdir "$WORK/bin"
cat >"$WORK/bin/go" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >>"$COMMAND_LOG"
exit "${GO_TEST_EXIT:-0}"
EOF
cat >"$WORK/bin/docker" <<'EOF'
#!/bin/bash
echo "$*" >>"$DOCKER_LOG"
exit 99
EOF
chmod +x "$WORK/bin/go" "$WORK/bin/docker"
export COMMAND_LOG="$WORK/go.log" DOCKER_LOG="$WORK/docker.log"

if ! PATH="$WORK/bin:$PATH" GO_TEST_EXIT=0 make --no-print-directory -C "$ROOT" test-integration >"$WORK/make.log" 2>&1; then
	cat "$WORK/make.log" >&2
	fail 'integration command failed with a passing test runner'
fi
[ ! -e "$DOCKER_LOG" ] || fail 'integration target must leave container ownership to the harness'
grep -Fxq 'test -v -race ./internal/integration/...' "$COMMAND_LOG" \
	|| fail 'integration target must run the integration packages without -short or a build tag'

if PATH="$WORK/bin:$PATH" GO_TEST_EXIT=23 make --no-print-directory -C "$ROOT" test-integration >"$WORK/make-failure.log" 2>&1; then
	fail 'integration target hid a failing test runner'
fi

echo 'test mode boundary checks: PASS'
