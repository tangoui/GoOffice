package macro

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type VBALine struct {
	Line int
	Text string
}

type VBAUnsupportedError struct{ Lines []VBALine }

func (e *VBAUnsupportedError) Error() string {
	var out strings.Builder
	for _, line := range e.Lines {
		fmt.Fprintf(&out, "\n%d  %s", line.Line, line.Text)
	}
	return strings.TrimSpace(out.String())
}

type vbaProcedureDecl struct {
	Name        string
	params      []string
	returns     bool
	declaration VBALine
	lines       []VBALine
}

var vbaProcedure = regexp.MustCompile(`(?i)^(?:(?:Public|Private|Friend)\s+)?(Sub|Function)\s+([\pL_][\pL\pN_]*)(?:\s*\(([^()]*)\))?(?:\s+As\s+\w+)?$`)
var vbaDeclaration = regexp.MustCompile(`(?i)^(?:ByVal\s+)?([\pL_][\pL\pN_]*)(?:\s+As\s+(Byte|Integer|Long|Single|Double|Currency|Boolean|String|Variant|Object|Range|Worksheet|Workbook))?$`)
var vbaLabel = regexp.MustCompile(`^[\pL_][\pL\pN_]*:$`)
var vbaOption = regexp.MustCompile(`(?i)^(?:Attribute\s+VB_\w+\s*=.*|Option\s+(?:Explicit|Compare\s+Binary))$`)

func vbaLines(source string) []VBALine {
	raw := strings.Split(strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n"), "\n")
	var lines []VBALine
	var pending string
	start := 1
	for i, line := range raw {
		if comment := vbaOutside(line, "'"); comment >= 0 {
			line = line[:comment]
		}
		line = strings.TrimSpace(line)
		if pending == "" {
			start = i + 1
		}
		if continuation, ok := strings.CutSuffix(line, " _"); ok {
			pending += continuation + " "
			continue
		}
		line = strings.TrimSpace(pending + line)
		pending = ""
		if line == "" || strings.EqualFold(line, "Rem") || strings.HasPrefix(strings.ToLower(line), "rem ") {
			continue
		}
		for {
			colon := vbaOutside(line, ":")
			if colon < 0 || strings.HasPrefix(strings.ToLower(line), "if ") {
				if line != "" {
					lines = append(lines, VBALine{start, line})
				}
				break
			}
			first := strings.TrimSpace(line[:colon])
			if first != "" {
				if vbaName.MatchString(first) {
					first += ":"
				}
				lines = append(lines, VBALine{start, first})
			}
			line = strings.TrimSpace(line[colon+1:])
		}
	}
	if pending != "" {
		lines = append(lines, VBALine{start, pending + "_"})
	}
	return lines
}

// vbaOutside finds a case-insensitive delimiter outside string literals and
// parenthesized expressions. Doubled quotes inside strings cancel in pairs.
func vbaOutside(text, delimiter string) int {
	quoted, depth := false, 0
	for i := 0; i < len(text); i++ {
		if !quoted && depth == 0 && len(text)-i >= len(delimiter) && strings.EqualFold(text[i:i+len(delimiter)], delimiter) {
			return i
		}
		switch text[i] {
		case '"':
			quoted = !quoted
		case '(':
			if !quoted {
				depth++
			}
		case ')':
			if !quoted {
				depth--
			}
		}
	}
	return -1
}

func splitVBA(text, delimiter string) (string, string, bool) {
	i := vbaOutside(text, delimiter)
	if i < 0 {
		return text, "", false
	}
	return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+len(delimiter):]), true
}

func parseVBA(source string) ([]vbaProcedureDecl, []VBALine) {
	lines := vbaLines(source)
	var procs []vbaProcedureDecl
	var unsupported []VBALine
	var curr *vbaProcedureDecl
	for _, line := range lines {
		if declaration := vbaProcedure.FindStringSubmatch(line.Text); declaration != nil && curr == nil {
			curr = &vbaProcedureDecl{Name: declaration[2], returns: strings.EqualFold(declaration[1], "Function"), declaration: line}
			if params := strings.TrimSpace(declaration[3]); params != "" {
				for _, param := range strings.Split(params, ",") {
					decl := vbaDeclaration.FindStringSubmatch(strings.TrimSpace(param))
					if decl == nil {
						unsupported = append(unsupported, line)
						break
					}
					curr.params = append(curr.params, strings.ToLower(decl[1]))
				}
			}
			continue
		}
		key := strings.ToLower(line.Text)
		if curr == nil {
			if !vbaOption.MatchString(line.Text) {
				unsupported = append(unsupported, line)
			}
			continue
		}
		if (key == "end sub" && !curr.returns) || (key == "end function" && curr.returns) {
			procs = append(procs, *curr)
			curr = nil
		} else if !vbaOption.MatchString(line.Text) {
			curr.lines = append(curr.lines, line)
		}
	}
	if curr != nil {
		unsupported = append(unsupported, curr.declaration)
	}
	return procs, unsupported
}

