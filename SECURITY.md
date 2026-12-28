# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through GitHub:
[Report a vulnerability](https://github.com/elaous/polymorph/security/advisories/new)
(the repository's Security tab, "Report a vulnerability"). You MUST NOT open a
public issue or pull request for a suspected vulnerability.

Include the affected version or commit, the steps to reproduce, and the impact
you expect. You can expect an acknowledgement, and a fix or a decision, as soon
as the maintainer can manage; this is a small project, so no response time is
guaranteed.

## Scope

In scope: the compiler (`cmd/`, `fn/`, `proto/`) and the code it generates, for
example a generated function that reads out of bounds, skips a check that the
reference would fail, or contains text injected from a `.poly` or `.proto` file.

Out of scope: vulnerabilities in third-party dependencies that have no
exploitable path through polymorph (report them upstream).

## Supported versions

polymorph is an early draft. Only the latest commit on `main` receives fixes.
