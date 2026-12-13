package main

import (
	"errors"
	"strings"
)

// vdfNode is either a string value or a nested map[string]vdfNode.
// Valve's KeyValues text format is just quoted keys/values and { } blocks.
type vdfNode struct {
	Value    string
	Children map[string]vdfNode
}

func (n vdfNode) isBlock() bool { return n.Children != nil }

// parseVDF parses Valve KeyValues text (libraryfolders.vdf, appmanifest_*.acf)
// into a root block. Keys are matched case-sensitively as written.
func parseVDF(src string) (map[string]vdfNode, error) {
	p := &vdfParser{s: src}
	root, err := p.parseBlock(true)
	if err != nil {
		return nil, err
	}
	return root, nil
}

type vdfParser struct {
	s   string
	pos int
}

// next returns the next token: a quoted/bare string (isStr) or a brace.
func (p *vdfParser) next() (tok string, isStr bool, ok bool) {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case c == '/' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '/':
			for p.pos < len(p.s) && p.s[p.pos] != '\n' {
				p.pos++
			}
		case c == '{' || c == '}':
			p.pos++
			return string(c), false, true
		case c == '"':
			p.pos++
			var b strings.Builder
			for p.pos < len(p.s) && p.s[p.pos] != '"' {
				if p.s[p.pos] == '\\' && p.pos+1 < len(p.s) {
					p.pos++
					switch p.s[p.pos] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default: // \\ , \" and anything else: keep the char
						b.WriteByte(p.s[p.pos])
					}
				} else {
					b.WriteByte(p.s[p.pos])
				}
				p.pos++
			}
			p.pos++ // closing quote
			return b.String(), true, true
		default: // bare token
			start := p.pos
			for p.pos < len(p.s) && !strings.ContainsRune(" \t\r\n{}\"", rune(p.s[p.pos])) {
				p.pos++
			}
			return p.s[start:p.pos], true, true
		}
	}
	return "", false, false
}

func (p *vdfParser) parseBlock(top bool) (map[string]vdfNode, error) {
	out := map[string]vdfNode{}
	for {
		tok, isStr, ok := p.next()
		if !ok {
			if top {
				return out, nil
			}
			return nil, errors.New("vdf: unexpected end of input")
		}
		if !isStr {
			if tok == "}" && !top {
				return out, nil
			}
			return nil, errors.New("vdf: unexpected " + tok)
		}
		key := tok
		val, valIsStr, ok := p.next()
		if !ok {
			return nil, errors.New("vdf: missing value for key " + key)
		}
		if !valIsStr && val == "{" {
			child, err := p.parseBlock(false)
			if err != nil {
				return nil, err
			}
			out[key] = vdfNode{Children: child}
		} else if valIsStr {
			out[key] = vdfNode{Value: val}
		} else {
			return nil, errors.New("vdf: unexpected " + val)
		}
	}
}