// ListVBAProcedures returns parameterless Sub procedures for the macro picker.
// Validation of each module's source occurs before any procedure executes.
func ListVBAProcedures(source string) []string {
	if len(source) > MaxSourceBytes {
		return nil
	}
	procs, _ := parseVBA(source)
	var names []string
	for _, p := range procs {
		if len(p.params) == 0 && !p.returns {
			names = append(names, p.Name)
		}
	}
	return names
}

const vbaRuntime = `
function $integer(x) { return Math.round(Number(x)); }
function $len(x) { return String(x).length; }
function $divide(a,b) { if (b==0) throw Error("Division by zero"); return Number(a)/Number(b); }
function $getRange(x) { return x && typeof x === "object" && "Value" in x ? x.Value : x; }
`

// RunVBA validates the selected module, then runs the supported statements in
// the same cancellable document sandbox as JavaScript macros.
func RunVBA(ctx context.Context, source, entry string, document *Document) (Result, error) {
	if len(source) > MaxSourceBytes {
		return Result{}, errors.New("VBA source is too large")
	}
	procs, unsupported := parseVBA(source)
	names := make(map[string]string, len(procs))
	entryFound := false
	for _, p := range procs {
		name := strings.ToLower(p.Name)
		if _, exists := names[name]; exists {
			unsupported = append(unsupported, p.declaration)
		}
		names[name] = vbaJSName(p.Name)
		if strings.EqualFold(entry, p.Name) && len(p.params) == 0 && !p.returns {
			entryFound = true
		}
	}
	var out strings.Builder
	out.WriteString(vbaRuntime)
	for _, p := range procs {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		transpiler := newVBATranspiler(p, names)
		out.WriteString(transpiler.compile())
		unsupported = append(unsupported, transpiler.unsupported...)
	}
	if len(unsupported) > 0 {
		slices.SortStableFunc(unsupported, func(a, b VBALine) int { return a.Line - b.Line })
		unsupported = slices.Compact(unsupported)
		return Result{}, &VBAUnsupportedError{unsupported}
	}
	if !entryFound {
		return Result{}, errors.New("VBA entry must be a parameterless Sub")
	}
	out.WriteString(vbaJSName(entry) + "();")
	return runJS(ctx, out.String(), document)
}

type vbaInstruction struct {
	code string
	jump bool
	dest int
}
type vbaBranch struct {
	kind                string
	line                VBALine
	head, pending       int
	exit                []int
	variable, end, step string
	hasElse             bool
}

type vbaTranspiler struct {
	proc         vbaProcedureDecl
	names, local map[string]string
	instructions []vbaInstruction
	blocks       []vbaBranch
	unsupported  []VBALine
	labels       map[string]int
	references   map[int]VBALine
	serial       int
}

func newVBATranspiler(p vbaProcedureDecl, all map[string]string) *vbaTranspiler {
	v := &vbaTranspiler{proc: p, names: make(map[string]string), local: make(map[string]string), labels: make(map[string]int), references: make(map[int]VBALine)}
	for k, x := range all {
		v.names[k] = x
	}
	for _, p := range p.params {
		v.names[p] = vbaJSName(p)
	}
	for _, line := range p.lines {
		key := strings.ToLower(line.Text)
		if strings.HasPrefix(key, "dim ") || strings.HasPrefix(key, "const ") {
			for _, decl := range strings.Split(line.Text[strings.IndexByte(line.Text, ' ')+1:], ",") {
				n, _, _ := splitVBA(decl, "=")
				if match := vbaDeclaration.FindStringSubmatch(strings.TrimSpace(n)); match != nil {
					v.declare(match[1], match[2])
				}
			}
		} else if strings.HasPrefix(key, "for ") {
			n, _, _ := splitVBA(line.Text[4:], "=")
			if vbaName.MatchString(n) && v.names[strings.ToLower(n)] == "" {
				v.declare(n, "")
			}
		} else if !strings.Contains(key, "==") {
			lhs, _, assignment := splitVBA(strings.TrimPrefix(key, "let "), "=")
			if assignment && vbaName.MatchString(lhs) && v.names[lhs] == "" && vbaGlobals[lhs] == "" {
				v.declare(lhs, "")
			}
		}
	}
	return v
}

