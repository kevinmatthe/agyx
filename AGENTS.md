# Development and tests

Use Go standard library tests, fake agy and temporary HOME/XDG directories.
Never invoke installed real agy, read real authentication files, inspect scopes
or emails, or import browser cookies. No third-party runtime dependencies.
Build with CGO_ENABLED=0. Keep temporary logs/build staging outside this repo.
Do not overwrite releases, force push, or run OAuth during installation tests.
