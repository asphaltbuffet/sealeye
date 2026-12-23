harbor scope
============

pretend to start a spotting scope

Usage
-----

::

    harbor scope <site> [flags] [-- <scope args>...]

Examples
--------

::

    harbor scope sandbar
    harbor scope kelp-point -- --zoom 8 --night

Arguments
---------

* ``<site>``: where to point it (One of: ``north-pier``, ``sandbar``, ``kelp-point``, ``fog-rock``)

* ``<scope args>...``: passed on as typed, after --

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
