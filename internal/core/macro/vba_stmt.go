package macro

import (
	"strings"
)

func (v *vbaTranspiler) line(line VBALine) bool {
	key := strings.ToLower(line.Text)
	switch {
	case vbaLabel.MatchString(line.Text):
		name := strings.TrimSuffix(key, ":")
		if _, ok := v.labels[name]; ok {
			return false
		}
		v.labels[name] = len(v.instructions)
		return true
	case strings.HasPrefix(key, "if "):
		return v.ifStatement(line)
	case strings.HasPrefix(key, "elseif ") || key == "else":
		return v.ifBranch(line)
	case key == "end if":
		return v.closeBranch("if")
	case strings.HasPrefix(key, "for "):
		return v.beginFor(line)
	case key == "next" || strings.HasPrefix(key, "next "):
		return v.endFor(strings.TrimSpace(key[4:]))
	case key == "do" || strings.HasPrefix(key, "do "):
		return v.beginDo(line)
	case key == "loop" || strings.HasPrefix(key, "loop "):
		return v.endDo(strings.TrimSpace(line.Text[4:]))
	case strings.HasPrefix(key, "with "):
		target, ok := v.expr(line.Text[5:])
		if !ok {
			return false
		}
		local := v.temporary()
		v.emit(local + "=" + target)
		v.blocks = append(v.blocks, vbaBranch{kind: "with", line: line, variable: local, pending: -1})
		return true
	case key == "end with":
		return v.closeBranch("with")
	case strings.HasPrefix(key, "select case "):
		expr, ok := v.expr(line.Text[12:])
		if !ok {
			return false
		}
		local := v.temporary()
		v.emit(local + "=$getRange(" + expr + ")")
		v.blocks = append(v.blocks, vbaBranch{kind: "select", line: line, variable: local, pending: -1})
		return true
	case strings.HasPrefix(key, "case "):
		return v.selectCase(line.Text[5:])
	case key == "end select":
		return v.closeBranch("select")
	default:
		return v.simple(line)
	}
}

func (v *vbaTranspiler) ifStatement(line VBALine) bool {
	condition, body, ok := splitVBA(line.Text[3:], " then")
	if !ok {
		return false
	}
	expr, ok := v.expr(condition)
	if !ok {
		return false
	}
	pending := v.jump("if (!("+expr+")) $pc=", -1)
	if body == "" {
		v.blocks = append(v.blocks, vbaBranch{kind: "if", line: line, pending: pending})
		return true
	}
	then, otherwise, hasElse := splitVBA(body, " else ")
	if !v.inline(VBALine{line.Line, then}) {
		return false
	}
	if !hasElse {
		v.patch(pending, len(v.instructions))
		return true
	}
	end := v.jump("$pc=", -1)
	v.patch(pending, len(v.instructions))
	if !v.inline(VBALine{line.Line, otherwise}) {
		return false
	}
	v.patch(end, len(v.instructions))
	return true
}

func (v *vbaTranspiler) inline(line VBALine) bool {
	for {
		stmt, rest, ok := splitVBA(line.Text, ":")
		if !v.simple(VBALine{line.Line, stmt}) {
			return false
		}
		if !ok {
			return true
		}
		line.Text = rest
	}
}

func (v *vbaTranspiler) ifBranch(line VBALine) bool {
	branch := v.block("if")
	if branch == nil || branch.hasElse {
		return false
	}
	var condition string
	if !strings.EqualFold(line.Text, "else") {
		body, after, ok := splitVBA(line.Text[7:], " then")
		if !ok || after != "" {
			return false
		}
		condition, ok = v.expr(body)
		if !ok {
			return false
		}
	}
	branch.exit = append(branch.exit, v.jump("$pc=", -1))
	v.patch(branch.pending, len(v.instructions))
	branch.pending = -1
	if condition == "" {
		branch.hasElse = true
	} else {
		branch.pending = v.jump("if (!("+condition+")) $pc=", -1)
	}
	return true
}

func (v *vbaTranspiler) closeBranch(kind string) bool {
	branch := v.block(kind)
	if branch == nil {
		return false
	}
	v.patch(branch.pending, len(v.instructions))
	for _, idx := range branch.exit {
		v.patch(idx, len(v.instructions))
	}
	v.blocks = v.blocks[:len(v.blocks)-1]
	return true
}

