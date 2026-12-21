# Decisions log

Smaller decisions, verification notes and session context, oldest first. Decisions with long-term
architectural weight live in [`docs/adr/`](adr/). Later entries correct earlier ones instead of rewriting them.

Dates are when the decision was recorded. "Accessed" dates are when a source was opened.

---

## 2026-10-30 — Session 1: project bootstrap

### D-001 Git identity and DCO

- Commits are authored and signed off (`git commit -s`) with the identity already configured in git on the
  maintainer's machine (`user.name` `GuilhermeMikin` and the maintainer's personal email).
- Checked before the first commit: the same identity authors the maintainer's existing public repository
  history (`GuilhermeMikin/ai-portfolio-template`), and GitHub resolves that email to the account
  `GuilhermeMikin` (commit API `author.login`). No identity was invented or changed.
- Reversible: future commits could use another identity; existing sign-offs stay as they are.

### D-002 Module path casing

- `github.com/GuilhermeMikin/redactbr`, matching the canonical login returned by `gh api user`
  (`"login": "GuilhermeMikin"`). The same casing is used in `go.mod`, imports, README, examples and CI.

### D-003 Supported Go versions

- Source: <https://go.dev/doc/devel/release> (accessed 2026-10-30): "Each major Go release is supported
  until there are two newer major releases." Current releases: go1.27.0 (2026-08-19, latest patch go1.27.3,
  2026-10-19) and go1.26.0 (2026-02-10, latest patch go1.26.10, 2026-10-19). Go 1.25 is no longer supported.
- `go.mod` declares `go 1.26.0` (the oldest supported release); CI tests Go 1.26.x and 1.27.x. Declaring an
  older version would claim compatibility that CI does not test.
- The maintainer's machine has go1.25.6 (unsupported). Development in session 1 used
  `GOTOOLCHAIN=go1.27.3` (a toolchain downloaded and verified by the go command into the module cache);
  nothing was changed in the system installation.
- `crypto/rand.Read` "never returns an error, and always fills b entirely" (<https://pkg.go.dev/crypto/rand>,
  accessed 2026-10-30); the minimum Go version guarantees this behavior.
- Reversible.

### D-004 Repository stays private until manual review

- The repository remains private until a manual review confirms the API, README, security properties,
  test suite, benchmark methodology and launch positioning.
- A future public launch requires at least: CPF, numeric CNPJ, alphanumeric CNPJ, actual redaction, tests,
  benchmark, runnable example, coherent README and CI. Tagging `v0.1.0` is a separate, later decision.

### D-005 Development tools

- golangci-lint v2.15.0 and govulncheck v1.9.0 were installed with `go install` into `~/go/bin` (user
  level). They are not module dependencies. CI pins the same versions.
- GitHub Actions are pinned to full commit SHAs (resolved from the release tags with the GitHub API on
  2026-10-30): actions/checkout v7.0.1 `3d3c42e5aac5ba805825da76410c181273ba90b1`, actions/setup-go v7.0.0
  `b7ad1dad31e06c5925ef5d2fc7ad053ef454303e`, golangci/golangci-lint-action v9.3.0
  `ba0d7d2ec06a0ea1cb5fa41b2e4a3ab91d21278a`. Dependabot keeps them current.

### D-006 Validators stay internal in v0.1

- `internal/cpf` and `internal/cnpj` are not exported, to keep the public surface small while the API is
  pre-alpha. Exporting them later (for example as `redactbr/brdoc`) is backwards compatible; open question
  for the review, since an alphanumeric CNPJ validator has standalone value.

### D-007 CPF source

- No normative publication of the CPF check-digit algorithm was located. The implementation matches the
  routine `TestaCPF` on the Receita Federal's public CPF status page (spec §3.1), which is an official
  implementation. Recorded as "pending official source" for the normative text.

### D-008 CNPJ sources and an error in the official FAQ

- Algorithm, vectors and format from the Receita Federal DV manual, its reference routines
  (`codigos-cnpj.zip`) and the FAQ (spec §3.2). The manual is byte-for-byte identical to the Serpro PDF.
- FAQ question 23, example 1 (`AA345678/0003-29`) does not satisfy the algorithm (it yields `86`). We
  follow the algorithm and keep the example as a negative vector (spec §3.3).
