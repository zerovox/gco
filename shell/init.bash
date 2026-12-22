# gco shell integration. Add to the end of ~/.bashrc:
#   eval "$(gco init bash)"

# Many git plugins define gco as an alias for "git checkout", and an alias
# would win over the function below.
unalias gco 2>/dev/null

function gco {
  case "$1" in
    get|cd)
      local out ret
      out="$(GCO_SHELL=bash command gco "$@")"
      ret=$?
      if [[ -d "$out" ]]; then
        builtin cd -- "$out" || return
      elif [[ -n "$out" ]]; then
        printf '%s\n' "$out"
      fi
      return $ret
      ;;
    *)
      command gco "$@"
      ;;
  esac
}

function _gco {
  local word="${COMP_WORDS[COMP_CWORD]}" line
  COMPREPLY=()
  if [[ $COMP_CWORD -eq 1 ]]; then
    COMPREPLY=($(compgen -W 'get cd list root init' -- "$word"))
    return
  fi
  case "${COMP_WORDS[1]}" in
    cd|list)
      local all=() prefixed=()
      while IFS= read -r line; do
        all+=("$line")
        [[ "$line" == "$word"* ]] && prefixed+=("$line")
      done < <(command gco __complete "$word" 2>/dev/null)
      # Bash replaces the word with whatever the candidates have in common, so
      # a match in the middle of a name is only safe if it's the only one.
      if [[ ${#prefixed[@]} -gt 0 ]]; then
        COMPREPLY=("${prefixed[@]}")
      elif [[ ${#all[@]} -eq 1 ]]; then
        COMPREPLY=("${all[0]}")
      fi
      ;;
    get)
      COMPREPLY=($(compgen -W '--ssh --https --no-cd' -- "$word"))
      ;;
    init)
      COMPREPLY=($(compgen -W 'zsh bash fish' -- "$word"))
      ;;
  esac
}

complete -F _gco gco
