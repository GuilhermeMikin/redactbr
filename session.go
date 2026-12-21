package redactbr

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// ErrSessionFull is returned by Session.Redact when tokenizing the text would exceed the session's
// capacity (see WithMaxSessionValues). The session is left unchanged.
var ErrSessionFull = errors.New("redactbr: session capacity exceeded")

// errTokenCollision means that no unused token could be generated; with crypto/rand it does not happen in
// practice.
var errTokenCollision = errors.New("redactbr: could not generate an unused token")

// maxTokenAttempts bounds token generation when a random id collides with a token already issued or
// reserved.
const maxTokenAttempts = 8

// A Session replaces detected values with reversible tokens such as <CPF_k7q2xm9pb3> and restores them
// later, typically in an LLM's answer. The same value gets the same token for the lifetime of the session,
// and only tokens the session issued are restored.
//
// A session is a trust scope: everything it has tokenized can be restored into any text passed to its
// Restore methods, whoever wrote that text, so use one session per conversation, never one shared
// across users. Random ids protect against collisions and guessing, not against someone who repeats
// a token they saw; see docs/spec/v0.1.md.
//
// Use Redactor.NewSession to create a Session; the zero value is not usable. A Session lives in memory and
// cannot be exported, so it does not survive a restart. It is safe for concurrent use by multiple goroutines.
type Session struct {
	// Two pointers away, so that formatting a dereferenced Session cannot print its contents: fmt shows the
	// target of a pointer for a verb that does not fit it, as in %s, but not the target of a second one.
	*sessionState
}

type sessionState struct {
	r    *Redactor
	fill func([]byte) error // random source; crypto/rand outside tests

	mu sync.RWMutex
	*sessionData
}

type sessionData struct {
	tokens   map[valueKey]string // normalized value -> token
	values   map[string]string   // token -> original text, as first seen
	reserved map[string]struct{} // well-formed tokens seen in input before this session issued them
}

type valueKey struct {
	entity Entity
	value  string
}

// NewSession returns an empty Session that uses r's detection settings and capacity.
func (r *Redactor) NewSession() *Session {
	return &Session{&sessionState{
		r:    r,
		fill: cryptoFill,
		sessionData: &sessionData{
			tokens:   make(map[valueKey]string),
			values:   make(map[string]string),
			reserved: make(map[string]struct{}),
		},
	}}
}

func cryptoFill(b []byte) error {
	_, err := rand.Read(b)
	return err
}