- The IN RFB 2.229/2024 text could not be rendered (JavaScript-only portal); dates come from the Receita
  Federal project page (published 2024-10-15, in force 2024-10-25, assignments from July 2026).

### D-009 Repeated digits

- Only the all-zero CPF and CNPJ are rejected, matching the official routines. `111.111.111-11` and similar
  are valid candidates and are redacted. Many third-party validators reject repeated digits by convention;
  no official rule was found, and redacting a placeholder is cheap. Reversible.

### D-010 Lowercase alphanumeric CNPJ in detection

- The official format and validator use uppercase letters. Detection folds case before validation in every
  shape (spec §8.1), accepting more false positives under Strict for lowercase codes. Reversible; flagged
  for review.

### D-011 Recognized shapes

- Formatted: `DDD.DDD.DDD-DD`; `XX.XXX.XXX/XXXX-DD`; `XXXXXXXX/XXXX-DD` (used in the official FAQ).
  Unformatted: digits only; `DDDDDDDDD-DD` (a lone check-digit hyphen is common to many identifiers).
  Partial or alternative punctuation is not a candidate. Spec §5.

### D-012 Boundaries (the rule on `.` narrowed by D-034)

- Letters and digits of any script block a candidate; `_`, `-`, `/` and `,` do not. A `.` next to an ASCII
  digit blocks it (decimals and dotted numbers). The comma stays a boundary so CSV columns remain
  detectable. Spec §6.

### D-013 Context keyword window (superseded by D-026)

- Under Balanced, unformatted values need `cpf`/`cnpj` (ASCII case-insensitive substring) entirely within
  the 32 bytes before the value. Before-only and fixed size for v0.1; making it configurable or adding an
  after-window is an open question. ADR-0005.

### D-014 Token design

- `<ENTITY_id>` with a 10-character lowercase Crockford base32 id (50 bits from `crypto/rand`) per value;
  no counter and no session tag; reservation of look-alikes seen in input; byte-for-byte matching.
  Alternatives and reasoning in ADR-0004. 10 characters rather than 8: under generous assumptions (10^6
  guesses, 10^3 tokens) guessing stays below 10^-6, at a small cost in length.

### D-015 Session capacity

- Default 10,000 entries (distinct values plus reservations) per session, configurable with
  `WithMaxSessionValues`. Bounds memory per conversation; exceeding it fails closed (`ErrSessionFull`).
  Token-like input consumes capacity; accepted because sessions are per conversation (spec §12.5).

### D-016 Session keys and restored form

- CPF/CNPJ keys drop separators and fold case; email keys lowercase only the domain (local parts are
  case-sensitive). Restoration returns the form first seen in the session.

### D-017 Streaming API shape

