_FUNC() {
    local program=${COMP_WORDS[0]/#\~\//$HOME/} line
    type -P "$program" >/dev/null || program=NAME

    COMPREPLY=()
    {
        IFS= read -r line
        [[ $line == :words ]] || return
        compopt +o default 2>/dev/null

        while IFS= read -r line; do
            COMPREPLY+=("$line")
        done
    } < <("$program" __complete bash "${COMP_LINE:0:COMP_POINT}" "$2" 2>/dev/null)
}

complete -o default -F _FUNC NAME