func (v *vbaTranspiler) declare(name, typ string) {
	id := vbaJSName(name)
	value := "0"
	switch strings.ToLower(typ) {
	case "string":
		value = `""`
	case "boolean":
		value = "false"
	case "object", "range", "worksheet", "workbook":
		value = "null"
	}
	if len(v.local) < 2048 {
		v.local[id] = value
		v.names[strings.ToLower(name)] = id
	}
}

func (v *vbaTranspiler) temporary() string {
	v.serial++
	id := "$temp" + strconv.Itoa(v.serial)
	v.local[id] = "0"
	return id
}

func (v *vbaTranspiler) emit(code string) int {
	idx := len(v.instructions)
	v.instructions = append(v.instructions, vbaInstruction{code: code})
	return idx
}

func (v *vbaTranspiler) jump(prefix string, destination int) int {
	idx := v.emit(prefix)
	v.instructions[idx].jump, v.instructions[idx].dest = true, destination
	return idx
}

func (v *vbaTranspiler) patch(i, destination int) {
	if i >= 0 {
		v.instructions[i].dest = destination
	}
}

func (v *vbaTranspiler) block(kind string) *vbaBranch {
	if n := len(v.blocks); n > 0 && v.blocks[n-1].kind == kind {
		return &v.blocks[n-1]
	}
	return nil
}

func (v *vbaTranspiler) parser(text string) (*vbaExpression, error) {
	with := ""
	for i := len(v.blocks) - 1; i >= 0; i-- {
		if v.blocks[i].kind == "with" {
			with = v.blocks[i].variable
			break
		}
	}
	return newVBAExpression(text, v.names, with)
}

func (v *vbaTranspiler) expr(text string) (string, bool) {
	p, err := v.parser(text)
	if err != nil {
		return "", false
	}
	value, err := p.expression(1)
	return value, err == nil && p.peek() == ""
}

func (v *vbaTranspiler) compile() string {
	for _, line := range v.proc.lines {
		if !v.line(line) {
			v.unsupported = append(v.unsupported, line)
		}
	}
	for _, branch := range v.blocks {
		v.unsupported = append(v.unsupported, branch.line)
	}
	for i, line := range v.references {
		_, name, _ := strings.Cut(strings.ToLower(line.Text), "goto ")
		if loc, ok := v.labels[name]; ok {
			if strings.HasPrefix(strings.ToLower(line.Text), "on error ") {
				loc++
			}
			v.patch(i, loc)
		} else {
			v.unsupported = append(v.unsupported, line)
		}
	}
	var b strings.Builder
	params := make([]string, 0, len(v.proc.params))
	for _, p := range v.proc.params {
		params = append(params, vbaJSName(p))
	}
	fmt.Fprintf(&b, "function %s(%s){\n", vbaJSName(v.proc.Name), strings.Join(params, ","))
	b.WriteString("let $return=0,$pc=0,$trap=0,$resume=0,$handling=false,$errObj={number:0,description:\"\"};\n")
	vars := make([]string, 0, len(v.local))
	for name, initial := range v.local {
		if !slices.Contains(params, name) {
			vars = append(vars, name+"="+initial)
		}
	}
	slices.Sort(vars)
	if len(vars) > 0 {
		fmt.Fprintf(&b, "let %s;\n", strings.Join(vars, ","))
	}
	b.WriteString("while($pc>=0){ const $line=$pc++; try { switch($line){\n")
	for i, op := range v.instructions {
		fmt.Fprintf(&b, "case %d: %s", i, op.code)
		if op.jump {
			fmt.Fprint(&b, op.dest)
		}
		b.WriteString(";break;\n")
	}
	b.WriteString("default: return $return;}}catch(e){$errObj={number:1,description:String(e)};if($trap===-1)continue;if($trap>0&&!$handling){$resume=$line;$handling=true;$pc=$trap-1;continue;}throw e;}} return $return;}\n")
	return b.String()
}
