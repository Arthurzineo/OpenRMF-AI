# Security policy

**Do not post suspected vulnerabilities, credentials, evidence files, personal details or browser traces in public issues or pull requests.**

Use [Report a vulnerability](https://github.com/Arthurzineo/OpenRMF-AI/security/advisories/new) to contact the maintainers privately. If the form is unavailable, request a private channel without sharing sensitive details in public.

Report the version or commit, affected workflow, caller role, expected boundary, observed effect and a minimal example using only synthetic data. Do not access other organizations' records or test systems without permission. If a secret is exposed, revoke or rotate it immediately; deleting a file is not enough.

The current pre-release line receives best-effort review. No stable or long-term support line exists. Maintainers should acknowledge reports privately, confirm scope with synthetic data, agree on disclosure timing, prepare a tested fix and document affected versions and upgrade steps.

## Operator responsibilities

Keep the default development stack private. Require HTTPS, separate runtime secrets, restricted proxy trust and persistent protected storage. Membership and data access are scoped by organization; administrators must review assignments, inactive users and evidence links. Email verification is optional, not a gate on account creation. Uploaded files and external URLs are untrusted. Do not assume antivirus scanning, immutable audit storage, encrypted backups or regulatory certification. See [operations](docs/operations.md).
