demo completion
===============

Print a script that lets your shell complete demo's commands, flags and values.

bash, in ~/.bashrc:

::

    eval "$(demo completion bash)"

zsh, in ~/.zshrc, after compinit:

::

    source <(demo completion zsh)

fish:

::

    demo completion fish > ~/.config/fish/completions/demo.fish

Packages can install the same scripts as files. The one for zsh is called \_demo.

Usage
-----

::

    demo completion <shell> [flags]

Examples
--------

::

    demo completion bash

Arguments
---------

* ``<shell>`` (One of: ``bash``, ``zsh``, ``fish``)

Global Flags
------------

* ``-h, --help``: show help
* ``--plain``: turn off animation and colour
* ``-q, --quiet``: show less; repeat to show only errors
* ``--version``: show the version

See Also
--------

* :doc:`demo <demo>`: a demonstration
