harbor list
===========

list past sightings

Usage
-----

::

    harbor list [flags]

Aliases
-------

* ``ls``

Examples
--------

::

    harbor list --species grey
    harbor list --site sandbar --site fog-rock --json
    harbor list --no-header

Flags
-----

* ``--date`` *DATE*: only this day
* ``--[no-]header``: print the column names (Default: ``true``)
* ``--logbook`` *string*: the file of sightings (Default: ``harbor.log``; Environment: ``HARBOR_LOGBOOK``)
* ``-m, --min, --at-least`` *int*: only sightings of at least this many seals (Default: ``1``)
* ``--since`` *date*: only this day and later, such as 2026-05-03 or yesterday
* ``--site`` *strings*: only this site; can be repeated (One of: ``north-pier``, ``sandbar``, ``kelp-point``, ``fog-rock``)
* ``-s, --species`` *string*: only this species (One of: ``grey``, ``harbor``, ``ringed``; Environment: ``HARBOR_SPECIES``)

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
