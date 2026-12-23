harbor share
============

pretend to share the sightings

Usage
-----

::

    harbor share [flags]

Examples
--------

::

    harbor share --email me@example.org
    harbor share --webhook https://example.org/hook --user ann --password secret

Flags
-----

* ``--attach`` *path*: a directory of photos to send with them
* ``--email, --to`` *string*: where to send them by email
* ``--header`` *key=value*: a header to send with the webhook, as name=value; can be repeated (Environment: ``HARBOR_HEADERS``)
* ``--insecure``: allow a webhook over http (Deprecated: webhooks must use https)
* ``--max-size`` *size*: the largest attachment to send (Default: ``10MB``)
* ``--password`` *string*: the webhook's password (Environment: ``HARBOR_PASSWORD``)
* ``--user`` *string*: the webhook's user
* ``--webhook`` *string*: where to post them

Global Flags
------------

* ``-c, --config-file`` *string*: config file
* ``-h, --help``: show help
* ``-j, --json``: print the result as JSON
* ``--no-config``: do not read the config file
* ``--plain``: turn off animation and colour
* ``-q, --quiet``: show less; repeat to show only errors
* ``--version``: show the version

Flag Rules
----------

* all or none of ``--user``, ``--password``
* at least one of ``--email``, ``--webhook``

See Also
--------

* :doc:`harbor <harbor>`: watch seals from the harbor
