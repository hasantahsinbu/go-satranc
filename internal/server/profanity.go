package server

import (
	"regexp"
	"strings"
	"unicode"
)

// V40-26/27: deterministic profanity normalization and policy engine. Input
// is Turkish-folded, confusable characters are mapped, separator insertions
// are collapsed, and Leetspeak is normalized before matching. No raw word
// list is logged and no external service is contacted.
var (
	profanitySeparators = regexp.MustCompile(`[\s._*~^,;:+\-\/\\|]+`)
	profanityWordRE     = regexp.MustCompile(`[^\pL0-9]+`)
)

var profanityConfusables = map[rune]rune{
	'0': 'o', '1': 'i', '3': 'e', '4': 'a', '5': 's', '7': 't', '8': 'b',
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'х': 'x', 'у': 'y',
}

// NormalizeChatText produces the canonical comparison form of a chat message.
func NormalizeChatText(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == 'ı' || r == 'i':
			b.WriteRune('i')
		case r == 'ş':
			b.WriteRune('s')
		case r == 'ğ':
			b.WriteRune('g')
		case r == 'ü' || r == 'u':
			b.WriteRune('u')
		case r == 'ö' || r == 'o':
			b.WriteRune('o')
		case r == 'ç' || r == 'c':
			b.WriteRune('c')
		default:
			if mapped, ok := profanityConfusables[r]; ok {
				b.WriteRune(mapped)
			} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			} else {
				b.WriteRune(' ')
			}
		}
	}
	tokens := profanityWordRE.Split(b.String(), -1)
	out := []string{}
	for _, token := range tokens {
		if token != "" {
			out = append(out, token)
		}
	}
	return strings.Join(out, " ")
}

type ProfanityPolicy struct {
	Terms     []string `json:"terms"`
	Threshold string   `json:"threshold"` // block | mask | allow
	MaxLength int      `json:"maxLength"`
	QuickOnly bool     `json:"quickOnly"`
}

func DefaultProfanityPolicy() ProfanityPolicy {
	return ProfanityPolicy{
		Terms:     []string{"sik", "siktir", "amk", "orospu", "piç", "kız çocuğu"},
		Threshold: "mask", MaxLength: 500,
	}
}

type ProfanityVerdict struct {
	Action     string `json:"action"` // allow | mask | block
	Text       string `json:"text"`
	Matched    bool   `json:"matched"`
	Normalized string `json:"normalized,omitempty"`
}

// ClassifyChatText applies the policy to a normalized message. Masked text
// replaces only the matched token; surrounding text is preserved.
func ClassifyChatText(text string, policy ProfanityPolicy) ProfanityVerdict {
	normalized := NormalizeChatText(text)
	if len([]rune(text)) > policy.MaxLength {
		return ProfanityVerdict{Action: "block", Normalized: normalized}
	}
	words := strings.Fields(normalized)
	matched := false
	joined := strings.Join(words, "")
	for _, term := range policy.Terms {
		needle := NormalizeChatText(term)
		needleWords := strings.Fields(needle)
		if len(needleWords) > 1 {
			needle = strings.Join(needleWords, "")
		}
		if needle == "" {
			continue
		}
		for _, word := range words {
			if word == needle || (len(needle) >= 4 && strings.Contains(word, needle)) {
				matched = true
			}
		}
		// Separator insertions ("s.i.k") vanish after normalization: compare
		// the concatenation of all tokens as well.
		if len(needle) >= 3 && strings.Contains(joined, needle) {
			matched = true
		}
	}
	if !matched {
		return ProfanityVerdict{Action: "allow", Text: text, Normalized: normalized}
	}
	switch policy.Threshold {
	case "block":
		return ProfanityVerdict{Action: "block", Matched: true, Normalized: normalized}
	case "mask":
		masked := text
		for _, term := range policy.Terms {
			needle := NormalizeChatText(term)
			re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(term))
			masked = re.ReplaceAllString(masked, strings.Repeat("*", len([]rune(term))))
			if needle != term {
				masked = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(needle)).ReplaceAllString(masked, strings.Repeat("*", len([]rune(needle))))
			}
		}
		return ProfanityVerdict{Action: "mask", Text: masked, Matched: true, Normalized: normalized}
	default:
		return ProfanityVerdict{Action: "allow", Text: text, Matched: true, Normalized: normalized}
	}
}

var _ = profanitySeparators

// ApplyChatPolicy is the single entry point used by RoomManager.Chat.
func ApplyChatPolicy(text string, policy ProfanityPolicy) ProfanityVerdict {
	if strings.TrimSpace(text) == "" {
		return ProfanityVerdict{Action: "block"}
	}
	return ClassifyChatText(text, policy)
}
