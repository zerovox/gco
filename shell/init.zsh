# gco shell integration. Add to the end of ~/.zshrc:
#   eval "$(gco init zsh)"

# Many git plugins define gco as an alias for "git checkout", and an alias
# would win over the function below.
unalias gco 2>/dev/null

function gco {
  case "$1" in
    get|cd)
      local out ret
      out="$(GCO_SHELL=zsh command gco "$@")"
      ret=$?
      if [[ -d "$out" ]]; then
        builtin cd -- "$out" || return
      elif [[ -n "$out" ]]; then
        print -r -- "$out"
      fi
      return $ret
      ;;
    *)
      command gco "$@"
      ;;
  esac
}

function _gco {
  local -a commands repos
  local expl
  if (( CURRENT == 2 )); then
    commands=(
      'get:clone a repository and cd into it'
      'cd:cd to a cloned repository'
      'list:list cloned repositories'
      'root:print the directory clones go into'
      'init:print the shell integration'
    )
    _describe -t commands 'gco command' commands
    return
  fi
  case "${words[2]}" in
    cd|list)
      repos=(${(f)"$(command gco __complete "${(Q)PREFIX}" 2>/dev/null)"})
      (( $#repos )) || return 1
      _wanted repositories expl repository compadd -a - repos && return
      # gco also matches in the middle of a name, where zsh wouldn't. Replace
      # the word, and cycle if there are several since they share no prefix.
      _wanted repositories expl repository compadd -U -a - repos
      (( $#repos > 1 )) && compstate[insert]=menu
      return 0
      ;;
    get)
      _values 'option' --ssh --https --no-cd
      ;;
    init)
      _values 'shell' zsh bash fish
      ;;
  esac
}

(( $+functions[compdef] )) && compdef _gco gco
