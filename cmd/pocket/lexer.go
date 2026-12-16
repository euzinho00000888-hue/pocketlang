package main

import (
	"fmt"
	"strings"
	"unicode"
)

type kind int

const (
	tEOF kind = iota
	tNL
	tWord
	tStr
	tNum
	tSym
)

type token struct {
	k         kind
	text      string // texto original
	key       string // minúsculo e sem acento (pra palavras-chave)
	line, col int
}

type compileError struct {
	line, col int
	msg       string
}

func (e compileError) Error() string {
	if e.line == 0 {
		return e.msg
	}
	return fmt.Sprintf("linha %d, coluna %d: %s", e.line, e.col, e.msg)
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "ê", "e", "è", "e", "ë", "e",
	"í", "i", "î", "i", "ì", "i", "ï", "i",
	"ó", "o", "ô", "o", "õ", "o", "ò", "o", "ö", "o",
	"ú", "u", "û", "u", "ù", "u", "ü", "u", "ç", "c",
	"\u0300", "", "\u0301", "", "\u0302", "", "\u0303", "", "\u0308", "", "\u0327", "",
)

func norm(s string) string { return accents.Replace(strings.ToLower(s)) }

func lex(src string) ([]token, error) {
	r := []rune(strings.TrimPrefix(src, "\ufeff"))
	var out []token
	line, col, i := 1, 1, 0
	adv := func() {
		if r[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
		i++
	}
	for i < len(r) {
		c := r[i]
		l, co := line, col
		switch {
		case c == '\n' || c == ';':
			out = append(out, token{k: tNL, line: l, col: co})
			adv()
		case unicode.IsSpace(c):
			adv()
		case c == '#' || (c == '/' && i+1 < len(r) && r[i+1] == '/'):
			for i < len(r) && r[i] != '\n' {
				adv()
			}
		case c == '"':
			adv()
			var b strings.Builder
			for {
				if i >= len(r) || r[i] == '\n' {
					return nil, compileError{l, co, `texto sem fechar: faltou um "`}
				}
				if r[i] == '"' {
					adv()
					break
				}
				if r[i] == '\\' && i+1 < len(r) {
					adv()
					switch r[i] {
					case 'n':
						b.WriteRune('\n')
					case 't':
						b.WriteRune('\t')
					default:
						b.WriteRune(r[i])
					}
					adv()
					continue
				}
				b.WriteRune(r[i])
				adv()
			}
			out = append(out, token{tStr, b.String(), "", l, co})
		case c >= '0' && c <= '9':
			s := i
			for i < len(r) && (r[i] >= '0' && r[i] <= '9' || r[i] == '.') {
				adv()
			}
			out = append(out, token{tNum, string(r[s:i]), "", l, co})
		case unicode.IsLetter(c) || c == '_':
			s := i
			for i < len(r) && (unicode.IsLetter(r[i]) || unicode.IsDigit(r[i]) || r[i] == '_' || unicode.Is(unicode.Mn, r[i])) {
				adv()
			}
			w := string(r[s:i])
			out = append(out, token{tWord, w, norm(w), l, co})
		default:
			if i+1 < len(r) {
				two := string(r[i : i+2])
				switch two {
				case "==", "!=", "<=", ">=", "+=", "-=":
					adv()
					adv()
					out = append(out, token{tSym, two, two, l, co})
					continue
				}
			}
			if !strings.ContainsRune("{}(),+-*/%^&=<>", c) {
				return nil, compileError{l, co, fmt.Sprintf("caractere inesperado %q", c)}
			}
			out = append(out, token{tSym, string(c), string(c), l, co})
			adv()
		}
	}
	out = append(out, token{k: tNL, line: line, col: col}, token{k: tEOF, line: line, col: col})
	return out, nil
}
