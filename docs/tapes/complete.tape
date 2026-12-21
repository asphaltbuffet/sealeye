Output docs/images/complete.gif

Set Shell fish
Set FontSize 18
Set Width 960
Set Height 200
Set Padding 20
Set TypingSpeed 60ms

# A caption is printed while the recording is paused, so only its text shows.
Hide
Type "set -g fish_greeting; function fish_prompt; echo -n '$ '; end; set -gx PATH $PWD/bin $PATH; harbor completion fish | source; clear"
Enter
Sleep 1s
Type "clear; echo (set_color -o yellow)'  Press <TAB> after --date'(set_color normal)"
Enter
Show

Type "harbor list --date "
Sleep 1s
Tab
Sleep 3s

Ctrl+C
Hide
Type "clear; echo (set_color -o yellow)'  Press <TAB> again, after --site sandbar'(set_color normal)"
Enter
Show

Type "harbor list --site sandbar --date "
Sleep 1s
Tab
Sleep 3s
