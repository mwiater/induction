package challenges

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

type Value struct {
	Number float64
	Bool   bool
	IsBool bool
}

func (v Value) truth() bool {
	if v.IsBool {
		return v.Bool
	}
	return v.Number != 0
}
func (v Value) String() string {
	if v.IsBool {
		if v.Bool {
			return "true"
		}
		return "false"
	}
	return strconv.FormatFloat(v.Number, 'f', -1, 64)
}

type expr interface {
	eval(map[string]Value) (Value, error)
}
type lit Value

func (x lit) eval(map[string]Value) (Value, error) { return Value(x), nil }

type variable string

func (x variable) eval(e map[string]Value) (Value, error) {
	v, ok := e[string(x)]
	if !ok {
		return Value{}, fmt.Errorf("unknown variable %q", x)
	}
	return v, nil
}

type unary struct {
	op string
	x  expr
}

func (n unary) eval(e map[string]Value) (Value, error) {
	v, err := n.x.eval(e)
	if err != nil {
		return Value{}, err
	}
	if n.op == "!" {
		return Value{IsBool: true, Bool: !v.truth()}, nil
	}
	if v.IsBool {
		return Value{}, fmt.Errorf("numeric operand required")
	}
	return Value{Number: -v.Number}, nil
}

type binary struct {
	op   string
	a, b expr
}

func (n binary) eval(e map[string]Value) (Value, error) {
	a, err := n.a.eval(e)
	if err != nil {
		return Value{}, err
	}
	if n.op == "&&" && !a.truth() {
		return Value{IsBool: true}, nil
	}
	if n.op == "||" && a.truth() {
		return Value{IsBool: true, Bool: true}, nil
	}
	b, err := n.b.eval(e)
	if err != nil {
		return Value{}, err
	}
	switch n.op {
	case "&&", "||":
		return Value{IsBool: true, Bool: map[bool]bool{true: true, false: false}[n.op == "&&"] && a.truth() && b.truth() || n.op == "||" && (a.truth() || b.truth())}, nil
	case "+", "-", "*", "/", "^":
		if a.IsBool || b.IsBool {
			return Value{}, fmt.Errorf("numeric operands required")
		}
		if n.op == "/" && b.Number == 0 {
			return Value{}, fmt.Errorf("division by zero")
		}
		r := 0.0
		switch n.op {
		case "+":
			r = a.Number + b.Number
		case "-":
			r = a.Number - b.Number
		case "*":
			r = a.Number * b.Number
		case "/":
			r = a.Number / b.Number
		case "^":
			if math.Abs(b.Number) > 16 {
				return Value{}, fmt.Errorf("exponent out of bounds")
			}
			r = math.Pow(a.Number, b.Number)
		}
		if !finite(r) {
			return Value{}, fmt.Errorf("non-finite result")
		}
		return Value{Number: r}, nil
	case "<", "<=", ">", ">=", "==", "!=":
		if a.IsBool != b.IsBool {
			return Value{}, fmt.Errorf("incomparable types")
		}
		ok := false
		if a.IsBool {
			switch n.op {
			case "==":
				ok = a.Bool == b.Bool
			case "!=":
				ok = a.Bool != b.Bool
			}
		} else {
			switch n.op {
			case "<":
				ok = a.Number < b.Number
			case "<=":
				ok = a.Number <= b.Number
			case ">":
				ok = a.Number > b.Number
			case ">=":
				ok = a.Number >= b.Number
			case "==":
				ok = a.Number == b.Number
			case "!=":
				ok = a.Number != b.Number
			}
		}
		return Value{IsBool: true, Bool: ok}, nil
	}
	return Value{}, fmt.Errorf("unknown operator %q", n.op)
}

type call struct {
	name string
	args []expr
}

func (n call) eval(e map[string]Value) (Value, error) {
	if n.name == "if" {
		if len(n.args) != 3 {
			return Value{}, fmt.Errorf("if requires three arguments")
		}
		c, err := n.args[0].eval(e)
		if err != nil {
			return Value{}, err
		}
		if c.truth() {
			return n.args[1].eval(e)
		}
		return n.args[2].eval(e)
	}
	v := make([]float64, len(n.args))
	for i, a := range n.args {
		x, err := a.eval(e)
		if err != nil {
			return Value{}, err
		}
		if x.IsBool {
			return Value{}, fmt.Errorf("numeric argument required")
		}
		v[i] = x.Number
	}
	if n.name == "abs" && len(v) == 1 {
		return Value{Number: math.Abs(v[0])}, nil
	}
	if (n.name == "min" || n.name == "max") && len(v) >= 1 {
		r := v[0]
		for _, x := range v[1:] {
			if n.name == "min" && x < r || n.name == "max" && x > r {
				r = x
			}
		}
		return Value{Number: r}, nil
	}
	if n.name == "floor" && len(v) == 1 {
		return Value{Number: math.Floor(v[0])}, nil
	}
	if n.name == "ceil" && len(v) == 1 {
		return Value{Number: math.Ceil(v[0])}, nil
	}
	if n.name == "clamp" && len(v) == 3 {
		return Value{Number: math.Max(v[1], math.Min(v[2], v[0]))}, nil
	}
	return Value{}, fmt.Errorf("unknown function or arity %q", n.name)
}

