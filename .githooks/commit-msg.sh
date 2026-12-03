#!/bin/bash

echo "Checking commit message format..."

# Get the commit message from the file
commit_msg_file=$1

# Get the first line of the commit message
first_line=$(head -n 1 -- "$commit_msg_file")

# For debugging
printf "Commit message first line: '%s'\n" "$first_line"

# Define the conventional commit format regex
# Format: type(scope): description
# Where type is one of: feat, fix, docs, style, refactor, perf, test, build, ci, chore, revert
conventional_format='^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([a-zA-Z0-9_.-]*\))?: .+'

if ! [[ "$first_line" =~ $conventional_format ]]; then
  echo "[ERROR] Commit message does not follow conventional format."
  echo "Format should be: type(scope): description"
  echo "Where type is one of: feat, fix, docs, style, refactor, perf, test, build, ci, chore, revert"
  echo "Example: feat(auth): add login functionality"
  exit 1
fi

# Extract the keyword for emoji
KEYWORD=${first_line%%:*}

# Add emoji based on commit type
case $KEYWORD in
  "feat"|"feat("*)
    EMOJI="✨"
    ;;
  "fix"|"fix("*)
    EMOJI="🐛"
    ;;
  "docs"|"docs("*)
    EMOJI="📚"
    ;;
  "style"|"style("*)
    EMOJI="💎"
    ;;
  "refactor"|"refactor("*)
    EMOJI="♻️"
    ;;
  "perf"|"perf("*)
    EMOJI="🚀"
    ;;
  "test"|"test("*)
    EMOJI="🧪"
    ;;
  "build"|"build("*)
    EMOJI="📦"
    ;;
  "ci"|"ci("*)
    EMOJI="👷"
    ;;
  "chore"|"chore("*)
    EMOJI="🔧"
    ;;
  "revert"|"revert("*)
    EMOJI="⏪"
    ;;
  *)
    EMOJI=""
    ;;
esac

# Only add emoji if one was selected
if [ -n "$EMOJI" ]; then
  # Rewrite the file as data: emoji + first line, then the rest unchanged.
  # The message is never put inside a sed/awk program, so characters such
  # as "/", "&" or a newline in it cannot change what the hook does.
  tmp_file=$(mktemp) || exit 1
  {
    printf '%s %s\n' "$EMOJI" "$first_line"
    tail -n +2 -- "$commit_msg_file"
  } > "$tmp_file" && cat -- "$tmp_file" > "$commit_msg_file"
  status=$?
  rm -f -- "$tmp_file"
  [ $status -eq 0 ] || exit 1
fi

echo "[PASS] Commit message format is valid."
exit 0
