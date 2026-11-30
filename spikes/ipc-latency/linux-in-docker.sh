#!/bin/sh
# WP0-H on Linux: runs the TestEcho tests (as root, so the different-uid subtest runs too) and run.sh inside a throwaway container. On the Studio this is a Linux VM under Docker Desktop on macOS, not a Linux machine.
#
#   rbuild sh spikes/ipc-latency/linux-in-docker.sh <image>
#
# <image> is a golang:1.27.4 Debian image (it ships g++). The source is mounted read-only and the container is removed when it exits.
set -eu
image=${1:?usage: linux-in-docker.sh <image>}
here=$(cd "$(dirname "$0")" && pwd)
echo "# docker: $(docker info --format '{{.OperatingSystem}}, kernel {{.KernelVersion}}, {{.NCPU}} CPUs, {{.MemTotal}} bytes')"
echo "# host: $(uname -srm), $(sysctl -n machdep.cpu.brand_string 2>/dev/null || true)"
echo "# host load: $(uptime)"
timeout 1800 docker run --rm --init --name "wp0h-ipc-$$" -v "$here":/src:ro -w /src \
	-e GOTOOLCHAIN=go1.27.4 -e GOFLAGS=-mod=readonly "$image" sh -euc '
		echo "# container: $(head -1 /etc/os-release), $(uname -srm), id $(id -u)"
		CGO_ENABLED=0 go test -count=1 -run TestEcho -v ./...
		sh run.sh
	'
echo "# host load after: $(uptime)"
