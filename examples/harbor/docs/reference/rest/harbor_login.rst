harbor login
============

Ask for a token, then throw it away.

The token comes from $HARBOR\_TOKEN or a prompt. There is no flag for it,
because other users can see a program's flags.

Usage
-----

::

    harbor login [flags]

Global Flags
------------

* ``-c, --config-file`` *string*: config file
* ``-h, --help``: show help
* ``--no-config``: do not read the config file
* ``--plain``: turn off animation and colour
* ``-q, --quiet``: show less; repeat to show only errors
* ``--version``: show the version

See Also
--------

* :doc:`harbor <harbor>`: watch seals from the harbor
