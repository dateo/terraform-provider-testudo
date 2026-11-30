#!/usr/bin/env bash
# Build, sign and publish a release from this machine with goreleaser and
# .goreleaser.yml: the same release .github/workflows/release.yml makes in
# GitHub Actions, for as long as Actions does not run for this repository.
# The private signing key never leaves this machine.
#
#   scripts/release-local.sh --snapshot   build everything, sign and publish
#                                         nothing (a dry run, no key needed)
#   scripts/release-local.sh v0.1.0       release the tag v0.1.0
#
# For a release:
#   - HEAD is the tag, the tree is clean, and the tag is pushed to origin.
#   - GPG_FINGERPRINT names the release key (default: the dateo key below).
#   - GITHUB_TOKEN may write releases to dateo/terraform-provider-testudo
#     (default: `gh auth token`).
#
# goreleaser is downloaded once (pinned, checksum-verified) into .tools/.
set -euo pipefail

goreleaser_version=v2.20.3
default_fingerprint=8BF7BE3AB8235413EFD39E3D0DDB67C1D404D116

root=$(cd "$(dirname "$0")/.." && pwd)
tools=$root/.tools
cd "$root"

# The release goes to GitHub. goreleaser refuses to run when it also finds
# a token for another forge in the environment, so those are not passed on.
unset GITLAB_TOKEN GITEA_TOKEN

log() { echo "release: $*" >&2; }
die() { log "$*"; exit 1; }

goreleaser_bin() {
	local bin=$tools/goreleaser-$goreleaser_version os arch asset tmp
	if [[ -x "$bin" ]]; then
		echo "$bin"
		return
	fi
	case "$(uname -s)" in
	Linux) os=Linux ;;
	Darwin) os=Darwin ;;
	*) die "unsupported OS $(uname -s)" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=x86_64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) die "unsupported architecture $(uname -m)" ;;
	esac
	asset=goreleaser_${os}_${arch}.tar.gz
	tmp=$(mktemp -d)
	# shellcheck disable=SC2064
	trap "rm -rf '$tmp'" RETURN
	log "downloading goreleaser $goreleaser_version"
	local base=https://github.com/goreleaser/goreleaser/releases/download/$goreleaser_version
	curl -fsSL -o "$tmp/$asset" "$base/$asset"
	curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"
	(cd "$tmp" && grep " $asset\$" checksums.txt | sha256sum -c --quiet) || die "goreleaser checksum mismatch"
	tar -xzf "$tmp/$asset" -C "$tmp" goreleaser
	mkdir -p "$tools"
	mv "$tmp/goreleaser" "$bin"
	echo "$bin"
}

snapshot() {
	local gr
	gr=$(goreleaser_bin)
	"$gr" release --snapshot --clean --skip=sign,publish
	# The manifest is not copied to dist/: goreleaser uploads it with the
	# release, and SHA256SUMS lists it.
	log "dry run done; dist/*_SHA256SUMS lists:"
	cat dist/*_SHA256SUMS >&2
}

release() {
	local tag=$1 fpr=${GPG_FINGERPRINT:-$default_fingerprint} gr
	[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "$tag is not a version tag such as v0.1.0"
	[[ -z "$(git status --porcelain)" ]] || die "the working tree is not clean"
	[[ "$(git describe --exact-match --tags HEAD 2>/dev/null)" == "$tag" ]] || die "HEAD is not the tag $tag: git checkout $tag"
	git ls-remote --exit-code --tags origin "refs/tags/$tag" >/dev/null || die "the tag $tag is not on origin: git push origin $tag"
	# Exact ref: a plain pattern would also match release/$tag.
	if git ls-remote --exit-code origin "refs/heads/$tag" >/dev/null 2>&1; then
		die "a branch named $tag exists on origin; the registry refuses a tag with a branch's name"
	fi

	command -v gpg >/dev/null || die "gpg not found"
	gpg --list-secret-keys "$fpr" >/dev/null 2>&1 || die "no secret key $fpr in this keyring"
	if [[ -z "${GITHUB_TOKEN:-}" ]]; then
		command -v gh >/dev/null || die "set GITHUB_TOKEN, or log in with gh"
		GITHUB_TOKEN=$(gh auth token) || die "gh auth token failed; log in with gh auth login"
		export GITHUB_TOKEN
	fi

	# goreleaser signs with gpg --batch, which cannot ask for the
	# passphrase. Sign something once here, interactively, so gpg-agent
	# holds it for the build.
	log "unlocking the release key $fpr (gpg asks for the passphrase)"
	printf 'unlock\n' | gpg --local-user "$fpr" --detach-sign --output /dev/null - ||
		die "signing with $fpr failed"

	gr=$(goreleaser_bin)
	GPG_FINGERPRINT=$fpr "$gr" release --clean

	local sums
	sums=$(ls dist/*_SHA256SUMS)
	gpg --verify "$sums.sig" "$sums" || die "the signature of $sums does not verify"
	log "released $tag: https://github.com/dateo/terraform-provider-testudo/releases/tag/$tag"
}

case "${1:-}" in
--snapshot) snapshot ;;
v*) release "$1" ;;
*) die "usage: scripts/release-local.sh --snapshot | vX.Y.Z" ;;
esac
