#!/bin/bash
# SPDX-FileCopyrightText: Copyright The Cago Authors
# SPDX-License-Identifier: Apache-2.0
#
# Builds Cago's Minimal and Golden Images (ADR-0006, ADR-0014) from Debian's
# genericcloud image with virt-customize, without booting them:
#
#   go run ./hack/toolscripts TOOLS_DIR
#   images/debian13/build.sh ARCH TOOLS_DIR OUT_DIR VERSION
#
# ARCH is amd64 or arm64, and must be the build host's: the Tools' scripts run
# inside the image. VERSION (e.g. 20261206) names the files.
set -euo pipefail

arch=${1:?amd64 or arm64}
tools=$(cd "${2:?directory of the default Tools scripts}" && pwd)
out=${3:?output directory}
version=${4:?version, e.g. 20261206}
here=$(cd "$(dirname "$0")" && pwd)

# shellcheck source=base.env
. "$here/base.env"
url_var=BASE_URL_$arch
sum_var=BASE_SHA512_$arch
base_url=${!url_var:?unknown architecture $arch}
base_sum=${!sum_var}

export LIBGUESTFS_BACKEND=direct
mkdir -p "$out"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

echo "== base: $base_url"
curl -fL --retry 3 -o "$work/base.qcow2" "$base_url"
echo "$base_sum  $work/base.qcow2" | sha512sum -c -

# The image's resolv.conf points at systemd-resolved, which does not run
# while virt-customize works: use QEMU's user network DNS meanwhile, and put
# the image's back afterwards.
dns_on=(--run-command 'mv /etc/resolv.conf /etc/resolv.conf.cago && echo "nameserver 10.0.2.3" >/etc/resolv.conf')
dns_off=(--run-command 'rm /etc/resolv.conf && mv /etc/resolv.conf.cago /etc/resolv.conf')

echo "== minimal: what Cago itself needs"
cp "$work/base.qcow2" "$work/minimal.qcow2"
virt-customize -a "$work/minimal.qcow2" "${dns_on[@]}" \
	--run-command 'apt-get update -q -o APT::Update::Error-Mode=any' \
	--run-command 'DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends rsync sshfs fuse3' \
	--upload "$here/90-cago.conf:/etc/sysctl.d/90-cago.conf" \
	--run-command 'systemctl disable apt-daily.timer apt-daily-upgrade.timer' \
	--run-command 'DEBIAN_FRONTEND=noninteractive apt-get purge -y -q unattended-upgrades || true' \
	--run-command 'apt-get clean && rm -rf /var/lib/apt/lists/*' \
	"${dns_off[@]}" \
	--truncate /etc/machine-id

echo "== golden: the minimal image with the default Tools"
cp "$work/minimal.qcow2" "$work/golden.qcow2"
runs=()
for script in "$tools"/*.sh; do
	runs+=(--run "$script")
done
virt-customize -a "$work/golden.qcow2" "${dns_on[@]}" "${runs[@]}" \
	--run-command 'apt-get clean && rm -rf /var/lib/apt/lists/* /root/.npm /tmp/*' \
	"${dns_off[@]}" \
	--truncate /etc/machine-id

echo "== check"
virt-customize -a "$work/minimal.qcow2" --no-network \
	--run-command 'command -v rsync sshfs && ! command -v node'
virt-customize -a "$work/golden.qcow2" --no-network \
	--run-command 'command -v rsync sshfs git rg jq unzip gcc && node --version && dpkg -s fonts-noto-cjk >/dev/null'

for kind in minimal golden; do
	name="cago-debian13-$kind-$arch-$version.qcow2"
	echo "== $name"
	virt-sparsify --in-place "$work/$kind.qcow2"
	qemu-img convert -c -O qcow2 "$work/$kind.qcow2" "$out/$name"
	(cd "$out" && sha512sum "$name" >"$name.sha512")
	ls -l "$out/$name"
done
