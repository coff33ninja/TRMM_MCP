package jsonc

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type property struct {
	key   string
	value node
}
type node struct {
	kind       byte
	start, end int
	properties []property
}
type parser struct {
	data []byte
	pos  int
	err  error
}

func Parse(data []byte) (node, error) {
	p := parser{data: data}
	if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
		p.pos = 3
	}
	p.skip()
	if p.err != nil {
		return node{}, p.err
	}
	n, err := p.value()
	if err != nil {
		return node{}, err
	}
	p.skip()
	if p.err != nil {
		return node{}, p.err
	}
	if p.pos != len(data) {
		return node{}, fmt.Errorf("unexpected trailing JSONC content at byte %d", p.pos)
	}
	return n, nil
}
func (p *parser) skip() {
	for p.pos < len(p.data) {
		switch p.data[p.pos] {
		case ' ', '\t', '\r', '\n':
			p.pos++
		case '/':
			if p.pos+1 >= len(p.data) {
				return
			}
			if p.data[p.pos+1] == '/' {
				p.pos += 2
				for p.pos < len(p.data) && p.data[p.pos] != '\n' {
					p.pos++
				}
			} else if p.data[p.pos+1] == '*' {
				p.pos += 2
				for p.pos+1 < len(p.data) && !(p.data[p.pos] == '*' && p.data[p.pos+1] == '/') {
					p.pos++
				}
				if p.pos+1 < len(p.data) {
					p.pos += 2
				} else {
					p.err = fmt.Errorf("unterminated block comment")
					p.pos = len(p.data)
				}
			} else {
				return
			}
		default:
			return
		}
	}
}
func (p *parser) stringToken() (string, error) {
	start := p.pos
	p.pos++
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if c == '\\' {
			p.pos += 2
			continue
		}
		if c == '"' {
			p.pos++
			var s string
			if err := json.Unmarshal(p.data[start:p.pos], &s); err != nil {
				return "", err
			}
			return s, nil
		}
		if c < 0x20 {
			return "", fmt.Errorf("control character in string at byte %d", p.pos)
		}
		p.pos++
	}
	return "", fmt.Errorf("unterminated string at byte %d", start)
}
func (p *parser) value() (node, error) {
	p.skip()
	if p.pos >= len(p.data) {
		return node{}, fmt.Errorf("unexpected end of JSONC")
	}
	start := p.pos
	switch p.data[p.pos] {
	case '{':
		p.pos++
		n := node{kind: '{', start: start}
		seen := map[string]bool{}
		p.skip()
		if p.pos < len(p.data) && p.data[p.pos] == '}' {
			p.pos++
			n.end = p.pos
			return n, nil
		}
		for {
			p.skip()
			if p.pos >= len(p.data) || p.data[p.pos] != '"' {
				return node{}, fmt.Errorf("expected quoted key at byte %d", p.pos)
			}
			key, err := p.stringToken()
			if err != nil {
				return node{}, err
			}
			if seen[key] {
				return node{}, fmt.Errorf("duplicate JSONC key %q", key)
			}
			seen[key] = true
			p.skip()
			if p.pos >= len(p.data) || p.data[p.pos] != ':' {
				return node{}, fmt.Errorf("expected ':' after %q", key)
			}
			p.pos++
			v, err := p.value()
			if err != nil {
				return node{}, err
			}
			n.properties = append(n.properties, property{key, v})
			p.skip()
			if p.pos >= len(p.data) {
				return node{}, fmt.Errorf("unterminated object")
			}
			if p.data[p.pos] == '}' {
				p.pos++
				n.end = p.pos
				return n, nil
			}
			if p.data[p.pos] != ',' {
				return node{}, fmt.Errorf("expected ',' or '}' at byte %d", p.pos)
			}
			p.pos++
			p.skip()
			if p.pos < len(p.data) && p.data[p.pos] == '}' {
				p.pos++
				n.end = p.pos
				return n, nil
			}
		}
	case '[':
		p.pos++
		n := node{kind: '[', start: start}
		p.skip()
		if p.pos < len(p.data) && p.data[p.pos] == ']' {
			p.pos++
			n.end = p.pos
			return n, nil
		}
		for {
			if _, err := p.value(); err != nil {
				return node{}, err
			}
			p.skip()
			if p.pos >= len(p.data) {
				return node{}, fmt.Errorf("unterminated array")
			}
			if p.data[p.pos] == ']' {
				p.pos++
				n.end = p.pos
				return n, nil
			}
			if p.data[p.pos] != ',' {
				return node{}, fmt.Errorf("expected ',' or ']' at byte %d", p.pos)
			}
			p.pos++
			p.skip()
			if p.pos < len(p.data) && p.data[p.pos] == ']' {
				p.pos++
				n.end = p.pos
				return n, nil
			}
		}
	case '"':
		if _, err := p.stringToken(); err != nil {
			return node{}, err
		}
		return node{kind: 's', start: start, end: p.pos}, nil
	default:
		for p.pos < len(p.data) && !bytes.ContainsRune([]byte(" \t\r\n,]}"), rune(p.data[p.pos])) {
			if p.data[p.pos] == '/' && p.pos+1 < len(p.data) && (p.data[p.pos+1] == '/' || p.data[p.pos+1] == '*') {
				break
			}
			p.pos++
		}
		if p.pos == start || !json.Valid(p.data[start:p.pos]) {
			return node{}, fmt.Errorf("invalid JSON value at byte %d", start)
		}
		return node{kind: 'p', start: start, end: p.pos}, nil
	}
}
func ToJSON(data []byte) ([]byte, error) {
	if _, err := Parse(data); err != nil {
		return nil, err
	}
	out := append([]byte(nil), data...)
	if bytes.HasPrefix(out, []byte{0xef, 0xbb, 0xbf}) {
		out[0], out[1], out[2] = ' ', ' ', ' '
	}
	inString, escaped := false, false
	for i := 0; i < len(out); i++ {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if out[i] == '\\' {
				escaped = true
				continue
			}
			if out[i] == '"' {
				inString = false
			}
			continue
		}
		if out[i] == '"' {
			inString = true
			continue
		}
		if out[i] == '/' && i+1 < len(out) && out[i+1] == '/' {
			for i < len(out) && out[i] != '\n' {
				out[i] = ' '
				i++
			}
			continue
		}
		if out[i] == '/' && i+1 < len(out) && out[i+1] == '*' {
			out[i], out[i+1] = ' ', ' '
			i += 2
			for i+1 < len(out) && !(out[i] == '*' && out[i+1] == '/') {
				if out[i] != '\n' && out[i] != '\r' {
					out[i] = ' '
				}
				i++
			}
			if i+1 < len(out) {
				out[i], out[i+1] = ' ', ' '
				i++
			}
			continue
		}
		if out[i] == ',' {
			j := i + 1
			for j < len(out) {
				if bytes.ContainsRune([]byte(" \t\r\n"), rune(out[j])) {
					j++
					continue
				}
				if out[j] == '/' && j+1 < len(out) && out[j+1] == '/' {
					j += 2
					for j < len(out) && out[j] != '\n' {
						j++
					}
					continue
				}
				if out[j] == '/' && j+1 < len(out) && out[j+1] == '*' {
					j += 2
					for j+1 < len(out) && !(out[j] == '*' && out[j+1] == '/') {
						j++
					}
					if j+1 < len(out) {
						j += 2
					}
					continue
				}
				break
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				out[i] = ' '
			}
		}
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("JSONC could not be normalized safely")
	}
	return out, nil
}
func Decode(data []byte, dst any) error {
	clean, err := ToJSON(data)
	if err != nil {
		return err
	}
	return json.Unmarshal(clean, dst)
}
func find(n node, key string) (node, bool) {
	for _, p := range n.properties {
		if p.key == key {
			return p.value, true
		}
	}
	return node{}, false
}
func Member(data []byte, path []string, key string) ([]byte, bool, error) {
	root, err := Parse(data)
	if err != nil {
		return nil, false, err
	}
	cur := root
	for _, part := range path {
		next, ok := find(cur, part)
		if !ok {
			return nil, false, nil
		}
		cur = next
		if cur.kind != '{' {
			return nil, false, fmt.Errorf("%q is not an object", part)
		}
	}
	v, ok := find(cur, key)
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), data[v.start:v.end]...), true, nil
}
func SetMember(data []byte, path []string, key string, value []byte) ([]byte, bool, error) {
	if len(data) == 0 {
		data = []byte("{}")
	}
	root, err := Parse(data)
	if err != nil {
		return nil, false, err
	}
	if root.kind != '{' {
		return nil, false, fmt.Errorf("JSONC root must be an object")
	}
	return setAt(data, root, path, key, value)
}
func setAt(data []byte, cur node, path []string, key string, value []byte) ([]byte, bool, error) {
	if cur.kind != '{' {
		return nil, false, fmt.Errorf("target path is not an object")
	}
	if len(path) == 0 {
		if _, ok := find(cur, key); ok {
			return nil, false, fmt.Errorf("JSONC key %q already exists", key)
		}
		return insert(cur, data, key, value), true, nil
	}
	child, ok := find(cur, path[0])
	if ok {
		if child.kind != '{' {
			return nil, false, fmt.Errorf("path component %q is not an object", path[0])
		}
		return setAt(data, child, path[1:], key, value)
	}
	// Build the missing subtree from the leaf upward, including the requested member.
	leaf := map[string]json.RawMessage{key: value}
	nested, _ := json.Marshal(leaf)
	for i := len(path) - 1; i >= 1; i-- {
		obj := map[string]json.RawMessage{path[i]: nested}
		nested, _ = json.Marshal(obj)
	}
	return insert(cur, data, path[0], nested), true, nil
}
func insert(n node, data []byte, key string, value []byte) []byte {
	newline := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		newline = "\r\n"
	}
	line := bytes.LastIndex(data[:n.start], []byte("\n")) + 1
	indentPrefix := string(data[line:n.start])
	parent := ""
	for _, r := range indentPrefix {
		if r != ' ' && r != '\t' {
			break
		}
		parent += string(r)
	}
	unit := "  "
	child := parent + unit
	comma := ""
	if len(n.properties) > 0 {
		comma = ","
	}
	k, _ := json.Marshal(key)
	prefix := newline + child + string(k) + ": " + string(value) + comma
	out := make([]byte, 0, len(data)+len(prefix))
	out = append(out, data[:n.start+1]...)
	out = append(out, prefix...)
	out = append(out, data[n.start+1:]...)
	return out
}
