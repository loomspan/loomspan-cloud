#!/usr/bin/env bash
set -euo pipefail

read_token=${FRAMEWORK_READ_TOKEN:-}
unset FRAMEWORK_READ_TOKEN
source_url=https://github.com/loomspan/loomspan-framework.git
if (($# != 0)); then
  if (($# != 2)) || [[ "$1" != --local-source || -n "$read_token" || "$2" != /* || ! -d "$2" ]]; then
    echo 'A rehearsal requires --local-source ABSOLUTE_LOCAL_DIRECTORY and no Framework credential.' >&2
    exit 1
  fi
  source_git_dir=$(git -C "$2" rev-parse --absolute-git-dir)
  case "$source_git_dir" in
    /*) source_url="file://$source_git_dir" ;;
    [A-Za-z]:/*) source_url="file:///$source_git_dir" ;;
    *) echo 'The local Git source did not resolve to an absolute directory.' >&2; exit 1 ;;
  esac
fi
commit=$(go run ./internal/buildtool framework-inputs commit)
repository=$(mktemp -d "${RUNNER_TEMP:?}/framework-inputs.XXXXXXXX")
trap 'rm -rf -- "$repository"' EXIT
git init --bare --quiet "$repository"

# Fork pull requests can fetch the pin anonymously when Framework is public.
export GIT_TERMINAL_PROMPT=0
if [[ "$source_url" == file://* ]]; then
  # Match hosted exact-object fetch semantics for a reachable commit behind a
  # local branch tip without editing either repository's configuration.
  if ! git -C "$repository" fetch --quiet --depth=1 --no-tags \
    '--upload-pack=git -c uploadpack.allowReachableSHA1InWant=true upload-pack' "$source_url" "$commit"; then
    echo "Framework commit $commit is unavailable from the selected local Git source." >&2
    exit 1
  fi
elif [[ -n "$read_token" ]]; then
  github_auth=$(printf 'x-access-token:%s' "$read_token" | base64 | tr -d '\r\n')
  echo "::add-mask::$github_auth"
  if ! GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.https://github.com/.extraHeader \
    GIT_CONFIG_VALUE_0="Authorization: Basic $github_auth" \
    git -C "$repository" fetch --quiet --depth=1 --no-tags "$source_url" "$commit"; then
    echo "Unable to fetch Framework commit $commit with the configured read credential." >&2
    exit 1
  fi
elif ! git -C "$repository" fetch --quiet --depth=1 --no-tags "$source_url" "$commit"; then
  echo "Framework commit $commit is unavailable anonymously. A trusted workflow needs FRAMEWORK_READ_TOKEN for a private Framework repository, and the pinned commit must be published." >&2
  exit 1
fi
unset read_token github_auth
go run ./internal/buildtool framework-inputs materialize --source "$repository"
