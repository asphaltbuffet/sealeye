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

**Command**:
Something the user can run. It takes an input and returns a result.
_Avoid_: action, node

**Group**:
A named set of commands and other groups. It does no work of its own.
_Avoid_: parent command, node

**Section**:
A titled list of commands in help. It changes how help looks and nothing else: the commands keep their names and their place in the group or app that holds the section.
_Avoid_: command group, category

**Shared flag**:
A flag that an app or a group declares once. It reaches only the commands under it whose input embeds its struct.
_Avoid_: persistent flag, global flag, inherited flag
