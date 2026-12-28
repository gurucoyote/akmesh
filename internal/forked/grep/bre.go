// Local addition, no upstream source: pattern translation layer for akmesh's grep.

package grep

// Go's regexp speaks a dialect of its own, so both pattern languages of GNU
// grep are rewritten before they are compiled.
//
// Without -E, grep reads the pattern as a Basic Regular Expression: +, ?, |,
// ( ) and { } are ordinary characters there, and their special meaning is
// written with a backslash; a leading *, a ^ inside and a $ before the end are
// ordinary too. The measurement that made this necessary is in
// docs/abweichungen-gnu.md (acmesh-4gi): "grep 'a+b'" matched "aab" here and
// nothing in GNU.
//
// In both languages a backslash inside a bracket expression is an ordinary
// character, and \w and the [:classes:] know letters beyond ASCII.

import "strings"

// word is what \w and -w take for a word character, as the inside of a bracket
// expression.
const word = `\pL\pN_`

// unicodeClass names the classes that are ASCII only in Go.
var unicodeClass = strings.NewReplacer(
	"[:alpha:]", `\pL`, "[:alnum:]", `\pL\pN`, "[:lower:]", `\p{Ll}`, "[:upper:]", `\p{Lu}`)

// toERE rewrites a BRE pattern into the spelling Go's regexp understands.
func toERE(pattern string) string { return translate(pattern, false) }

func translate(pattern string, extended bool) string {
	var b strings.Builder
	b.Grow(len(pattern) + 8)
	// interval writes "{", and the 0 that Go wants in {,n}.
	interval := func(rest string) {
		b.WriteByte('{')
		if strings.HasPrefix(rest, ",") {
			b.WriteByte('0')
		}
	}
	// atStartOfBranch says the next * or ^ stands at the start of an
	// expression, where a BRE takes * literally and ^ as the anchor.
	atStartOfBranch := true
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		start := atStartOfBranch
		atStartOfBranch = false
		rest := pattern[i+1:]
		switch {
		case c == '[':
			end := bracketEnd(pattern, i)
			if end < 0 {
				// Unterminated: Go's compiler names the mistake.
				b.WriteString(pattern[i:])
				return b.String()
			}
			b.WriteString(unicodeClass.Replace(strings.ReplaceAll(pattern[i:end+1], `\`, `\\`)))
			i = end
		case c == '\\' && rest != "":
			n := rest[0]
			i++
			switch n {
			case '(', ')', '|', '+', '?', '{', '}':
				if extended {
					b.WriteByte('\\')
					b.WriteByte(n)
					break
				}
				// GNU BRE extension: these grow their ERE meaning
				if n == '{' {
					interval(pattern[i+1:])
				} else {
					b.WriteByte(n)
				}
				atStartOfBranch = n == '(' || n == '|'
			case '<', '>':
				// GNU word boundaries; Go knows \b
				b.WriteString(`\b`)
			case '`':
				b.WriteString(`\A`)
			case '\'':
				b.WriteString(`\z`)
			case 'w':
				b.WriteString(`[` + word + `]`)
			case 'W':
				b.WriteString(`[^` + word + `]`)
			default:
				b.WriteByte('\\')
				b.WriteByte(n)
			}
		case extended && c == '{':
			interval(rest)
		case extended:
			b.WriteByte(c)
		case strings.IndexByte("()|+?{}", c) >= 0, c == '*' && start:
			// ordinary in BRE, metacharacter in Go: escape it
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '^':
			if !start {
				b.WriteByte('\\')
			}
			b.WriteByte(c)
			atStartOfBranch = start
		case c == '$' && rest != "" && !strings.HasPrefix(rest, `\)`) && !strings.HasPrefix(rest, `\|`):
			b.WriteString(`\$`)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// bracketEnd returns the index of the "]" that closes the bracket expression
// starting at pat[i], or -1. A "]" right after "[" or "[^" and one inside
// [:class:] are members.
func bracketEnd(pat string, i int) int {
	j := i + 1
	if j < len(pat) && pat[j] == '^' {
		j++
	}
	if j < len(pat) && pat[j] == ']' {
		j++
	}
	for ; j < len(pat); j++ {
		if pat[j] == ']' {
			return j
		}
		if pat[j] == '[' && j+1 < len(pat) && strings.IndexByte(":.=", pat[j+1]) >= 0 {
			if k := strings.Index(pat[j+2:], pat[j+1:j+2]+"]"); k >= 0 {
				j += k + 3
			}
		}
	}
	return -1
}
