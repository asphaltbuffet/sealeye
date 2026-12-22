Output docs/images/share.gif

Set Shell bash
Set FontSize 18
Set Width 960
Set Height 260
Set Padding 20
Set TypingSpeed 40ms

Hide
Type "PS1='$ ' PATH=$PWD/bin:$PATH; clear"
Enter
Sleep 500ms
Show

# An alias, and a deprecated flag.
Type "harbor share --to me@example.org --insecure"
Enter
Sleep 2500ms
Type "clear"
Enter

# An old name, and flags that go together.
Type "harbor share --url https://example.org/hook --user ann"
Enter
Sleep 2500ms
Type "clear"
Enter

# The password may come from the environment.
Type "HARBOR_PASSWORD=x harbor share --url https://example.org/hook --user ann"
Enter
Sleep 2500ms
Type "clear"
Enter

# A map flag: each use adds a header.
Type "harbor share --webhook https://example.org/hook --header x-team=seals --header x-key=abc"
Enter
Sleep 2500ms
Type "clear"
Enter

# At least one place to send to.
Type "harbor share"
Enter
Sleep 2500ms
