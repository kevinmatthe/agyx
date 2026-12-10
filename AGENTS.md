# Development and tests

Use Python standard library `unittest` and temporary HOME/XDG directories.
Run only the bundled fake agy in tests. Never invoke installed real agy, read
real authentication files, inspect scopes/emails, or import browser cookies.
Temporary logs, coverage and packaging staging belong outside this repository.
No GitHub remote, push or release until the user confirms name and visibility.
