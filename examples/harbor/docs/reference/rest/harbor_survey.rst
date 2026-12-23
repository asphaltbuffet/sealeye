harbor survey
=============

Count the seals at every site.

One site is always too foggy, so the survey ends with an error.

Usage
-----

::

    harbor survey [flags]

Examples
--------

::

    harbor survey
    harbor survey --boats 4 --speed 0.5

Flags
-----

* ``-b, --boats`` *int*: how many sites to visit at once (Default: ``2``)
* ``--speed`` *float*: how fast to go; 0.5 is half speed (Default: ``1``)

Global Flags
------------

* ``-c, --config-file`` *string*: config file
* ``-h, --help``: show help
* ``-j, --json``: print the result as JSON
* ``--no-config``: do not read the config file
* ``--plain``: turn off animation and colour
* ``-q, --quiet``: show less; repeat to show only errors
* ``--version``: show the version

See Also
--------

* :doc:`harbor <harbor>`: watch seals from the harbor
