package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type yamlLine struct {
	lineNum int
	indent  int
	text    string
}

// ParseYAML decodes a clean subset of YAML (mappings, sequences, scalars, inline
// arrays, comments, and quoted strings) into the target Go struct using JSON tags
// and strict unknown-field checking.
func ParseYAML(data []byte, dst any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return fmt.Errorf("empty configuration")
	}
	// Accept JSON directly as valid YAML 1.2.
	if trimmed[0] == '{' {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		return dec.Decode(dst)
	}

	lines, err := lexYAMLLines(string(data))
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("configuration contains no entries")
	}

	p := &yamlParser{lines: lines}
	val, err := p.parseNode(lines[0].indent)
	if err != nil {
		return err
	}
	if p.pos < len(p.lines) {
		return fmt.Errorf("yaml line %d: unexpected trailing content %q", p.lines[p.pos].lineNum, p.lines[p.pos].text)
	}

	raw, err := json.Marshal(val)
	if err != nil {
		return fmt.Errorf("marshal parsed yaml: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode config: %w", err)
	}
	return nil
}

func lexYAMLLines(src string) ([]yamlLine, error) {
	rawLines := strings.Split(src, "\n")
	out := make([]yamlLine, 0, len(rawLines))
	for i, raw := range rawLines {
		raw = strings.TrimRight(raw, "\r")
		cleaned := stripYAMLComment(raw)
		if strings.TrimSpace(cleaned) == "" {
			continue
		}
		if strings.TrimSpace(cleaned) == "---" || strings.TrimSpace(cleaned) == "..." {
			continue
		}
		indent := 0
		for _, ch := range cleaned {
			if ch == ' ' {
				indent++
			} else if ch == '\t' {
				return nil, fmt.Errorf("yaml line %d: tabs are not allowed for indentation", i+1)
			} else {
				break
			}
		}
		out = append(out, yamlLine{
			lineNum: i + 1,
			indent:  indent,
			text:    strings.TrimSpace(cleaned),
		})
	}
	return out, nil
}

func stripYAMLComment(line string) string {
	var inSingle, inDouble, escaped bool
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && c == '\\' {
			escaped = true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if c == '#' && !inSingle && !inDouble {
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return line[:i]
			}
		}
	}
	return line
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

func (p *yamlParser) parseNode(minIndent int) (any, error) {
	if p.pos >= len(p.lines) {
		return nil, nil
	}
	cur := p.lines[p.pos]
	if cur.indent < minIndent {
		return nil, nil
	}
	if isSequenceItem(cur.text) {
		return p.parseSequence(cur.indent)
	}
	return p.parseMapping(cur.indent)
}

