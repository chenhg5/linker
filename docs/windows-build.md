# Windows desktop builds and signing

Build the desktop app from macOS, Linux or a Windows shell with GNU Make and
POSIX shell utilities (for example Git Bash):

```sh
make windows-app VERSION=v0.3.0
GOARCH=arm64 make windows-app VERSION=v0.3.0
```

The output is `bin/Linker.exe`. The target runs pinned
`github.com/tc-hib/go-winres@v0.3.3` on the build host before cross-compiling
the app. Go downloads the tool on first use. The existing
`cmd/linker-app/build/icon-1024.png` supplies the Explorer icon at multiple
sizes. File and product version strings use `VERSION`; the tool derives
Windows' numeric version fields from that string (`v0.3.0` becomes
`0.3.0.0`). Use a release-style `VERSION` for meaningful numeric fields.
Product name and file description
are `Linker`, and the original filename is `Linker.exe`.

The GUI manifest enables common controls and per-monitor DPI awareness;
the app runs as the invoking user. No administrator prompt is added.
The architecture-specific resource object is removed after the build,
including failed builds. The Release workflow uses the same target for
amd64 and arm64. Windows CLI builds are separate from this desktop target.

## Signing options (research, 2026-12-01)

These builds remain unsigned. An icon and version information do not
establish a verified publisher or remove SmartScreen warnings.

| Option | Indicative cost (USD) | Setup and GitHub Actions |
| --- | --- | --- |
| Azure Artifact Signing (formerly Trusted Signing) | Basic approximately $10/month, 5,000 signatures/month. Confirm the subscription's regional quote. | Azure subscription and Entra tenant, identity validation, Public Trust certificate profile, then restricted signer role. The official Action supports OIDC on a Windows runner; private keys stay managed by Azure. |
| SignPath Foundation OSS program | Free if accepted. | Apply with the public project and releases; meet OSS, maintenance, MFA, review and release approval requirements. The Foundation is the certificate publisher. Its GitHub Action submits build artifacts for policy-controlled signing. Acceptance and turnaround are not guaranteed. |
| Purchased OV certificate | Microsoft gives $300–500/year as a general estimate; actual CA, hardware and cloud signing fees vary. DigiCert currently advertises public certificates starting at $44/month with a 12-month subscription. Obtain an OV-specific quote. | Organization validation and a compliant hardware token or HSM. A USB token needs a physically attached/self-hosted signing runner; a cloud HSM service can support hosted GitHub Actions. An exportable PFX secret is not the current public code-signing model. |

Azure's current product-specific eligibility list includes organizations in
the US, Canada, EU, UK, Australia, New Zealand, Japan, South Korea, Singapore,
Switzerland, Norway and Israel; individual developers must be in the US or
Canada. Confirm the publisher's legal eligibility before choosing it.
The older MSIX overview has a shorter geography list; use the Artifact
Signing quickstart for eligibility.

Recommendation: apply to SignPath first if its publisher and approval model
is acceptable. Ask SignPath to review the embedded Wintun prebuilt-binary
license: its OSS terms exclude proprietary components except system
libraries, so Linker's acceptance must not be assumed from its GPL license
alone. Azure is the inexpensive paid fallback when the publisher
qualifies. Buy OV when publisher identity, geography or service requirements
make those options unsuitable. No application, purchase or signing
integration has been made as part of this change.

Once selected, sign the final executable with SHA-256 and a timestamp,
verify Authenticode, and only then calculate `SHA256SUMS` and publish. Sign
both architectures and any separately shipped helper/CLI. Keep signing
authorization restricted to approved release commits. Code signing proves
publisher and integrity; SmartScreen reputation can still take time.

Sources:

- [Microsoft signing options and cost estimates](https://learn.microsoft.com/en-us/windows/msix/package/signing-package-overview)
- [Azure pricing and signature quotas](https://azure.microsoft.com/en-us/pricing/details/artifact-signing/)
- [Artifact Signing setup and current eligibility](https://learn.microsoft.com/en-us/azure/artifact-signing/quickstart)
- [Official Azure Action OIDC setup](https://github.com/Azure/artifact-signing-action/blob/main/docs/OIDC.md)
- [SignPath Foundation terms](https://signpath.org/terms), [application](https://signpath.org/apply) and [GitHub Action](https://github.com/SignPath/github-action-submit-signing-request)
- [DigiCert pricing, key storage and integrations](https://www.digicert.com/signing/code-signing-certificates)
