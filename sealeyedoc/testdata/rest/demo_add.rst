demo add
========

Adds things.

\# Not a heading
\- not a list

Example:

::

    demo add x --force

Done.

**Deprecated:** use put

Usage
-----

::

    demo add <name> [flags]

Aliases
-------

* ``a``

Examples
--------

::

    demo add thing --tag a

Arguments
---------

* ``<name>``: what to add

Flags
-----

* ``-f, --[no-]force``: overwrite
* ``--hush``: less output
* ``--log`` *string*: where (Required; One of: ``a``, ``b``)
* ``-t, --tag`` *strings*: a tag \| with \*marks\* (Environment: ``DEMO_TAG``)

Global Flags
------------

* ``-h, --help``: show help
* ``--plain``: turn off animation and colour
* ``-q, --quiet``: show less; repeat to show only errors
* ``--version``: show the version

Flag Rules
----------

* at most one of ``--force``, ``--hush``
* all or none of ``--tag``, ``--log``
* at least one of ``--force``, ``--tag``

See Also
--------

* :doc:`demo <demo>`: a demonstration
