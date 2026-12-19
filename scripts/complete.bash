_FUNC() {
    local program=${COMP_WORDS[0]/#\~\//$HOME/} line
    type -P "$program" >/dev/null || program=NAME

    COMPREPLY=()
    while IFS= read -r line; do
        case $line in
        :files) return ;;
        :words) compopt +o default 2>/dev/null ;;
        *) COMPREPLY+=("$line") ;;
        esac
    done < <("$program" __complete bash "${COMP_LINE:0:COMP_POINT}" "$COMP_WORDBREAKS" 2>/dev/null)
}

complete -o default -F _FUNC NAME