// Redact returns text with every detected value replaced by a session token. Values already seen by the
// session reuse their token; equal values written differently (123.456.789-09 and 12345678909) share one.
//
// Well-formed tokens that appear in text but were not issued by this session are reserved: the session
// will never issue them, so text that arrives looking like a token can never be restored into a value.
// Tokens the session did issue (for example in conversation history sent again) are left as they are.
//
// Under the Balanced policy, an unformatted CPF or CNPJ without context is tokenized as well when the session
// already tokenized that value, or when the same value has context elsewhere in text. Conversation history that
// was restored and is sent again therefore stays redacted where the model wrote a value without a keyword, as
// in "Pronto, 12345678909 vinculado". The exception, under Strict too, is a value glued to letters or digits or
// that is part of a dotted number, as in "1.12345678909": it is not detected. A new session does not know the
// values of old history: use Strict for a session that receives history it did not tokenize.
//
// Text must be whole: a value split across two calls is not detected. On error, Redact returns an empty string
// and leaves the session unchanged; it never returns text with values left in place.
func (s *Session) Redact(text string) (string, error) {
	ids, emails, kept := s.r.findKept(text)
	literals := tokenLiterals(text)
	if len(ids) == 0 && len(emails) == 0 && len(kept) == 0 && len(literals) == 0 {
		return text, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ms := mergeMatches(text, s.withKnown(text, ids, kept), emails)

	newReserved := make(map[string]struct{})
	for _, lit := range literals {
		if _, issued := s.values[lit]; !issued {
			if _, ok := s.reserved[lit]; !ok {
				newReserved[strings.Clone(lit)] = struct{}{}
			}
		}
	}
	type newValue struct {
		key      valueKey
		original string
	}
	var fresh []newValue
	keys := make([]valueKey, len(ms))
	pending := make(map[valueKey]string) // key -> token for values new in this call
	for i, m := range ms {
		k := valueKey{m.Entity, normalize(m.Entity, text[m.Start:m.End])}
		keys[i] = k
		if _, ok := s.tokens[k]; ok {
			continue
		}
		if _, ok := pending[k]; ok {
			continue
		}
		pending[k] = ""
		// Clone: a substring would keep the whole input, and any undetected data in it, alive.
		fresh = append(fresh, newValue{k, strings.Clone(text[m.Start:m.End])})
	}
	if len(s.values)+len(s.reserved)+len(newReserved)+len(fresh) > s.r.capacity() {
		return "", ErrSessionFull
	}

	taken := func(tok string) bool {
		_, issued := s.values[tok]
		_, reserved := s.reserved[tok]
		_, reservedNow := newReserved[tok]
		return issued || reserved || reservedNow
	}
	generated := make(map[string]struct{}, len(fresh))
	for _, v := range fresh {
		tok, err := s.newToken(v.key.entity, func(t string) bool {
			_, dup := generated[t]
			return dup || taken(t)
		})
		if err != nil {
			return "", err
		}
		generated[tok] = struct{}{}
		pending[v.key] = tok
	}

	// Nothing can fail from here on.
	for lit := range newReserved {
		s.reserved[lit] = struct{}{}
	}
	for _, v := range fresh {
		tok := pending[v.key]
		s.tokens[v.key] = tok
		s.values[tok] = v.original
	}

	var b strings.Builder
	b.Grow(len(text))
	last := 0
	for i, m := range ms {
		b.WriteString(text[last:m.Start])
		b.WriteString(s.tokens[keys[i]])
		last = m.End
	}
	b.WriteString(text[last:])
	return b.String(), nil
}

// withKnown returns ids with the candidates of kept whose value the session has tokenized before or that ids has
// elsewhere in text. Both come from findKept. A known value does not give context to the values around it.
func (s *Session) withKnown(text string, ids, kept []Match) []Match {
	if len(kept) == 0 {
		return ids
	}
	inText := make(map[valueKey]struct{})
	for _, m := range ids {
		inText[valueKey{m.Entity, normalize(m.Entity, text[m.Start:m.End])}] = struct{}{}
	}
	n := len(ids)
	for _, c := range kept {
		k := valueKey{c.Entity, normalize(c.Entity, text[c.Start:c.End])}
		_, issued := s.tokens[k]
		_, here := inText[k]
		if issued || here {
			ids = append(ids, c)
		}
	}
	if len(ids) > n {
		slices.SortFunc(ids, compareOffsets)
	}
	return ids
}

// newToken returns a random token for entity for which taken reports false.
func (s *Session) newToken(entity Entity, taken func(string) bool) (string, error) {
	var id [idLen]byte
	for range maxTokenAttempts {
		if err := s.fill(id[:]); err != nil {
			return "", fmt.Errorf("redactbr: reading randomness for a token: %w", err)
		}
		for i, b := range id {
			id[i] = idAlphabet[b&31] // 256 is a multiple of 32, so every symbol is equally likely
		}
		tok := "<" + string(entity) + "_" + string(id[:]) + ">"
		if !taken(tok) {
			return tok, nil
		}
	}
	return "", errTokenCollision
}

// Restore returns text with every token issued by this session replaced by the original value. Anything
// else — unknown, modified or forged tokens, tokens from other sessions, reserved token-like text — is
// left exactly as it is.
func (s *Session) Restore(text string) string {
	if strings.IndexByte(text, '<') < 0 {
		return text
	}
	s.mu.RLock()
	out, _ := restoreAppend(s.values, make([]byte, 0, len(text)), text, true)
	s.mu.RUnlock()
	return string(out)
}

// String describes the session without revealing any value or token, so that a session that ends up in a
// log or an error message does not leak what it holds.
func (s *Session) String() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fmt.Sprintf("redactbr.Session{values: %d, reserved: %d}", len(s.values), len(s.reserved))
}

// GoString is like String, so that %#v does not print the session's contents either.
func (s *Session) GoString() string {
	return s.String()
}

// normalize returns the canonical form of a detected value: CPF and CNPJ without punctuation and with
// letters in uppercase; email with the ASCII letters of the domain in lowercase (the local part is
// case-sensitive). Unicode folding would merge different addresses, since a token restores to one value: both "İ"
// and "I" lowercase to "i".
func normalize(e Entity, v string) string {
	if e == Email {
		b := []byte(v)
		for i := strings.LastIndexByte(v, '@') + 1; i < len(b); i++ {
			b[i] = lowerASCII(b[i])
		}
		return string(b)
	}
	b := make([]byte, 0, len(v))
	for i := range len(v) {
		if c := v[i]; isASCIIAlnum(c) {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b = append(b, c)
		}
	}
	return string(b)
}