type token struct{ k, s string }
type parser struct {
	t []token
	i int
}

func lex(s string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		if unicode.IsSpace(rune(s[i])) {
			i++
			continue
		}
		if strings.ContainsRune("()+-*/^!<>=,&|", rune(s[i])) {
			j := i + 1
			if j < len(s) && strings.ContainsRune("=&|", rune(s[i])) && s[j] == s[i] {
				j++
			}
			if j < len(s) && s[i] == '!' && s[j] == '=' {
				j++
			}
			if j < len(s) && s[i] == '<' || i < len(s) && s[i] == '>' {
				if j < len(s) && s[j] == '=' {
					j++
				}
			}
			out = append(out, token{"op", s[i:j]})
			i = j
			continue
		}
		if unicode.IsDigit(rune(s[i])) || s[i] == '.' {
			j := i + 1
			for j < len(s) && (unicode.IsDigit(rune(s[j])) || s[j] == '.') {
				j++
			}
			out = append(out, token{"num", s[i:j]})
			i = j
			continue
		}
		if unicode.IsLetter(rune(s[i])) || s[i] == '_' {
			j := i + 1
			for j < len(s) && (unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j])) || s[j] == '_') {
				j++
			}
			out = append(out, token{"id", s[i:j]})
			i = j
			continue
		}
		return nil, fmt.Errorf("invalid expression character %q", s[i])
	}
	return append(out, token{"eof", "<eof>"}), nil
}
func Compile(s string) (expr, error) {
	t, err := lex(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	p := &parser{t: t}
	x, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.t[p.i].k != "eof" {
		return nil, fmt.Errorf("unexpected token %q", p.t[p.i].s)
	}
	return x, nil
}
func (p *parser) take(s string) bool {
	if p.i >= len(p.t) {
		return false
	}
	if p.t[p.i].s == s {
		p.i++
		return true
	}
	return false
}
func (p *parser) or() (expr, error) {
	a, e := p.and()
	for e == nil && p.take("||") {
		var b expr
		b, e = p.and()
		a = binary{"||", a, b}
	}
	return a, e
}
func (p *parser) and() (expr, error) {
	a, e := p.cmp()
	for e == nil && p.take("&&") {
		var b expr
		b, e = p.cmp()
		a = binary{"&&", a, b}
	}
	return a, e
}
func (p *parser) cmp() (expr, error) {
	a, e := p.add()
	if e != nil {
		return nil, e
	}
	if strings.Contains("< <= > >= == !=", p.t[p.i].s) {
		op := p.t[p.i].s
		p.i++
		b, e := p.add()
		return binary{op, a, b}, e
	}
	return a, nil
}
func (p *parser) add() (expr, error) {
	a, e := p.mul()
	for e == nil && (p.take("+") || p.take("-")) {
		op := p.t[p.i-1].s
		b, x := p.mul()
		e = x
		a = binary{op, a, b}
	}
	return a, e
}
func (p *parser) mul() (expr, error) {
	a, e := p.pow()
	for e == nil && (p.take("*") || p.take("/")) {
		op := p.t[p.i-1].s
		b, x := p.pow()
		e = x
		a = binary{op, a, b}
	}
	return a, e
}
func (p *parser) pow() (expr, error) {
	a, e := p.unary()
	if e == nil && p.take("^") {
		b, x := p.pow()
		return binary{"^", a, b}, x
	}
	return a, e
}
func (p *parser) unary() (expr, error) {
	if p.take("!") {
		x, e := p.unary()
		return unary{"!", x}, e
	}
	if p.take("-") {
		x, e := p.unary()
		return unary{"-", x}, e
	}
	return p.primary()
}
func (p *parser) primary() (expr, error) {
	if p.i >= len(p.t) {
		return nil, fmt.Errorf("expected expression")
	}
	x := p.t[p.i]
	if x.k == "num" {
		p.i++
		n, e := strconv.ParseFloat(x.s, 64)
		return lit(Value{Number: n}), e
	}
	if x.k == "id" {
		p.i++
		if x.s == "true" {
			return lit(Value{IsBool: true, Bool: true}), nil
		}
		if x.s == "false" {
			return lit(Value{IsBool: true}), nil
		}
		if p.take("(") {
			var a []expr
			if !p.take(")") {
				for {
					z, e := p.or()
					if e != nil {
						return nil, e
					}
					a = append(a, z)
					if p.take(")") {
						break
					}
					if !p.take(",") {
						return nil, fmt.Errorf("expected comma")
					}
				}
			}
			return call{x.s, a}, nil
		}
		return variable(x.s), nil
	}
	if p.take("(") {
		z, e := p.or()
		if !p.take(")") {
			return nil, fmt.Errorf("expected )")
		}
		return z, e
	}
	return nil, fmt.Errorf("expected expression")
}
func Eval(s string, e map[string]Value) (Value, error) {
	x, err := Compile(s)
	if err != nil {
		return Value{}, err
	}
	return x.eval(e)
}
