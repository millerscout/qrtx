#!/usr/bin/env bash
# Reads the JSON of a pull request's commits (GitHub's "list commits" API) on
# stdin and fails unless each one carries a CLA-Signed-off-by line with the
# commit author's email. See CLA.md.
set -euo pipefail

missing=$(jq -r '
  if length == 0 then error("no commits to check") else . end
  | .[]
  | (.commit.author.email | ascii_downcase) as $email
  | select([.commit.message | split("\n")[]
      | rtrimstr("\r") | ascii_downcase
      | select(startswith("cla-signed-off-by: ") and endswith("<" + $email + ">"))]
    | length == 0)
  | "  \(.sha[0:12]) \(.commit.message | split("\n")[0])"')

if [ -n "$missing" ]; then
  echo "These commits lack a CLA-Signed-off-by line matching their author:"
  echo "$missing"
  echo "Read CLA.md, then amend or rebase to add:"
  echo "  CLA-Signed-off-by: Your Name <author email>"
  exit 1
fi
echo "Every commit is signed off under CLA.md."
