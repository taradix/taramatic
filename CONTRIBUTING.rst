How to contribute
=================

Thank you for thinking of contributing!


Reporting issues
----------------

Include the following information in your issue:

-   What you expected to happen.
-   What actually happened, with the full traceback if there was an
    error.
-   If possible, a `minimal reproducible example`_.
-   The versions you use, and whether the issue still happens on the
    latest code in ``main``.

.. _minimal reproducible example: https://stackoverflow.com/help/minimal-reproducible-example


Submitting patches
------------------

If there is no open issue for what you want to submit, open one for
discussion before working on a pull request.

Include the following in your patch:

-   Tests if your patch adds or changes code. Make sure they fail
    without your patch.
-   Updates to the relevant docs and docstrings.

Code is formatted with ``gofmt`` and checked with ``go vet``.


Setup
-----

Install `Git`_ and `Go`_, in the version ``go.mod`` names.

Clone the repository:

.. code-block:: text

    git clone https://github.com/taradix/taramatic.git
    cd taramatic

.. _Git: https://git-scm.com/downloads
.. _Go: https://go.dev/doc/install


Development
-----------

Create a branch, commit as you go, and open a pull request that links
the issue it fixes with ``fixes #123``:

.. code-block:: text

    git switch -c <branch> origin/main
    git push -u origin <branch>

Run the tests and the checks before pushing. The tests need ``git``:

.. code-block:: text

    go test ./...
    go vet ./...
    gofmt -l .