func (v *vbaTranspiler) beginFor(line VBALine) bool {
	name, rest, ok := splitVBA(line.Text[4:], "=")
	if !ok || !vbaName.MatchString(name) {
		return false
	}
	varName := v.names[strings.ToLower(name)]
	if varName == "" {
		return false
	}
	from, bounds, ok := splitVBA(rest, " to ")
	if !ok {
		return false
	}
	to, step, hasStep := splitVBA(bounds, " step ")
	if !hasStep {
		step = "1"
	}
	start, okStart := v.expr(from)
	end, okEnd := v.expr(to)
	increment, okInc := v.expr(step)
	if !(okStart && okEnd && okInc) {
		return false
	}
	limit, delta := v.temporary(), v.temporary()
	v.emit(varName + "=Number(" + start + ");" + limit + "=Number(" + end + ");" + delta + "=Number(" + increment + ")")
	head := len(v.instructions)
	pending := v.jump("if (!("+delta+">=0?"+varName+"<="+limit+":"+varName+">="+limit+")) $pc=", -1)
	v.blocks = append(v.blocks, vbaBranch{kind: "for", line: line, variable: varName, end: strings.ToLower(name), step: delta, head: head, pending: pending})
	return true
}

func (v *vbaTranspiler) endFor(variable string) bool {
	branch := v.block("for")
	if branch == nil || variable != "" && variable != branch.end {
		return false
	}
	v.emit(branch.variable + "+=" + branch.step)
	v.jump("$pc=", branch.head)
	return v.closeBranch("for")
}

func (v *vbaTranspiler) doCondition(text string) (string, bool) {
	if text == "" {
		return "", true
	}
	mode, expr, found := strings.Cut(text, " ")
	if !found || !(strings.EqualFold(mode, "while") || strings.EqualFold(mode, "until")) {
		return "", false
	}
	cond, ok := v.expr(strings.TrimSpace(expr))
	if strings.EqualFold(mode, "until") {
		cond = "!(" + cond + ")"
	}
	return cond, ok
}

func (v *vbaTranspiler) beginDo(line VBALine) bool {
	cond, ok := v.doCondition(strings.TrimSpace(line.Text[2:]))
	if !ok {
		return false
	}
	b := vbaBranch{kind: "do", line: line, head: len(v.instructions), pending: -1}
	if cond != "" {
		b.pending = v.jump("if (!("+cond+")) $pc=", -1)
	}
	v.blocks = append(v.blocks, b)
	return true
}

func (v *vbaTranspiler) endDo(text string) bool {
	branch := v.block("do")
	if branch == nil || branch.pending >= 0 && text != "" {
		return false
	}
	condition, ok := v.doCondition(text)
	if !ok {
		return false
	}
	prefix := "$pc="
	if condition != "" {
		prefix = "if (" + condition + ") " + prefix
	}
	v.jump(prefix, branch.head)
	return v.closeBranch("do")
}

func (v *vbaTranspiler) selectCase(text string) bool {
	b := v.block("select")
	if b == nil || b.hasElse {
		return false
	}
	var conditions []string
	isElse := strings.EqualFold(text, "else")
	if !isElse {
		for {
			value, rest, more := splitVBA(text, ",")
			condition, ok := v.caseCondition(b.variable, value)
			if !ok {
				return false
			}
			conditions = append(conditions, condition)
			if !more {
				break
			}
			text = rest
		}
	}
	if b.pending >= 0 {
		b.exit = append(b.exit, v.jump("$pc=", -1))
		v.patch(b.pending, len(v.instructions))
	}
	b.pending, b.hasElse = -1, isElse
	if !isElse {
		b.pending = v.jump("if (!("+strings.Join(conditions, "||")+")) $pc=", -1)
	}
	return true
}

func (v *vbaTranspiler) caseCondition(selector, value string) (string, bool) {
	first, last, span := splitVBA(value, " to ")
	if span {
		lo, okLo := v.expr(first)
		hi, okHi := v.expr(last)
		return "(" + selector + ">=" + lo + "&&" + selector + "<=" + hi + ")", okLo && okHi
	}
	if strings.HasPrefix(strings.ToLower(value), "is ") {
		p, err := v.parser(strings.TrimSpace(value[3:]))
		if err != nil {
			return "", false
		}
		op, ok := vbaOperators[p.peek()]
		if !ok || op.precedence != 3 {
			return "", false
		}
		p.pos++
		rhs, err := p.expression(1)
		return "(" + selector + op.js + rhs + ")", err == nil && p.peek() == ""
	}
	x, ok := v.expr(value)
	return "(" + selector + "==$getRange(" + x + "))", ok
}

