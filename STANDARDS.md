# The standards Duskgrass is held to

Looked up on 24 December 2026. "Met" means there is a check or a file that shows it. This is our own reading, not an audit.

| Standard | What it asks of us | Where we are |
|---|---|---|
| NIST SSDF, SP 800-218 v1.1 (a 1.2 revision has been in draft) | Protected code, reviewed changes, tested releases, a way to take in vulnerability reports | Partly. Tests, vet, private-word search, licence check, govulncheck and a twice-built release in `release/gate.sh`; private reporting in SECURITY.md. No written threat model |
| OWASP ASVS 5.0 | For the local web page: a token on every request, same-origin, content security policy, input limits | Partly. Not checked item by item |
| OWASP Top 10 for LLM applications | Model and web text is never an order; a person approves what acts | Met for the actions that ask. Keep testing new tools as they arrive |
| SLSA 1.2, build track | A release can be traced to the source that made it | Partly. The build repeats byte for byte; no signed provenance, and CI actions are pinned by tag, not by commit |
| NIST SP 800-63-4 | Passkeys and phishing-resistant sign-in | Not ours to do yet: Duskgrass has no accounts of its own |
| EU Cyber Resilience Act | Reporting of exploited holes has applied since 11 September 2026 to products sold in the EU | A free project outside commerce is largely outside it. Check again before anything is charged for |
| Sri Lanka PDPA 9 of 2022, GDPR, CCPA | Rights to see and delete one's data | For the person's letters only. The profile's letters name no law as binding, since which one holds depends on both sides |

## Open, most useful first
1. Sign releases (a code-signing certificate costs money: the owner's call) and publish an SBOM beside them.
2. Pin CI actions by commit, and run govulncheck on every change, not only at release.
3. Write the threat model: what an outside AI, a web page, an add-on, and another program on the PC can each reach.
