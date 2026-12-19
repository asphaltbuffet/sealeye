#compdef NAME

_NAME() {
    local program=${(Q)words[1]/#\~\//$HOME/}
    (( $+commands[$program] )) || [[ -x $program ]] || program=NAME

    local -a lines
    lines=("${(@f)$("$program" __complete zsh "${(@Q)words[2,CURRENT-1]}" "${(Q)PREFIX}" 2>/dev/null)}")

    case $lines[1] in
    :files)
        [[ $PREFIX == --*=* ]] && compset -P '*='
        _files
        ;;
    :words)
        shift lines
        (( $#lines )) && _describe -t values NAME lines
        ;;
    esac
}

if [[ $funcstack[1] == _NAME ]]; then
    _NAME "$@"
else
    compdef _NAME NAME
fi
