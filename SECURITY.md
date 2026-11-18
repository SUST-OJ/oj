# Security policy

SUST OJ compiles and runs untrusted code, so we take security reports seriously.

## Reporting a vulnerability

**Please don't report security vulnerabilities through public GitHub issues, discussions or pull requests.**

Report them privately through GitHub's [private vulnerability reporting](https://github.com/SUST-OJ/oj/security/advisories/new). Include:

- the affected component (`oj-front`, `oj-back`, `oj-judge`, `ssandbox` or `deploy`)
- steps to reproduce, or a proof of concept
- the impact you think it has

We'll acknowledge your report within a few days and keep you updated while we work on a fix. Once it's fixed, we're happy to credit you in the advisory.

## Scope

We're especially interested in:

- **Sandbox escapes**: anything that lets a submission or custom checker read or write outside its sandbox, reach the network, exceed its resource limits without the right verdict, or affect other submissions.
- **Authentication and authorization**: session handling, role checks, judge endpoint authentication, OTP flows.
- **Cross-site scripting** through problem statements, editorials, compiler output or other user-supplied content.
- **Data exposure**: hidden testcases, other users' private data or uploaded ID cards.

Out of scope: denial of service through sheer request volume, findings that need a compromised admin account, and issues in third-party dependencies that are already publicly known (Dependabot tracks those).

## Supported versions

Only the latest commit on `main` and the current production deployment receive security fixes.
