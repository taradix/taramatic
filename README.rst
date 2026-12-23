TaraMatic
=========

.. image:: https://github.com/taradix/taramatic/actions/workflows/test.yml/badge.svg
   :target: https://github.com/taradix/taramatic/actions/workflows/test.yml
   :alt: Test

Deploys docker compose projects, recreating only the services whose config files changed.

``docker compose up`` recreates a container when its image or service
definition changes, but not when a file it mounts does. So a change to only
``prometheus.yml`` or an nginx config never loads. TaraMatic fingerprints the
files each service mounts and labels the service with that fingerprint. A
changed file changes the label, so ``docker compose up`` recreates exactly that
service.

Usage
-----

Run it in the project directory. It reads ``COMPOSE_FILE`` and ``.env`` the
way docker compose does.

.. code-block:: text

    > taramatic plan
    prometheus: files changed

    > taramatic deploy --detach --remove-orphans --wait --no-build

    > taramatic undeploy

``plan`` lists the services a deploy would recreate because of their files.
Services whose image or definition changed are recreated too, by docker
compose itself, but ``plan`` doesn't list those.

``deploy`` pulls the images, runs ``docker compose up`` with the given flags
and the fingerprints, removes the project's old images, and lists the
project's services. It stops at the first step that fails, except removing
images: a failure there is reported without failing the deploy.

An old image is one in a repository the project's services use, such as
``nginx``, that no service names and that was created more than a week ago.
Docker refuses to remove an image a container uses, so another project's
running containers keep theirs.

``undeploy`` runs ``docker compose down`` with the given flags.

What counts as a config file
----------------------------

The git-tracked files a service mounts from the project directory, as bind
mounts (files or directories) or as ``configs``. That includes files in
submodules, like ``taracert``'s scripts.

- **Untracked files are skipped**, so data a service writes into a mounted
  directory doesn't recreate it on every deploy.
- **Mounts outside the project are skipped**, like ``/var/run/docker.sock`` or
  ``/proc``.
- **Named volumes are skipped**: they hold data, not config.

The fingerprint is a SHA-256 of each file's path and contents, in the
``com.taradix.taramatic.config-hash`` label.

The first deploy with TaraMatic adds the label to every service that mounts
files, so it recreates them all once.

In a project
------------

Download a pinned release in the project's ``Makefile``, and deploy with it.
Set ``TARAMATIC_VERSION`` to the latest of the `releases
<https://github.com/taradix/taramatic/releases>`_; Renovate keeps it current
from there.

.. code-block:: make

    # renovate: datasource=github-releases depName=taradix/taramatic
    TARAMATIC_VERSION := vX.Y.Z
    TARAMATIC := .bin/taramatic-$(TARAMATIC_VERSION)

    $(TARAMATIC):
    	@mkdir -p .bin
    	@curl -sSfL https://github.com/taradix/taramatic/releases/download/$(TARAMATIC_VERSION)/taramatic_linux_$$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz | tar -xz -C .bin taramatic
    	@mv .bin/taramatic $@

    deploy: $(TARAMATIC)
    	@$(TARAMATIC) deploy --detach --remove-orphans --wait --no-build

    undeploy: $(TARAMATIC)
    	@$(TARAMATIC) undeploy

Add ``.bin/`` to ``.gitignore``. For Renovate to bump ``TARAMATIC_VERSION``,
add a custom manager to ``.github/renovate.json``. The taradix repositories
get it from the ``github>taradix/.github`` preset:

.. code-block:: json

    {
      "customType": "regex",
      "description": "Update TARAMATIC_VERSION in the Makefile",
      "managerFilePatterns": ["/(^|/)Makefile$/"],
      "matchStrings": [
        "# renovate: datasource=(?<datasource>\\S+) depName=(?<depName>\\S+)\\s+\\S+_VERSION := (?<currentValue>\\S+)"
      ]
    }

Development
-----------

.. code-block:: text

    > go test ./...
    > go vet ./...
    > gofmt -l .

The tests need ``git``.

Every push to ``main`` that passes the tests is a release: CI tags it
``v0.0.<run number>`` and GoReleaser publishes the ``linux/amd64`` and
``linux/arm64`` binaries, with release notes from the commits. Projects pin a
version, and Renovate bumps it.