func (v *vbaTranspiler) simple(line VBALine) bool {
	key := strings.ToLower(line.Text)
	switch {
	case key == "exit sub" && !v.proc.returns || key == "exit function" && v.proc.returns:
		v.emit("return $return")
		return true
	case key == "exit for" || key == "exit do":
		for i := len(v.blocks) - 1; i >= 0; i-- {
			if v.blocks[i].kind == key[5:] {
				v.blocks[i].exit = append(v.blocks[i].exit, v.jump("$pc=", -1))
				return true
			}
		}
		return false
	case key == "on error resume next":
		v.emit("$trap=-1;$handling=false")
		return true
	case key == "on error goto 0":
		v.emit("$trap=0;$handling=false")
		return true
	case strings.HasPrefix(key, "on error goto "):
		if !vbaName.MatchString(key[14:]) {
			return false
		}
		v.references[v.jump("$handling=false;$trap=", -1)] = line
		return true
	case strings.HasPrefix(key, "goto "):
		if !vbaName.MatchString(key[5:]) {
			return false
		}
		v.references[v.jump("$pc=", -1)] = line
		return true
	case key == "resume next":
		v.emit("if (!$handling) throw Error(\"Resume without error\");$handling=false;$errObj={number:0,description:\"\"};$pc=$resume+1")
		return true
	case strings.HasPrefix(key, "dim "):
		for _, name := range strings.Split(line.Text[4:], ",") {
			if !vbaDeclaration.MatchString(strings.TrimSpace(name)) {
				return false
			}
		}
		return true
	case strings.HasPrefix(key, "const "):
		name, raw, found := splitVBA(line.Text[6:], "=")
		decl := vbaDeclaration.FindStringSubmatch(name)
		value, ok := v.expr(raw)
		if !found || decl == nil || !ok {
			return false
		}
		v.emit(v.names[strings.ToLower(decl[1])] + "=" + value)
		return true
	}
	if strings.HasPrefix(key, "let ") || strings.HasPrefix(key, "set ") {
		return v.assignment(line.Text[4:], strings.HasPrefix(key, "set "))
	}
	if _, _, found := splitVBA(line.Text, "="); found {
		return v.assignment(line.Text, false)
	}
	return v.call(line.Text)
}

func (v *vbaTranspiler) assignment(text string, object bool) bool {
	left, right, ok := splitVBA(text, "=")
	if !ok {
		return false
	}
	p, err := v.parser(left)
	if err != nil {
		return false
	}
	lhs, assignable, call, err := p.term()
	if err != nil || p.peek() != "" {
		return false
	}
	rhs, ok := v.expr(right)
	if !ok {
		return false
	}
	if !object {
		rhs = "$getRange(" + rhs + ")"
	}
	if strings.EqualFold(left, v.proc.Name) && v.proc.returns {
		lhs, assignable = "$return", true
	}
	if call && (strings.HasPrefix(lhs, "Range(") || strings.HasPrefix(lhs, "Cells(") || strings.Contains(lhs, ".Range(") || strings.Contains(lhs, ".Cells(")) {
		lhs += ".Value"
		assignable = true
	}
	if !assignable {
		return false
	}
	v.emit(lhs + "=" + rhs)
	return true
}

func (v *vbaTranspiler) call(text string) bool {
	if strings.HasPrefix(strings.ToLower(text), "call ") {
		text = strings.TrimSpace(text[5:])
	}
	p, err := v.parser(text)
	if err != nil {
		return false
	}
	lhs, _, called, err := p.term()
	if err != nil {
		return false
	}
	if called && p.peek() == "" {
		v.emit(lhs)
		return true
	}
	if called || lhs != "MsgBox" && !(vbaName.MatchString(p.tokens[0]) && strings.HasPrefix(lhs, "$v_")) {
		return false
	}
	args, err := p.arguments("")
	if err != nil || p.peek() != "" {
		return false
	}
	v.emit(lhs + "(" + strings.Join(args, ",") + ")")
	return true
}
