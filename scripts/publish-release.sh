#!/usr/bin/env bash
# Publish the GitHub release <tag> at <target> with the given assets. A release of the same tag is overwritten in place rather than refused, so a release workflow re-run for the same version replaces it: its assets are uploaded over the old ones, assets the new build no longer has are removed, and the title, notes and prerelease flag are replaced. Overwriting in place keeps the release page and every asset URL that is not renamed answering throughout, which deleting the release and creating it again would not while the new assets upload.
#
# The tag is never moved. Releases are triggered by pushing the tag (AGENTS.md「发版」), so <target> is the commit the tag already points at; a release whose tag points elsewhere is refused before anything is uploaded. Moving the ref used to rewrite an annotated tag into a lightweight one, and because the workflows run this with RELEASE_PUBLISH_TOKEN, a personal access token, the ref update raised a new tag push event that started a second full release run.
#
# Usage: publish-release.sh <tag> <target-commit> <title> <notes-file> <asset>...
# Environment: GH_TOKEN; PRERELEASE=true marks a prerelease; RELEASE_LATEST=false keeps the release from becoming the repository's latest. GH_REPO names the repository when the working directory is not a checkout of it.
# Written for bash 3.2 as well, the bash a macOS runner may start: no associative arrays, and an empty array is expanded guarded under `set -u`.
set -euo pipefail

[[ $# -ge 5 ]] || { echo "usage: publish-release.sh <tag> <target-commit> <title> <notes-file> <asset>..." >&2; exit 2; }
tag=$1 target=$2 title=$3 notes=$4
shift 4

flags=()
[[ "${PRERELEASE:-false}" == true ]] && flags+=(--prerelease)
[[ "${RELEASE_LATEST:-}" == false ]] && flags+=(--latest=false)

# 读取 tag 指向的提交，附注 tag 优先使用解引用后的提交。
# 从检出的远端 ref 读取，不调用 commits API：API 失败时可能把 JSON 错误正文
# 写到标准输出，而那不是提交 SHA。
listed=$(git ls-remote --tags origin "refs/tags/$tag" "refs/tags/$tag^{}")
tagged=$(awk -v ref="refs/tags/$tag" '$2 == ref "^{}" { peeled = $1 } $2 == ref { plain = $1 } END { print (peeled != "" ? peeled : plain) }' <<< "$listed")
if [[ -z "$tagged" ]]; then
  echo "Tag $tag was not found on origin; refusing to publish without the immutable tag" >&2
  exit 1
fi
if [[ "$tagged" != "$target" ]]; then
  echo "Tag $tag points at $tagged, not at $target; a release is published on the commit its tag names and the tag is never moved" >&2
  exit 1
fi

release_response=""
if release_response=$(gh api --include "repos/{owner}/{repo}/releases/tags/$tag" 2>&1); then
  release_exists=true
else
  release_status=$?
  release_code=$(sed -nE 's#^HTTP/[^ ]+[[:space:]]+([0-9]{3}).*#\1#p' <<< "$release_response" | tail -n 1)
  if [[ "$release_code" == 404 ]]; then
    release_exists=false
  else
    printf '%s\n' "$release_response" >&2
    exit "$release_status"
  fi
fi

if [[ "$release_exists" == false ]]; then
  gh release create "$tag" "$@" --target "$target" --title "$title" --notes-file "$notes" ${flags[@]+"${flags[@]}"}
  exit 0
fi

echo "Release $tag exists; overwriting it with this build" >&2
gh release upload "$tag" "$@" --clobber
uploaded=$(for asset in "$@"; do basename -- "$asset"; done)
while IFS= read -r name; do
  if [[ -n "$name" ]] && ! grep -qxF -- "$name" <<<"$uploaded"; then
    gh release delete-asset "$tag" "$name" --yes
  fi
done < <(gh release view "$tag" --json assets --jq '.assets[].name')
gh release edit "$tag" --title "$title" --notes-file "$notes" --prerelease="$([[ "${PRERELEASE:-false}" == true ]] && echo true || echo false)" \
  ${RELEASE_LATEST:+--latest="$RELEASE_LATEST"}