- `Session.RestoreWriter(io.Writer) *RestoreWriter` with `Write`/`Close`, following `base64.NewEncoder`
  and `gzip.Writer`: it fits push-style SDK streams (write each text delta) and `io.Copy` of plain text.
  It must be fed decoded text, not a raw SSE or JSON body (framing between token halves; JSON escaping of
  `<` and `>`, which Go's `encoding/json` does by default — checked on 2026-10-30). No `io.Reader` variant
  until there is demand.

### D-018 Email scope

- Pragmatic subset of RFC 5322 addr-spec with RFC 5321 length limits (spec §10); no quoted local parts or
  IP literals. Default enabled.

### D-019 slog deferred (superseded by D-030)

- The `slog.Handler` was the first item on the cut list. It is deferred to keep the bootstrap's effort on
  the core guarantees; it goes into v0.3 integrations ("observability, slog first").

### D-020 Name check

- No conflict found for `redactbr` on GitHub, pkg.go.dev, proxy.golang.org, PyPI, npm or a web search
  (2026-10-30; details in `docs/prior-art.md`). Trademark registries were not searched.

### D-021 Formatting without contents

- `Session` and `RestoreWriter` implement `String`/`GoString` with counts only; the writer's reusable
  output buffer holds restored values, and `%+v` would otherwise print it. Inspired by obscura's vault.

### D-022 Scanner pre-filter

- Identifier shapes are only tried on runs of ASCII letters and digits whose length and next separator can
  start a shape (2/3 + `.`, 8 + `/`, 9 + `-`, or exactly 11 or 14). About 5x faster on text without
  personal data on the development machine; equivalence checked against the regexp oracle and fuzzing.

### D-023 Fixtures and examples

- Tests, examples and the README use generated values (`123.456.789-09`, `11.223.344/5566-13`,
  `AB.12C.D34/EF56-02`, `ana.silva@example.com`). Official vectors from the Receita Federal appear only in
  validator tests and in two detection tests (FAQ examples), cited.
- A fuzzing regression input (`testdata/fuzz/FuzzRedact/…`, the string `0@0.AA@0.AA`) is committed: it
  made overlapping email matches panic in `Redact` before the fix.

### D-024 Independent review before the first push

An independent review (a separate agent, read-only, with reproductions) ran before the first push. Changes:

- **Zero `Redactor`**: it detected nothing, which contradicted the fail-closed rule. Fields now record
  disabled entities and a zero capacity means the default, so a zero `Redactor` behaves like `New()`.
- **Email**: the domain scan was all-or-nothing, so `ana@example.com-thanks`, `ana@example.com.2` and
  addresses followed by long punctuation were missed, and the `FuzzRedact` Strict invariant could fail in
  CI. Now the longest valid domain prefix wins and limits apply after trimming; `xn--` in any case;
  apostrophes and combining marks in local parts. Other RFC 5322 `atext` characters stay excluded (they
  pull URL text into matches).
- **Memory**: stored values and reservations were substrings that kept whole inputs alive; now copies.
- **Boundaries**: `ª`/`º` are boundaries (`nº123.456.789-09`); combining marks continue words; a `.` right
  after a detected value is a separator, which also fixed a second Strict-invariant failure found while
  fuzzing the fixes (`12345678909.A0000000500000`). Values glued to an ASCII word (`CPF123.456.789-09`)
  stay undetected; documented.
- **Policy**: the CNPJ shape without dots counts as formatted only without lowercase letters (URL path
  segments such as `20261030/main-12` were redacted under Balanced). Keywords may contain dots (`C.P.F.`).
- **Tests**: `FuzzSessionRoundTrip` now uses a low-entropy random source, so removing the reservation makes
  it fail (checked by mutation); new regression seeds; CI prints new fuzz failures; benchmark comments
  corrected and a numbers-heavy benchmark added; `RestoreWriter` formats safely by value and clears its
  reusable output buffer.
- **Docs**: the spec, README, doc.go and CLAUDE.md were corrected where they promised more than the code
  (oracle coverage, "always" for formatted values, SSE bodies, one-pass wording).

---

## 2026-11-06 — Session 2: v0.1 review and hardening

### D-025 A written official source for the CPF check digits

- Found the written rule: `REGRA_VALIDA_CPF` in the e-Financeira manual, Anexo II, versions 2.1.1 and 2.1.2
  (spec §3.1). It supersedes the "no publication located" part of D-007. The worked example (`280012389-38`)
  entered the validator tests as an official vector, and the rule was ported for a differential test.
- Classification, to keep official implementation apart from normative rule: the manual is official
  technical documentation under an Ato Declaratório Executivo Cofis and governs the validation of that
  filing; `TestaCPF` is an official implementation; IN RFB 2.172/2024 is the CPF regulation and **was not
  read**, so a normative definition of the check digits stays `pending official source`.
- Why it was not read: `normas.receita.fazenda.gov.br` and `normasinternet2.receita.fazenda.gov.br` render
  with JavaScript, and the API behind them returned HTTP 403 to anonymous requests. The Diário Oficial search
  did not return the act. The access control was not worked around.
- Details for whoever repeats this: `sped.rfb.gov.br` answers on HTTP only. SHA-256 of the PDFs read:
  `faadc79d1556bdf822c25e9fef4e93522a5626f120d5b030a13d823241e6d4ec` (2.1.2),
  `6b1b1d2494b68bf297fdfd141eaf1aa22a1430117c79ebecec9539e1532354b2` (2.1.1). The site's list of acts and
  the manuals' covers disagree on the dates of the acts (nº 10: 19 and 25 May 2026; nº 9: 16 and 22 April
  2026), so this project cites them by number. The site's "version in production" page still lists 2.1.1;
  the rule's text is identical in both versions.

