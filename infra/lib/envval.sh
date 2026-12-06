# shellcheck shell=bash
# envval NAME: the value of NAME in ./.env as docker compose reads it.
# - the last line for NAME wins; "export NAME=…" and spaces around "=" are
#   allowed;
# - a Windows line end (\r) is dropped;
# - "…": the text up to the closing unescaped quote, with \" and \\
#   unescaped and ${…} filled in; the rest (a comment) is dropped;
# - '…': the text between the quotes as it is (no ${…});
# - an unpaired quote is kept as part of the value;
# - unquoted: a comment (space or tab, then #) and trailing spaces are
#   dropped ("a#b" stays); ${…} filled in;
# - ${NAME} and ${NAME:-default}: another value of .env, else of the
#   environment, else empty (or the default); a reference to itself, or
#   nested deeper than 5, is empty.
_envval_depth=0

envval() {
  local v rest out c
  v=$(grep -E "^[[:space:]]*(export[[:space:]]+)?$1[[:space:]]*=" .env 2>/dev/null | tail -1 || true)
  v=${v#*=}
  v=${v#"${v%%[![:space:]]*}"}
  v=${v%$'\r'}
  case $v in
    \"*)
      rest=${v#\"}
      out=""
      while [ -n "$rest" ]; do
        c=${rest:0:1}
        rest=${rest:1}
        if [ "$c" = "\\" ] && { [ "${rest:0:1}" = '"' ] || [ "${rest:0:1}" = "\\" ]; }; then
          out+=${rest:0:1}
          rest=${rest:1}
        elif [ "$c" = '"' ]; then
          _envval_fill "$1" "$out"
          return
        else
          out+=$c
        fi
      done
      printf '%s' "$v" # unpaired: kept as it is
      ;;
    \'*)
      rest=${v#\'}
      [[ $rest == *\'* ]] && v=${rest%%\'*}
      printf '%s' "$v"
      ;;
    *)
      v=${v%%[[:space:]]#*}
      v=${v%"${v##*[![:space:]]}"}
      _envval_fill "$1" "$v"
      ;;
  esac
}

# _envval_fill SELF TEXT prints TEXT with ${NAME} and ${NAME:-default}
# replaced (see envval).
_envval_fill() {
  local self=$1 s=$2 out="" ref name def val
  while [[ $s == *'${'*'}'* ]]; do
    out+=${s%%'${'*}
    s=${s#*'${'}
    ref=${s%%\}*}
    s=${s#*\}}
    name=${ref%%:-*}
    def=""
    [[ $ref == *:-* ]] && def=${ref#*:-}
    val=""
    if [ "$name" != "$self" ] && [ "$_envval_depth" -lt 5 ]; then
      _envval_depth=$((_envval_depth + 1))
      val=$(envval "$name")
      _envval_depth=$((_envval_depth - 1))
      if [ -z "$val" ]; then
        val=$(printenv "$name" 2>/dev/null || true)
      fi
    fi
    [ -z "$val" ] && val=$def
    out+=$val
  done
  printf '%s' "$out$s"
}
