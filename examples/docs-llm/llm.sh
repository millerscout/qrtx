#!/bin/sh
# An example docs.llm.command for qrtx. See README.md in this directory.
#
# Reads one JSON request on stdin and prints one reply, {"text": "..."}, on
# stdout. With QRTX_LLM_STUB=1 it answers with canned text and needs no model.
# Otherwise QRTX_LLM_CMD must name a program that reads a prompt on stdin and
# prints its answer on stdout; it is run with `sh -c`.
set -eu

fail() {
  echo "llm.sh: $*" >&2
  exit 1
}

command -v jq >/dev/null 2>&1 || fail "jq is required"

req=$(cat)
task=$(printf '%s' "$req" | jq -r '.task')
view=$(printf '%s' "$req" | jq -r '.view // empty')
[ -n "$view" ] || fail "the request has no view"

reply() {
  jq -n --arg t "$1" '{text: $t}'
}

# model sends the prompt in $1 to QRTX_LLM_CMD and prints its answer.
model() {
  [ -n "${QRTX_LLM_CMD:-}" ] || fail "set QRTX_LLM_CMD to a program that reads a prompt on stdin, or QRTX_LLM_STUB=1 to test the wiring"
  printf '%s\n' "$1" | sh -c "$QRTX_LLM_CMD" || fail "QRTX_LLM_CMD failed"
}

case "$task" in
prose)
  if [ "${QRTX_LLM_STUB:-}" = 1 ]; then
    reply "Stub prose for the $view page."
    exit 0
  fi
  specs=$(printf '%s' "$req" | jq -c '.specs')
  out=$(model "Write one short paragraph, under 1000 characters and without headings, that explains the diagrams of the '$view' wiki page to a new reader. The diagrams, as JSON specs of nodes and flows, are: $specs")
  [ -n "$(printf '%s' "$out" | tr -d '[:space:]')" ] || fail "the reply is empty"
  [ "$(printf '%s' "$out" | sed 's/^[[:space:]]*//' | wc -c)" -le 8192 ] || fail "the reply is over 8192 bytes; ask the model for a shorter one"
  case "$out" in
  *'<!-- qrtx:'*) fail "the reply holds a qrtx chunk marker" ;;
  esac
  reply "$out"
  ;;
name_component)
  pkgs=$(printf '%s' "$req" | jq -r '.packages[]?')
  [ -n "$pkgs" ] || fail "the request lists no packages"
  if [ "${QRTX_LLM_STUB:-}" = 1 ]; then
    reply "$(printf '%s\n' "$pkgs" | head -n 1)"
    exit 0
  fi
  when=$(printf '%s' "$req" | jq -r '.scenario.when')
  then_=$(printf '%s' "$req" | jq -r '.scenario.then')
  out=$(model "Which one package of this repository does the scenario below mostly happen in? Answer with exactly one name from the list and nothing else. Packages: $(printf '%s' "$pkgs" | tr '\n' ' ')
Scenario: WHEN $when THEN $then_")
  pick=$(printf '%s\n' "$out" | sed -n '1p' | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')
  [ -n "$pick" ] || fail "the reply is empty"
  printf '%s\n' "$pkgs" | grep -Fxq -- "$pick" || fail "'$pick' is not one of the listed packages"
  reply "$pick"
  ;;
*)
  fail "unknown task '$task'"
  ;;
esac
