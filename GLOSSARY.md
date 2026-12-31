# Sealeye

A Go library for building command-line tools whose commands are easy to test.

## Language

**Input**:
The typed values that one run of a command starts from, gathered from its flags and arguments.
_Avoid_: options, params

**Result**:
The value a command returns when it finishes. It is the only thing a command puts on stdout.
_Avoid_: output, response

**Output**:
Everything a run prints: the result, and also status lines, warnings, progress and errors.

**Warning**:
Something to notice that doesn't stop the run. One that the command found out, and that a script needs too, is part of the **Result**. One about the run itself is printed beside it.
_Avoid_: remark, notice

**Command**:
Something the user can run. It takes an input and returns a result.
_Avoid_: action, node

**Group**:
A named set of commands and other groups. It does no work of its own.
_Avoid_: parent command, node

**Default command**:
The command of a group that runs when the user names none of the group's commands. It takes flags but no positional arguments, so a word after the group's name that is not one of its commands is a mistake, not an argument.
_Avoid_: root, fallback

**Section**:
A titled list of commands in help. It changes how help looks and nothing else: the commands keep their names and their place in the group or app that holds the section.
_Avoid_: command group, category

**Shared flag**:
A flag that an app or a group declares once. It reaches only the commands under it whose input embeds its struct.
_Avoid_: persistent flag, global flag, inherited flag

**Source**:
A lookup of settings, such as a config file, that fills in input a user didn't give on the command line.
_Avoid_: origin (that names where one value came from, not the lookup)

**Skipped config**:
A run where `--no-config` kept the app from opening its config file. The config file is the only **Source** it skips; one that the host injected stays.
_Avoid_: disabled config, offline mode

**Origin**:
Where one input value came from: the command line, the environment, config, a prompt or the default. A default that someone accepts at a prompt came from the prompt, so the default as an origin means nobody was asked.
_Avoid_: provenance

**Messages**:
The wording sealeye itself prints, such as help headings and the text of errors. An app can replace it. A command's own help text and results are not messages.
_Avoid_: strings, translations

**Files**:
How a command reads and writes files. The real process supplies one, and a test supplies an in-memory one, so a command never touches the disk itself.
_Avoid_: filesystem, FS

**Path**:
A value that names a location. It stays as the user typed it, and it may be checked against **Files** when the input is filled.
_Avoid_: filepath

**File**:
A value that names a location, opened only when a handler asks and never while the input is read. Not the same as **Files**, which is what does the opening.
_Avoid_: handle
