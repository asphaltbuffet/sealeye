harbor log
==========

pretend to log a sighting

Usage
-----

::

    harbor log <species> <count> [flags]

Examples
--------

::

    harbor log grey 12 --site sandbar
    harbor log harbor 80 --yes
    harbor log ringed 2 --pick

Arguments
---------

* ``<species>``: what you saw (One of: ``grey``, ``harbor``, ``ringed``)

* ``<count>``: how many you saw

Flags
-----

* ``--logbook`` *string*: the file of sightings (Default: ``harbor.log``; Environment: ``HARBOR_LOGBOOK``)
* ``--pick``: choose the site from a list
* ``--site`` *string*: where you saw them (Default: ``north-pier``; One of: ``north-pier``, ``sandbar``, ``kelp-point``, ``fog-rock``)
* ``-y, --yes``: don't ask about large counts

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
