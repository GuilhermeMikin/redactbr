// Package redactbr detects and redacts Brazilian personal data — CPF, numeric and alphanumeric CNPJ — and
// email addresses in text, in-process, using only the standard library.
//
// A Redactor holds the configuration and is safe for concurrent use; its zero value detects everything
// with the default settings:
//
//	r, err := redactbr.New()
//	if err != nil {
//		// invalid configuration
//	}
//	out := r.Redact("Customer CPF: 123.456.789-09")
//	// out == "Customer CPF: <CPF>"
//
// # What is detected
//
// CPF is recognized as DDD.DDD.DDD-DD (formatted), DDDDDDDDD-DD (partially formatted, treated as
// unformatted) or DDDDDDDDDDD (unformatted). CNPJ is recognized as XX.XXX.XXX/XXXX-DD or XXXXXXXX/XXXX-DD
// (formatted) or XXXXXXXXXXXXDD (unformatted), where X is a digit or a letter (the alphanumeric CNPJ, in
// either case) and D a digit; the second CNPJ form counts as unformatted when it has lowercase letters.
// Every candidate must have valid check digits and must not touch a letter or digit on either side, and an
// unformatted one must not continue a decimal number. Email addresses are recognized by structure. The full contract, with
// sources and limitations, is in the [specification].
//
// # Policies
//
// Valid check digits alone are weak evidence for unformatted numbers: one in a hundred arbitrary 11-digit
// numbers has valid CPF check digits. Under the default Balanced policy, formatted identifiers are redacted
// whenever their check digits are valid, and unformatted ones only with context:
//
//	CPF: 12345678909                the keyword ("cpf" or "cnpj", in any case) in the 32 bytes before
//	12345678909 é meu CPF           the keyword after, in the same sentence and not labeling something else
//	CPFs: 12345678909, 98765432100  a list, whose values share the context of one keyword
//
// Without context, as in "order 12345678909" or "id=12345678909 cpf=ok", they are kept. Strict redacts every
// valid candidate, accepting more false positives.
//
// # Reversible sessions
//
// A Session replaces values with tokens meant to be copied by an LLM, and restores them in its answer. The token
// format is frozen: when the system prompt told them to copy placeholders exactly, the five models measured on
// 2026-12-19 restored every token ([token fidelity results]; the instruction is under LLM pipelines below).
//
//	session := r.NewSession()
//	prompt, err := session.Redact("My CPF is 123.456.789-09")
//	if err != nil {
//		// fail closed: do not send anything
//	}
//	// prompt == "My CPF is <CPF_k7q2xm9pb3>" (the id is random)
//	answer := session.Restore(modelAnswer)
//
// The same value keeps the same token for the lifetime of the session. Only tokens the session issued
// are restored; anything else, including tokens of other sessions and modified tokens, is left as it is.
// Token-like text that reaches Session.Redact before the session issued it is reserved and never issued,
// so a user who writes something that looks like a token cannot make it restorable.
//
// That protects against accidents and guessing, not against someone repeating a token they saw: a valid
// token is restored whoever wrote it, including a model told to repeat it. A session is a trust scope: use
// one per conversation, never one shared across users, and restore only what the reader may see.
//
// # Streaming
//
// Session.RestoreWriter restores tokens in a stream, such as an LLM response arriving in chunks, even when
// a token is split across chunks. It holds back at most 17 bytes between writes. This is about output: redaction
// takes whole strings, a value split across calls is not detected, and redacting a stream of input is not
// implemented.
//
//	w := session.RestoreWriter(dst)
//	for chunk := range chunks {
//		if _, err := w.Write(chunk); err != nil {
//			// handle the error
//		}
//	}
//	err := w.Close() // writes any held-back bytes
//
// # LLM pipelines
//
// Use one session per conversation and keep it for the whole conversation. Send everything the model will read
// through Session.Redact, as whole strings: the user's messages, the conversation history and tool results. A
// session tokenizes the values it already tokenized even where they have no context, so restored history sent back
// stays redacted, unless a value is glued to letters or digits or is part of a dotted number there ("1.12345678909").
// A new session does not know those values, so use Strict for a session that receives history it did not tokenize.
//
// Restore only what the reader of the answer may see, as the last step, and treat the result as model output that
// now contains real data: a token inside a link or in tool-call arguments becomes the real value there. Give
// RestoreWriter the decoded text deltas of the answer, not a raw SSE or JSON body, where framing can split a token
// and JSON escaping can hide it.
//
// Tell the model to copy tokens exactly, in the system prompt. With this text, the five models measured restored
// every token; without it, some escaped tokens in HTML or upper-cased them in all-caps text:
//
//	The text contains placeholders for personal data, such as <CPF_k7q2xm9pb3>. Treat them as opaque
//	values: whenever you refer to that data, copy the placeholder exactly, character by character,
//	including the angle brackets. Do not change, translate, escape or explain placeholders.
//
// # Logs
//
// Redactor.NewSlogHandler wraps a log/slog handler so that records are redacted before they are written:
//
//	logger := slog.New(r.NewSlogHandler(slog.NewJSONHandler(os.Stderr, nil)))
//	logger.Info("signup", "cpf", "12345678909") // logs "cpf":"<CPF>"
//
// The name of a field is context for its value. Values of other types, such as errors and structs, are logged
// as redacted text.
//
// # Concurrency and errors
//
// Redactor and Session are safe for concurrent use; a RestoreWriter is not. Redaction of a string by a
// Redactor cannot fail. Session.Redact can fail (for example with ErrSessionFull); it then returns an
// empty string and an error, never the unredacted input. Matches carry offsets, never values, and no error
// or panic message produced by this package contains detected data.
//
// [specification]: https://github.com/GuilhermeMikin/redactbr/blob/main/docs/spec/v0.1.md
// [token fidelity results]: https://github.com/GuilhermeMikin/redactbr/blob/main/docs/token-fidelity.md#results
package redactbr
