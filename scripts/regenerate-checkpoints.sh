#!/usr/bin/env bash
#
# Regenerate the numbered checkpoint folders from tagged commits.
#
# Source of truth = the cp-* tags on the authoring branch (mcp-server-init),
# one tag per checkpoint, with the app at mcp-server/. Each numbered folder is
# a DISPOSABLE build artifact: never hand-edit it. To change a checkpoint, edit
# its cp-* commit on the authoring branch, retag, and re-run this script — the
# fix lands in that folder and every later one, no manual re-copying.
#
# Usage:  scripts/regenerate-checkpoints.sh
# Reads:  checkpoints.tsv  (<tag><TAB><folder>, one checkpoint per line)

set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

manifest="checkpoints.tsv"
[[ -f "$manifest" ]] || { echo "error: $manifest not found"; exit 1; }

while IFS=$'\t' read -r tag folder; do
  # skip blanks and comments
  [[ -z "${tag// /}" || "${tag:0:1}" == "#" ]] && continue

  if ! git rev-parse -q --verify "refs/tags/${tag}" >/dev/null; then
    echo "skip: tag '${tag}' does not exist yet (folder '${folder}')"
    continue
  fi

  echo "regenerate: ${tag} -> ${folder}/"
  rm -rf "${folder}"
  mkdir -p "${folder}"
  # Archive only the app subtree; --strip-components drops the mcp-server/ prefix
  # so files land at the folder root. node_modules/dist/.env are untracked, so
  # they're never in the archive — folders ship clean, ready for `npm install`.
  git archive "${tag}" mcp-server | tar -x --strip-components=1 -C "${folder}"
done < "$manifest"

echo "done."
