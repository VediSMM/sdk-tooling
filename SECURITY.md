# Security Policy

## Reporting a vulnerability

Report suspected vulnerabilities privately to [support@vedismm.ru](mailto:support@vedismm.ru). Include the affected version or commit, reproduction steps, impact, and any proposed mitigation that can be shared safely.

Do not open a public issue, discussion, or pull request for an undisclosed vulnerability. Do not include an active exploit, a real secret, or sensitive customer data in a report. The maintainers will coordinate disclosure after the report has been assessed and a remediation is available.

## Fixture and test-data safety

Real secrets, tokens, credentials, private keys, passwords, session identifiers, production webhook secrets, and customer data are prohibited in fixtures, test data, examples, commits, issues, and pull requests. This applies even when a credential is believed to be expired or revoked.

Use only clearly synthetic, documented test values. The fixture validator rejects known credential-like fields and permits only the repository's narrowly defined synthetic webhook test secret. Never weaken those checks to accommodate copied production data.

If sensitive data is committed accidentally, stop using the affected credential, rotate or revoke it immediately, and report the incident privately to [support@vedismm.ru](mailto:support@vedismm.ru). Removing the value in a later commit does not remove it from Git history.

## Supported versions

Security fixes are applied to the latest released minor version. Users should reproduce a report against the latest release or the current `main` branch when possible.