### D-026 Context after the value and across lists

- `12345678909 é meu CPF` is redacted under Balanced now. The rule after a value is stricter than the rule
  before it (spec §7): no digit, line break, backslash or sentence end in between; a word of its own; not the
  label of what follows.
- Why not the same substring window on both sides. On 36 hand-written sentences whose number has valid check
  digits (16 where the keyword is about the number, 20 where it is not; they are in
  `TestRuleAfterValueAgainstSymmetricWindow`), a symmetric 32-byte window accepted
  15 of the 16 and **all 20** of the others, among them `id=… cpf=…`, `{"id":"…","cpf":"…"}`, `pedido … cpf
  …` and the next line of a log. The adopted rule accepts 15 of the 16 and 1 of the 20. What it gets wrong:
  it keeps `12345678909 é meu CPF: segue` (the colon reads as a label) and it redacts `pedido 12345678909 do
  cliente sem CPF`, which no rule on words can tell apart. These sentences show the shapes that matter; they
  are not a measurement on real traffic, and a wrong acceptance needs the number to have valid check digits
  (one in a hundred).
- A list shares its keyword: a value within 32 bytes after a value of the same entity with context has
  context too, and a keyword after a value also reaches back over the values before it in the same run. Each
  entity has its own run, so a CNPJ between two CPFs does not end a list (D-033).
  Before this, `CPFs: a, b, c, d` left `d` in the clear, past the window, and a column under a `cpf` header
  leaked from its fourth row on. A false positive here also needs valid check digits, for each value, so
  lists add little risk. A formatted value without a keyword does not start a list: it says nothing about
  the number after it.
- The window stays at 32 bytes and fixed. The list rule removed the case that argued for a larger one.
- Cost, measured against the previous commit with alternating runs on the development machine: about 12% on
  mixed text under Balanced (about 100 ns per detected value, since each now looks for context) and none
  beyond noise on text without personal data or under Strict.
- Reversible, but it changes what is redacted, so it should settle before `v0.1.0`.

### D-027 Escape sequences written out as two characters

- `"lista:\n123.456.789-09"` was not redacted, even though the value is formatted: `n123` is a run of letters
  and digits, so the value had no left boundary. Tool results often reach models as JSON and the README
  tells callers to send them through the session, so this was a real leak under the default policy.
