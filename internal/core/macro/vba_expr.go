package macro

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var vbaToken = regexp.MustCompile(`^(?:"(?:[^"]|"")*"|\d+(?:\.\d*)?(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?|[\pL_][\pL\pN_]*|<>|<=|>=|[.(),+*/\\^&=<>-])`)
var vbaName = regexp.MustCompile(`^[\pL_][\pL\pN_]*$`)

type vbaExpression struct {
	tokens     []string
	pos, depth int
	names      map[string]string
	with       string
}

type vbaOperator struct {
	precedence int
	js         string
}

var vbaOperators = map[string]vbaOperator{
	"or": {1, "||"}, "xor": {1, "xor"}, "and": {2, "&&"},
	"=": {3, "=="}, "<>": {3, "!="}, "<": {3, "<"}, "<=": {3, "<="}, ">": {3, ">"}, ">=": {3, ">="},
	"&": {4, "&"}, "+": {5, "+"}, "-": {5, "-"}, "*": {6, "*"}, "/": {6, "/"}, "\\": {6, "\\"}, "mod": {6, "%"},
	"^": {8, "**"},
}

var vbaProperties = map[string]string{
	"application": "Application", "activedocument": "ActiveDocument", "activepresentation": "ActivePresentation",
	"workbook": "Workbook", "activeworkbook": "ActiveWorkbook", "activesheet": "ActiveSheet",
	"worksheets": "Worksheets", "cells": "Cells", "range": "Range", "count": "Count", "item": "Item",
	"name": "Name", "formula": "Formula", "value": "Value", "text": "Text", "content": "Content",
	"paragraphs": "Paragraphs", "slides": "Slides", "shapes": "Shapes", "textframe": "TextFrame", "textrange": "TextRange",
	"number": "number", "description": "description",
}

var vbaGlobals = map[string]string{
	"application": "Application", "activedocument": "ActiveDocument", "activepresentation": "ActivePresentation",
	"workbook": "Workbook", "activeworkbook": "ActiveWorkbook", "activesheet": "ActiveSheet",
	"worksheets": "Worksheets", "cells": "Cells", "range": "Range", "msgbox": "MsgBox",
	"true": "true", "false": "false", "empty": "0", "nothing": "null", "null": "null", "err": "$errObj",
	"vbok": "1", "vbokonly": "0", "vbcrlf": `"\r\n"`, "vblf": `"\n"`, "vbtab": `"\t"`,
	"cstr": "String", "cdbl": "Number", "clng": "$integer", "cint": "$integer", "len": "$len", "abs": "Math.abs",
}
var errVBAExpression = errors.New("unsupported VBA expression")

func vbaJSName(name string) string {
	return "$v_" + hex.EncodeToString([]byte(strings.ToLower(name)))
}

func vbaQuote(s string) string {
	quoted, _ := json.Marshal(s)
	return string(quoted)
}

func newVBAExpression(text string, names map[string]string, with string) (*vbaExpression, error) {
	p := &vbaExpression{names: names, with: with}
	for text = strings.TrimSpace(text); text != ""; text = strings.TrimSpace(text) {
		tok := vbaToken.FindString(text)
		if tok == "" || len(p.tokens) >= 512 {
			return nil, errVBAExpression
		}
		p.tokens = append(p.tokens, tok)
		text = text[len(tok):]
	}
	return p, nil
}

func (p *vbaExpression) peek() string {
	if p.pos >= len(p.tokens) {
		return ""
	}
	return strings.ToLower(p.tokens[p.pos])
}

func (p *vbaExpression) take(tok string) bool {
	if p.peek() != tok || tok == "" {
		return false
	}
	p.pos++
	return true
}

func (p *vbaExpression) expression(minPrecedence int) (string, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 64 {
		return "", errVBAExpression
	}
	var left string
	var err error
	switch {
	case p.take("not"):
		left, err = p.expression(3)
		left = "(!(" + left + "))"
	case p.take("-"):
		left, err = p.expression(7)
		left = "(-(" + left + "))"
	case p.take("+"):
		left, err = p.expression(7)
		left = "(+(" + left + "))"
	default:
		left, _, _, err = p.term()
	}
	if err != nil {
		return "", err
	}
	for {
		op, ok := vbaOperators[p.peek()]
		if !ok || op.precedence < minPrecedence {
			return left, nil
		}
		p.pos++
		next := op.precedence + 1
		if op.js == "**" {
			next = op.precedence
		}
		right, err := p.expression(next)
		if err != nil {
			return "", err
		}
		switch op.js {
		case "&":
			left = "(String(" + left + ")+String(" + right + "))"
		case "\\":
			left = "Math.trunc(" + left + "/" + right + ")"
		case "xor":
			left = "(Boolean(" + left + ")!==Boolean(" + right + "))"
		case "/":
			left = "$divide(" + left + "," + right + ")"
		default:
			left = "(" + left + op.js + right + ")"
		}
	}
}

// term returns an expression and marks both assignable values and calls.
func (p *vbaExpression) term() (out string, assignable, call bool, err error) {
	if p.pos >= len(p.tokens) {
		return "", false, false, errVBAExpression
	}
	raw := p.tokens[p.pos]
	name := p.peek()
	switch {
	case p.take("("):
		out, err = p.expression(1)
		if err != nil || !p.take(")") {
			return "", false, false, errVBAExpression
		}
		out = "(" + out + ")"
	case name == ".":
		if p.with == "" {
			return "", false, false, errVBAExpression
		}
		out = p.with
	case strings.HasPrefix(raw, `"`):
		out = vbaQuote(strings.ReplaceAll(raw[1:len(raw)-1], `""`, `"`))
		p.pos++
	case vbaName.MatchString(name):
		out, assignable = p.names[name]
		if out == "" {
			out = vbaGlobals[name]
		}
		if out == "" {
			return "", false, false, errVBAExpression
		}
		p.pos++
	default:
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return "", false, false, errVBAExpression
		}
		out = strconv.FormatFloat(value, 'g', -1, 64)
		p.pos++
	}
	for {
		switch {
		case p.take("."):
			property, ok := vbaProperties[p.peek()]
			if !ok {
				return "", false, false, errVBAExpression
			}
			p.pos++
			out += "." + property
			assignable, call = true, false
		case p.take("("):
			args, err := p.arguments(")")
			if err != nil || !p.take(")") {
				return "", false, false, errVBAExpression
			}
			out += "(" + strings.Join(args, ",") + ")"
			assignable, call = false, true
		default:
			return out, assignable, call, nil
		}
	}
}

func (p *vbaExpression) arguments(end string) ([]string, error) {
	var args []string
	if p.peek() == end {
		return args, nil
	}
	for {
		arg, err := p.expression(1)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if !p.take(",") {
			return args, nil
		}
	}
}
