function __FUNC_complete
    set -l words (commandline -opc)
    set -l current (commandline -ct)
    set -l program (string replace -r '^~/' "$HOME/" -- $words[1])
    type -q -- $program; or set program NAME

    set -l lines ($program __complete fish $words[2..-1] "$(string unescape -- $current; or echo -- $current)" 2>/dev/null)

    switch "$lines[1]"
        case ':files'
            set -l head (string match -r -- '^--[^=]*=' $current; or echo)
            for path in (__fish_complete_path (string replace -r -- '^--[^=]*=' '' $current))
                echo -- $head$path
            end
        case ':words'
            printf '%s\n' $lines[2..-1]
    end
end

complete -c NAME -f -a '(__FUNC_complete)'