func isSequenceItem(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

func (p *yamlParser) parseSequence(seqIndent int) ([]any, error) {
	var items []any
	for p.pos < len(p.lines) {
		cur := p.lines[p.pos]
		if cur.indent < seqIndent {
			break
		}
		if cur.indent > seqIndent {
			return nil, fmt.Errorf("yaml line %d: unexpected indentation %d (expected %d)", cur.lineNum, cur.indent, seqIndent)
		}
		if !isSequenceItem(cur.text) {
			break
		}
		rest := ""
		if len(cur.text) > 1 {
			rest = strings.TrimSpace(cur.text[1:])
		}
		p.pos++

		if rest == "" {
			if p.pos < len(p.lines) && p.lines[p.pos].indent > seqIndent {
				val, err := p.parseNode(p.lines[p.pos].indent)
				if err != nil {
					return nil, err
				}
				items = append(items, val)
			} else {
				items = append(items, nil)
			}
			continue
		}

		// Inline mapping entry on the same line as `-`, e.g. `- id: workstation-mac`
		if key, valText, ok := splitKeyValue(rest); ok {
			obj := make(map[string]any)
			itemIndent := seqIndent + 2
			if err := p.assignMappingValue(obj, key, valText, itemIndent, cur.lineNum); err != nil {
				return nil, err
			}
			for p.pos < len(p.lines) && p.lines[p.pos].indent > seqIndent {
				sub := p.lines[p.pos]
				if sub.indent < itemIndent {
					break
				}
				if sub.indent != itemIndent {
					return nil, fmt.Errorf("yaml line %d: misaligned mapping key inside sequence item", sub.lineNum)
				}
				if isSequenceItem(sub.text) {
					return nil, fmt.Errorf("yaml line %d: unexpected sequence item inside mapping", sub.lineNum)
				}
				k, vt, ok := splitKeyValue(sub.text)
				if !ok {
					return nil, fmt.Errorf("yaml line %d: expected key: value, got %q", sub.lineNum, sub.text)
				}
				p.pos++
				if err := p.assignMappingValue(obj, k, vt, itemIndent, sub.lineNum); err != nil {
					return nil, err
				}
			}
			items = append(items, obj)
			continue
		}

		scalar, err := parseYAMLScalar(rest)
		if err != nil {
			return nil, fmt.Errorf("yaml line %d: %w", cur.lineNum, err)
		}
		items = append(items, scalar)
	}
	return items, nil
}

func (p *yamlParser) parseMapping(mapIndent int) (map[string]any, error) {
	obj := make(map[string]any)
	for p.pos < len(p.lines) {
		cur := p.lines[p.pos]
		if cur.indent < mapIndent {
			break
		}
		if cur.indent > mapIndent {
			return nil, fmt.Errorf("yaml line %d: unexpected indentation %d (expected %d)", cur.lineNum, cur.indent, mapIndent)
		}
		if isSequenceItem(cur.text) {
			break
		}
		key, valText, ok := splitKeyValue(cur.text)
		if !ok {
			return nil, fmt.Errorf("yaml line %d: expected key: value, got %q", cur.lineNum, cur.text)
		}
		p.pos++
		if err := p.assignMappingValue(obj, key, valText, mapIndent, cur.lineNum); err != nil {
			return nil, err
		}
	}
	return obj, nil
}

func (p *yamlParser) assignMappingValue(obj map[string]any, key, valText string, parentIndent, lineNum int) error {
	if valText == "" {
		if p.pos < len(p.lines) && p.lines[p.pos].indent > parentIndent {
			child, err := p.parseNode(p.lines[p.pos].indent)
			if err != nil {
				return err
			}
			obj[key] = child
			return nil
		}
		obj[key] = nil
		return nil
	}
	val, err := parseYAMLScalar(valText)
	if err != nil {
		return fmt.Errorf("yaml line %d: %w", lineNum, err)
	}
	obj[key] = val
	return nil
}

func splitKeyValue(text string) (key, val string, ok bool) {
	var inSingle, inDouble, escaped bool
	for i := 0; i < len(text); i++ {
		c := text[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && c == '\\' {
			escaped = true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if c == ':' && !inSingle && !inDouble {
			if i+1 == len(text) || text[i+1] == ' ' || text[i+1] == '\t' {
				k := strings.TrimSpace(text[:i])
				v := strings.TrimSpace(text[i+1:])
				k = unquoteKey(k)
				if k == "" {
					return "", "", false
				}
				return k, v, true
			}
		}
	}
	return "", "", false
}

func unquoteKey(k string) string {
	if len(k) >= 2 && ((k[0] == '"' && k[len(k)-1] == '"') || (k[0] == '\'' && k[len(k)-1] == '\'')) {
		return k[1 : len(k)-1]
	}
	return k
}

func parseYAMLScalar(text string) (any, error) {
	text = strings.TrimSpace(text)
	if text == "" || text == "null" || text == "~" {
		return nil, nil
	}
	if text == "[]" {
		return []any{}, nil
	}
	if text == "{}" {
		return map[string]any{}, nil
	}
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		inner := strings.TrimSpace(text[1 : len(text)-1])
		if inner == "" {
			return []any{}, nil
		}
		parts := splitFlowItems(inner)
		arr := make([]any, 0, len(parts))
		for _, part := range parts {
			v, err := parseYAMLScalar(part)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		return arr, nil
	}
	if strings.HasPrefix(text, "\"") && strings.HasSuffix(text, "\"") && len(text) >= 2 {
		s, err := strconv.Unquote(text)
		if err != nil {
			return nil, fmt.Errorf("invalid double-quoted string %s: %w", text, err)
		}
		return s, nil
	}
	if strings.HasPrefix(text, "'") && strings.HasSuffix(text, "'") && len(text) >= 2 {
		inner := text[1 : len(text)-1]
		return strings.ReplaceAll(inner, "''", "'"), nil
	}
	switch strings.ToLower(text) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil {
		return n, nil
	}
	if f, err := strconv.ParseFloat(text, 64); err == nil {
		return f, nil
	}
	return text, nil
}

func splitFlowItems(s string) []string {
	var parts []string
	var cur strings.Builder
	var inSingle, inDouble, escaped bool
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if inDouble && c == '\\' {
			cur.WriteByte(c)
			escaped = true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteByte(c)
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteByte(c)
			continue
		}
		if c == ',' && !inSingle && !inDouble {
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if strings.TrimSpace(cur.String()) != "" {
		parts = append(parts, strings.TrimSpace(cur.String()))
	}
	return parts
}
