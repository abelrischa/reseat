# Tab completion for reseat. Written by "reseat completion bash".

_reseat() {
  local current=${COMP_WORDS[COMP_CWORD]} command=${COMP_WORDS[1]}
  local flag='' name='' word file choices=''
  COMPREPLY=()

  if ((COMP_CWORD == 1)); then
    choices="save restore list delete autostart completion help"
    mapfile -t COMPREPLY < <(compgen -W "$choices" -- "$current")
    return
  fi

  case $command in
    save) flag=--force ;;
    restore) flag=--dry-run ;;
    autostart) flag=--off ;;
    delete) ;;
    completion)
      ((COMP_CWORD == 2)) && mapfile -t COMPREPLY < <(compgen -W "bash" -- "$current")
      return
      ;;
    *) return ;;
  esac

  # See what has been typed already, so it is not offered again.
  for word in "${COMP_WORDS[@]:2:COMP_CWORD-2}"; do
    if [[ $word == "$flag" ]]; then flag=''; else name=$word; fi
  done

  # "autostart" takes a name or --off, not both.
  if [[ $command == autostart ]] && ((COMP_CWORD > 2)); then
    return
  fi

  if [[ -z $name ]]; then
    for file in "${XDG_DATA_HOME:-$HOME/.local/share}"/reseat/*.json; do
      [[ -e $file ]] || continue
      file=${file##*/}
      choices+=" ${file%.json}"
    done
  fi
  # Offer the flag once there is a name, or when a dash has been typed.
  if [[ -n $name || $current == -* || $command == autostart ]]; then
    choices+=" $flag"
  fi
  mapfile -t COMPREPLY < <(compgen -W "$choices" -- "$current")
}

complete -F _reseat reseat
