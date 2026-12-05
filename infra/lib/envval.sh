# shellcheck shell=bash
# envval NAME: the value of NAME in ./.env as docker compose reads it.
# - the last line for NAME wins;
# - a Windows line end (\r) is dropped;
# - "…" or '…': the text between the paired quotes, the rest (a comment)
#   is dropped; an unpaired quote is kept as part of the value;
# - unquoted: a comment " #…" and trailing spaces are dropped ("a#b" stays).
envval() {
  local v rest
  v=$(grep -E "^$1=" .env 2>/dev/null | tail -1 | cut -d= -f2- || true)
  v=${v%$'\r'}
  case $v in
    \"*)
      rest=${v#\"}
      [[ $rest == *\"* ]] && v=${rest%%\"*}
      ;;
    \'*)
      rest=${v#\'}
      [[ $rest == *\'* ]] && v=${rest%%\'*}
      ;;
    *)
      v=${v%% #*}
      v=${v%"${v##*[![:space:]]}"}
      ;;
  esac
  printf '%s' "$v"
}