- The letter of `\n`, `\r` or `\t` no longer glues a value to it, and an email local part starts after it.
  Other escapes are not covered: `\u00a0` before a value and `\/` inside a CNPJ, which JSON allows
  ([RFC 8259 §7](https://www.rfc-editor.org/rfc/rfc8259), accessed 2026-11-06), stay undetected; JSON-aware redaction is planned for v0.2.
- A false positive needs a path such as `C:\new…` whose remainder is a whole candidate with valid check digits.

### D-028 Review of the reversible tokens

Reviewed the grammar, collisions, look-alikes, isolation, forgery, mutation, concurrency and streaming against
the code, with new tests and mutation checks.

- **Held up:** byte-for-byte matching (`TestNoSingleByteEditOfATokenRestores` tries every single-byte edit),
  reservation including look-alikes and new values in one call, isolation by issued set even when two sessions
  draw the same id, re-draws on collision, bounded streaming, restoration without re-scanning, and concurrent
  issuing with streams (`TestConcurrentRedactAndStreams`, with ids from a small space).
- **Fixed:** `%+v` of a dereferenced `Session` printed its values, against spec §12.7, so the state now sits
  behind a pointer; `RestoreWriter` ignored short writes that came without an error.
- **Stated plainly:** the docs said what the mechanism does, and readers could take that as more than it is.
  Spec §12.8 now separates accidents from adversaries: nothing protects against someone who repeats a valid
  token, against a model swapping two valid tokens, or against a restored value steered into a link or tool
  call. Tests pin the limits down. The practical advice follows from it: restore only what the reader may see,
  and keep data they must not see out of that session.
- **Left as is:** `Session.Redact` builds its output while holding the write lock. A session belongs to one
  conversation, so contention is low and the change has no measured benefit yet.
- **Token grammar stays provisional** until the fidelity harness runs against real models (D-029).

### D-029 Token fidelity harness

- `internal/tokenfidelity` measures token round trips with LLMs. It is `package main` under `internal/` because
  it is a development tool, not API or a CLI (the CLI is planned for v0.3), and because `go test ./...` then
  covers it. Details and the decision rule for the grammar are in `docs/token-fidelity.md`.
- **No real model had been measured as of 2026-11-06.** No credentials were used and no paid call was made; all results
  so far come from simulated models and local test servers, which test the harness and not the models. A review
  agent did reach provider endpoints without credentials (D-034).
- Provider calls use `net/http` rather than official SDKs, because ADR-0002 keeps the module free of
  dependencies. A separate module could use the SDKs, at the cost of a second `go.mod` for two small requests.
- Sampling parameters are left out, since API version `2026-10-21` of the Claude API rejects them and a pipeline
  gets the default anyway. No fallback model is configured, so that a run measures the model it names.
- A run is capped (`-max-requests`), plain HTTP is refused except on localhost, redirects are not followed (a
  custom key header would follow them: `net/http` drops only sensitive headers such as `Authorization` on a
  redirect to another domain, <https://pkg.go.dev/net/http>, accessed 2026-11-06), and the key appears in no report.

### D-030 `slog` handler in v0.1

- D-019 deferred it for lack of time, not because of doubts. It took about 100 lines plus tests, so it went in.
- **The name of a field is context for its value.** The obvious handler redacts each string on its own, and then
  `slog.String("cpf", "12345678909")`, the way a value most often reaches a log, has no keyword next to it and
  stays in the clear. Values are therefore judged as if they followed `name=`. Numbers are checked for the same
  reason: `slog.Int64("cpf", 12345678909)`.
- **Other values become redacted text.** The alternative, leaving a struct alone when its text has no match, is
  not safe: a JSON handler marshals fields behind pointers that `%+v` shows only as addresses. Failing closed
  costs structure in the log, and the spec says so.
- **Only the field's own name counts**, not the message or other attributes. That leaves `tipo=cpf doc=…` under
  Balanced; tying attributes together would need to buffer and guess. Strict covers callers who need it.
- **A method on `Redactor`, in the root package,** rather than a subpackage. Importing `log/slog` adds 258 KB (14%)
  to a minimal stripped binary that does not use it, measured on the development machine, and nothing to one that
  already does. A subpackage would save that but would need another exported method for the field logic, on top
  of a new package. Reversible until `v0.1.0`; settled in D-041.
- Conformance is checked with `testing/slogtest`. Measured in `BenchmarkSlogHandler` against
  `BenchmarkSlogBaseline`.

### D-031 Public API review

Reviewed as a Go developer using the library, before `v0.1.0`. Kept, for these reasons:

| Item | Decision | Why |
|---|---|---|
| Validators in `internal/` | Kept | Exporting later is backwards compatible; nothing needs them public yet |
| `Balanced`, `Strict` | Kept | Short and clear at the call site (`redactbr.Strict`); a prefix adds length, not meaning |
| `Session.RestoreWriter` | Kept | It takes a session and a writer; `NewRestoreWriter(s, w)` would read no better |
| Case-insensitive CNPJ | Kept, documented | README and spec §8.1 state the difference from the official format |
| `123456789-09` | Kept as partially formatted | Same policy as unformatted; the docs now use that name |
| `Option func(*config)` | Kept | Callers cannot write their own options, which keeps validation in `New` |
| `(*Session).Redact` returning an error, `(*Redactor).Redact` not | Kept | A session can fail (capacity, randomness) and a pure scan cannot; the signatures say so |
| No `Match.Text`, no value in `Match` | Kept | It is what makes a `Match` safe to log; `text[m.Start:m.End]` is there for who needs it |
| `Find` returning nil when nothing matches | Kept | The usual Go idiom, safe to range over |

Changed: formatting a dereferenced `Session` no longer prints its contents (D-028), a `Session` must come from
`NewSession` (its zero value panics on use, with nothing in the message, and the docs say so), and `Find`'s comment
now says it reports positions. `RestoreWriter` is checked at compile time to be an `io.WriteCloser`.

Compatibility risks that remain before `v0.1.0`: the token grammar (D-029); adding fields to `Match` would break
callers using unkeyed literals, which Go's own compatibility promise allows for its library
(<https://go.dev/doc/go1compat>, accessed 2026-11-06); and the policy rules in spec §7 change what
is redacted, so tightening them after the release counts as a behavior change.

### D-032 One pass over email domains

- `domainEnd` validated every prefix of a domain from scratch, which is quadratic in the 256 bytes it scans. A text
  of `a@a.a.a…` was linear overall but ran at about 3 MB/s, so a large input cost far more CPU than its size
  suggests. It now checks labels as it passes them: about 98 MB/s on the same input, on the development machine.
- Behavior is unchanged: `email_test.go` keeps the old rule as a reference for a differential test and a fuzz target.

### D-033 Corrections from an independent review of the documents

A separate agent checked the documents against the code and the sources before the first public release. Corrected:

- **`TestaCPF` is not used by the public CPF page.** D-007, D-009 and D-025 (and the spec and the README, until now)
  said the page validates with it. The script that defines it is loaded, but neither the page nor that script calls
  it; the form's `ValidarDados` checks only that there are 11 digits (checked 2026-11-06). The rule itself does not
  change: the e-Financeira manual gives the same digits. What rests on `TestaCPF` alone is rejecting `00000000000`.
- **A value of the other entity ended a list,** though the spec said nothing of the kind, so `CPF/CNPJ: a, b, c`
  left CPFs in the clear after a CNPJ. Each entity now has its own run. The spec's wording was the better rule.
- **Claims stated more strongly than the evidence:** "never a wrong value" (a change can produce another issued
  token, about *n*/2⁵⁰), "impossible" for look-alikes without "whole, in one call", "release candidate" for a
  pre-alpha, IN RFB 2.229/2024 cited for the check digits though its text was not read, and "unmeasured" missing
  from the godoc, the spec's grammar and ADR-0004.
- **Limits that were only in part of the docs:** whole-string input, sessions that live in one process, and JSON
  escapes that hide values even under Strict.
- **`RestoreWriter` printed its buffer** when a value of it sat in an unexported struct field. Its state is now
  behind a pointer, as in `Session`.
- The sentences behind D-026 entered the test suite, so that comparison can be repeated. The claim that every entry
  in this log says whether it is easy to reverse was removed: most did not.

### D-034 Corrections from an independent review of the code

A separate agent reviewed the changes made on 2026-11-06, with reproductions and about 120 hand-written mutants.

- **Requests that left the machine.** While mutation-testing the harness in a scratch copy, the agent removed its key
  check and ran its tests with the network open. Those tests then attempted 72 requests each to `api.anthropic.com`
  and `api.openai.com`, with an empty key, and 72 to `example.com`, with a fake key. The bodies held tokenized
  generated fixtures, no provider credentials existed in the environment, and the owner had not authorized provider
  calls. The tests depended on the harness's own checks to stay local, which is the bug: `TestMain` now refuses every
  host but the local ones, so a broken check fails a test.
- **A token could stand for two values.** `strings.ToLower` merged `ana@exampie.com` and `ana@exampİe.com` (U+0130
  lowercases to `i`), so the second restored as the first, against spec §12.8. Normalization now folds ASCII only.
- **Values left in the clear:** an address whose local part reached back into an identifier was dropped as an overlap;
  a run longer than 64 bytes hid an address glued to text; a digit after the letters of the last label, or a
  combining mark in it, hid one;
  `\"` cut a value off from its keyword in escaped JSON; and formatted values after a list number without a space
  were blocked by the rule for decimals, which they cannot be read as. That rule now covers only unformatted values.
- **Formatting:** `%s` of a dereferenced `Session` printed its values, because `fmt` follows a pointer for a verb that
  does not fit it. Sensitive state now sits two pointers away, in `RestoreWriter` too, and tests try every verb.
- **`slog`:** a name now counts whole, not only its last 32 bytes, and group names count for keys; numbers that lost
  leading zeros are tried in a field named after the entity; byte slices and arrays of any name are read as text; a
  panic `fmt` cannot survive becomes a fixed text (nothing of the value, so it does not break ADR-0003); and context no
  longer grows with group depth, which was quadratic. A cyclic map still ends the process, as with `slog.TextHandler`.
- **Harness:** a key echoed by a server is removed; `-repeats` cannot overflow past the request cap; URLs with
  credentials are refused before anything prints them; a filter's `content_filter` counts as a refusal; `Retry-After`
  is capped; a mangled id with something inside it scores as `other`, not `missing`.
- **Found by fuzzing the fixes themselves:** two of these changes made Strict unstable, leaving a value detectable
  once its neighbor was replaced (`01p00000000000.` before a long address that starts with a digit, and
  `00099099900.000000Q0/0000-00`). A `.` right before a detected address or formatted value now separates values, as
  one right after a detected value already did. Both inputs are regression seeds, and
  `TestStrictLeavesNothingDetectable` now looks for this class on every test run.
- **A second review, of these fixes,** found that the first version of the rule for the last label, any two letters
  in it, took a CNPJ's head for a domain (`ana@example.com.AB12CD34/EF56-02` left `/EF56-02` in the clear) and units for
  domains (`i7@2.6GHz`). The rule is now letters and then digits. An identifier that starts in a domain and ends past
  it is now taken in by the address, which also covers CNPJ heads made of letters, an older gap. Ending the address
  before the identifier was tried first, and left in the clear a CPF that had been dropped for being inside the longer
  address; `TestStrictLeavesNothingDetectable` found it at once.
- **Kept, on purpose:** `id 12345678909 CPF nº 98765432100` redacts the `id` one time in a hundred, since treating every
  later number as the keyword's own would lose `12345678909 é meu CPF e 98765432100 é o da minha mãe`. A letter after a
  backslash is read as an escape in `DOMAIN\rafael@empresa.example.com`, so a token holds `afael@…`; the text round
  trips. Host names shaped like a formatted CNPJ stay detected, since detection is case-insensitive by decision.

## 2026-12-12 — Session 3: public wording

### D-035 Public documents describe the library only

- ADR-0001 and the roadmap no longer mention commercial or managed components. Decision 3 of ADR-0001 (the core is
  not relicensed and detection quality is never paywalled) is unchanged; plans beyond the library are not part of
  the public documents.
- The README no longer calls the tokens "streaming-safe", which could be read as redacting streamed requests. What
  exists is restoration of tokens in streamed model output (`RestoreWriter`); streamed request redaction is a v0.2
  item.
- `SECURITY.md` points only to GitHub's private vulnerability reporting, which is enabled on the repository. The
  contact page stays in the code of conduct, the issue chooser and the README's support line.

## 2026-12-19 — Session 4: token fidelity

### D-036 Token grammar frozen after measuring real models

- The owner authorized live runs of `internal/tokenfidelity` on 2026-12-19, with his own provider keys. Results and
  settings are in [token-fidelity.md](token-fidelity.md#results); the raw outputs (about 0.8 MB, generated values
  only) are not committed.
- First run, Haiku 5.5 and Sonnet 5.5: Sonnet reached 96.3% in the `instruction` variant of the `ordinary` group,
  under the 99% rule, only because it left two emails out of `many_values`, whose prompt asked for documents. The
  owner chose to fix the prompt and run again rather than read the rule loosely. The rule was not changed.
- Second run, Claude Haiku 5.5, Sonnet 5.5 and Opus 5.5, GPT-6 Luna and GPT-6.2 Sol: 100% for every model, no
  `raw_value`, no `stream_diff`. The rule is met and the grammar in spec §12.1 is frozen; changing it is now a
  breaking change.
- Without the instruction, tokens broke in the `html` and `all_caps` stress scenarios and Haiku left personal data out
  of a confirmation, saying it would not repeat it. The README now recommends the instruction and shows its text.
- Labels are 1 to 5 uppercase ASCII letters, not a closed list of the three this version issues, so the identifiers
  planned for v0.2 fit the frozen grammar and `RestoreWriter` holds back at most 17 bytes in every version. New labels
  have to fit (`PHONE`, not `TELEFONE`). Settled on 2026-12-20, before the freeze was merged.

## 2026-12-20 — Session 5: API review before v0.1.0

### D-037 New entities are on by default

- The default is every entity the package supports, in this version and in later ones; `WithEntities` pins the set.
  `New` and the zero `Redactor` already worked that way, but the documentation of `WithEntities` named the three
  entities of v0.1 as the default.
- A data-minimization control should redact more after an upgrade, not less. Callers who need the same output across
  upgrades pin the set.

### D-038 Compatibility promise from v0.1.0

- The README's Compatibility section: the token format is stable in every version; patch releases keep the API and
  may change detection to fix bugs; new entities and detection rules come in minor releases, on by default; before
  `v1.0.0` a minor release may change the API, and the changelog says how to migrate; the two latest Go releases are
  supported.
- Whoever puts a pre-1.0 library in a pipeline that handles personal data needs to know what an upgrade can change.

### D-039 Sessions tokenize the values they know

- Found in the API review: conversation history that a session restored and that was sent back through the same
  session leaked unformatted CPF and CNPJ values under Balanced. The model's sentence (`Pronto, 12345678909
  vinculado`) has no keyword, and the policy ignored that the session had tokenized the value.
- Rule (spec §12.2): a valid unformatted candidate without context is tokenized when the session issued a token for
  its normalized value, or when the same value has context elsewhere in the same text. The policy is unchanged; the
  scan reports the candidates it kept beside the matches, and the session checks them under its write lock, so a
  call sees one state of the session.
- Two gaps found in review on 2026-12-21 and closed: for a session, a `.` right after a kept candidate separates two
  values (`12345678909.AB12CD34EF5602` left the CNPJ in the clear), and a known value that an address overlaps only
  in part follows spec §9 (`ab12cd34/ef56-02.ana@example.com` left `ab12cd34/`). A test and a fuzz target compare
  sessions that know the values with Strict.
- Not done: a known value gives no context to its neighbors (it is evidence about itself, not about the numbers next
  to it); `Redactor.Redact` does not apply the same-text rule, which would change the stateless policy, its oracle
  and the `slog` handler; sessions are not persisted (a vault is in the roadmap's future list). A new session given
  another session's history does not know its values, and the documentation points to Strict for it.
- Cost: one normalization per match and per kept candidate, only for texts with a kept candidate (an unformatted
  value with valid check digits and no context, such as one 11-digit id in a hundred).
- It widens what is redacted. Narrowing it after `v0.1.0` would be a behavior change under D-038.

### D-040 `WithSessionCapacity`

- `WithMaxSessionValues` and `DefaultMaxSessionValues` are now `WithSessionCapacity` and `DefaultSessionCapacity`.
  The limit counts the token-like strings a session reserves as well as its values, so "values" named only part of
  it; the documentation and the error message already said "capacity".
- No deprecated alias: the API may change before `v0.1.0`, and an alias would be one more name to document and
  remove later. The changelog says how to migrate.

### D-041 The `slog` handler stays in the root package

- D-030 left the choice open until `v0.1.0`. A subpackage would need another exported method on `Redactor` for the
  field logic (the handler runs the scanner with a field's name as context) and a second import path, to save
  258 KB in binaries that do not import `log/slog` otherwise (D-030), and nothing in binaries that already do.
  Moving it after `v0.1.0` would be a breaking change.

### D-042 The spec's open questions

- The context window stays at 32 bytes and is not configurable: no caller has needed another, and the rules in
  spec §7 are written and tested for one window.
- Deferred to v0.2 (roadmap): partially punctuated and spaced forms as candidates under Strict, opt-in
  normalization of full-width digits and invisible characters, and numbers that lost their leading zeros as
  candidates in text. Each widens what counts as a candidate, which the compatibility promise (D-038) puts in a
  minor release.
- CPF check digits: the normative text is still unread. On 2026-12-20 the API of the Receita Federal's legislation
  portal answered 403 to an anonymous request for IN RFB 2.172/2024, and the search of the Diário Oficial da União
  redirected to the Imprensa Nacional home page. v0.1 ships with the rule from the official technical sources in
  spec §3.1, the README says so, and it stays the one open question in spec §19.
