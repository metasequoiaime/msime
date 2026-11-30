#!/usr/bin/env bash
# Make sure the release tag <tag> exists on the remote and names <target-commit>, right before a release workflow publishes it.
#
# A run triggered by pushing the tag finds it already there and does nothing. A run dispatched on main with the release dropdown set (scripts/release-ref.py) has no tag yet: this creates it as an annotated tag on the commit the run built, the same kind `git tag -a` and scripts/release-pr.sh --tag push. It goes through the API with GH_TOKEN set to the workflow's GITHUB_TOKEN on purpose: a ref created with GITHUB_TOKEN raises no push event, so the tag does not start a second, tag-triggered run of the same release. Do not pass RELEASE_PUBLISH_TOKEN (a personal access token) here.
#
# Whether the tag exists is asked of the checkout's origin with git ls-remote, not of the API: `gh api` prints the error body of a missing commit (HTTP 422) to stdout, so its output cannot tell a missing tag from one naming another commit, and an outage would look like either. ls-remote lists nothing for a missing tag and fails outright when the remote cannot be read. A tag that already names another commit is refused and nothing is published; the tag is never moved. The tag is fetched into the checkout afterwards, so later steps that read it see it.
#
# Usage: create-release-tag.sh <tag> <target-commit>, run inside a checkout of the repository (a sparse one is enough).
# Environment: GH_TOKEN (the workflow's GITHUB_TOKEN, with contents: write); GH_REPO names the repository for gh when it cannot tell from the checkout.
set -euo pipefail
[[ $# -eq 2 ]] || { echo "usage: create-release-tag.sh <tag> <target-commit>" >&2; exit 2; }
tag=$1 target=$2
[[ "$target" =~ ^[0-9a-f]{40}$ ]] || { echo "target must be a full commit SHA, not '$target'" >&2; exit 2; }

# The commit the tag names: the peeled ^{} line of an annotated tag, else the plain line of a lightweight one; empty when the tag is not on the remote.
listed=$(git ls-remote --tags origin "refs/tags/$tag" "refs/tags/$tag^{}")
tagged=$(awk -v ref="refs/tags/$tag" '$2 == ref "^{}" { peeled = $1 } $2 == ref { plain = $1 } END { print (peeled != "" ? peeled : plain) }' <<< "$listed")
if [[ -n "$tagged" ]]; then
  [[ "$tagged" == "$target" ]] || { echo "Tag $tag already names $tagged, not $target; the tag is never moved" >&2; exit 1; }
  echo "Tag $tag already names $target"
else
  object=$(gh api -X POST "repos/{owner}/{repo}/git/tags" -f tag="$tag" -f message="$tag" -f object="$target" -f type=commit --jq .sha)
  [[ "$object" =~ ^[0-9a-f]{40}$ ]] || { echo "GitHub did not return a tag object for $tag: $object" >&2; exit 1; }
  gh api -X POST "repos/{owner}/{repo}/git/refs" -f ref="refs/tags/$tag" -f sha="$object" >/dev/null
  echo "Created tag $tag on $target"
fi

git fetch --quiet --no-tags origin "+refs/tags/$tag:refs/tags/$tag" || echo "::warning::could not fetch $tag into this checkout" >&2
