# Security

go-gitrun runs git with a closed environment: no repository configuration starts a program or
reaches a remote unless the verb says so. A way for a repository, a configuration file or the
environment to start a program, reach a remote, or read a configuration the verb did not ask for is
a security problem, and we want to hear about it.

## Reporting a vulnerability

Please report it privately, through GitHub's private vulnerability reporting: open the
repository's **Security** tab and choose **Report a vulnerability**, or go straight to
<https://github.com/birdtable/go-gitrun/security/advisories/new>.

Please don't open a public issue or pull request for a vulnerability.

A helpful report says:

- the go-gitrun version (`go list -m github.com/birdtable/go-gitrun`), the git version, the Go
  version and the system;
- which package and call, what it should hold and what a repository or a program can reach instead;
- what the repository, the system, the caller or git must have or do for it to happen.

We'll answer in the advisory, work on a fix there with you, and credit you when it's published,
if you'd like.

## Supported versions

go-gitrun is at v0, and fixes go into the latest minor version only.

| Version | Supported |
|---|---|
| latest minor (v0.x) | yes |
| older | no |

## What is not a vulnerability

Each package's docs say what it does not hold. These are documented, and not a vulnerability on
their own:

- what git itself does with a configuration the caller hands it on purpose;
- what go-proc's `proc`, which runs git, documents it does not hold: its
  [SECURITY.md](https://github.com/birdtable/go-proc/blob/main/SECURITY.md) lists those.

If you find a way around a bound the docs say *is* held, that is one.
