package main

import (
	"fmt"
	"strconv"
)

type parser struct {
	t []token
	i int
}

func (p *parser) peek() token { return p.t[p.i] }
func (p *parser) next() token {
	t := p.t[p.i]
	if t.k != tEOF {
		p.i++
	}
	return t
}
func (p *parser) fail(t token, f string, a ...any) {
	panic(compileError{t.line, t.col, fmt.Sprintf(f, a...)})
}
func (p *parser) is(key string) bool {
	t := p.peek()
	return (t.k == tWord || t.k == tSym) && t.key == key
}
func (p *parser) eat(key string) bool {
	if p.is(key) {
		p.next()
		return true
	}
	return false
}
func (p *parser) want(key string) token {
	if !p.is(key) {
		p.fail(p.peek(), "esperava %q, mas veio %s", key, describe(p.peek()))
	}
	return p.next()
}
func describe(t token) string {
	switch t.k {
	case tEOF:
		return "o fim do arquivo"
	case tNL:
		return "o fim da linha"
	case tStr:
		return fmt.Sprintf("o texto %q", t.text)
	}
	return fmt.Sprintf("%q", t.text)
}
func (p *parser) str(what string) token {
	if p.peek().k != tStr {
		p.fail(p.peek(), "esperava %s entre aspas, mas veio %s", what, describe(p.peek()))
	}
	return p.next()
}
func (p *parser) ref(what string) Ref {
	t := p.str(what)
	return Ref{t.text, t.line, t.col}
}
func (p *parser) name(what string) Ref {
	t := p.peek()
	if t.k != tWord {
		p.fail(t, "esperava %s, mas veio %s", what, describe(t))
	}
	p.next()
	return Ref{t.text, t.line, t.col}
}
func (p *parser) skipNL() {
	for p.peek().k == tNL {
		p.next()
	}
}
func (p *parser) end() {
	t := p.peek()
	if t.k == tNL {
		p.next()
	} else if t.k != tEOF && !p.is("}") {
		p.fail(t, "não entendi %s aqui (um comando por linha)", describe(t))
	}
}
func (p *parser) int() int {
	t := p.next()
	n, err := strconv.Atoi(t.text)
	if t.k != tNum || err != nil || n <= 0 {
		p.fail(t, "esperava um número inteiro positivo")
	}
	return n
}

func parse(src string) (prog *Program, err error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(compileError); ok {
				prog, err = nil, e
				return
			}
			panic(r)
		}
	}()
	p := &parser{t: toks}
	prog = &Program{}
	var loose *Scene
	for {
		p.skipNL()
		t := p.peek()
		if t.k == tEOF {
			break
		}
		switch t.key {
		case "projeto":
			p.next()
			prog.Name = p.str("o nome do projeto").text
		case "descricao":
			p.next()
			prog.Desc = p.str("a descrição").text
		case "tela":
			p.next()
			prog.Width = p.int()
			p.eat(",")
			prog.Height = p.int()
		case "paisagem":
			p.next()
			prog.Landscape = true
		case "retrato":
			p.next()
		case "variavel", "lista":
			prog.Vars = append(prog.Vars, p.varDecl())
		case "cena":
			p.next()
			s := &Scene{Ref: p.ref("o nome da cena")}
			p.want("{")
			for {
				p.skipNL()
				if p.eat("}") {
					break
				}
				if !p.is("ator") && !p.is("objeto") && !p.is("fundo") {
					p.fail(p.peek(), "dentro de uma cena só vai ator, objeto ou fundo (veio %s)", describe(p.peek()))
				}
				s.Actors = append(s.Actors, p.actor())
			}
			prog.Scenes = append(prog.Scenes, s)
		case "ator", "objeto", "fundo":
			if loose == nil {
				loose = &Scene{Ref: Ref{"Cena 1", t.line, t.col}}
				prog.Scenes = append(prog.Scenes, loose)
			}
			loose.Actors = append(loose.Actors, p.actor())
		default:
			p.fail(t, "não entendi %s. Aqui fora vai: projeto, tela, paisagem, variavel, lista, cena, ator ou fundo", describe(t))
		}
	}
	if len(prog.Scenes) == 0 {
		p.fail(p.peek(), "o projeto precisa de pelo menos um ator ou uma cena")
	}
	return prog, nil
}

func (p *parser) varDecl() *VarDecl {
	list := p.next().key == "lista"
	v := &VarDecl{Ref: p.name("o nome da variável"), List: list}
	if !list && p.eat("=") {
		v.Init = p.expr()
	}
	p.end()
	return v
}

func (p *parser) actor() *Actor {
	a := &Actor{}
	t := p.peek()
	if t.key == "fundo" {
		p.next()
		a.Background = true
		a.Ref = Ref{"Fundo", t.line, t.col}
		if p.peek().k == tStr { // atalho: fundo "ceu.png"
			a.Images = append(a.Images, p.ref("a imagem"))
			if !p.is("{") {
				p.end()
				return a
			}
		}
	} else {
		p.next()
		a.Ref = p.ref("o nome do ator")
	}
	p.want("{")
	script := func(s *Script) {
		s.Body = p.body()
		a.Scripts = append(a.Scripts, s)
	}
	for {
		p.skipNL()
		t := p.peek()
		if p.eat("}") {
			return a
		}
		switch t.key {
		case "imagem":
			p.next()
			a.Images = append(a.Images, p.ref("o nome da imagem"))
			p.end()
		case "som":
			p.next()
			a.Sounds = append(a.Sounds, p.ref("o nome do som"))
			p.end()
		case "variavel", "lista":
			a.Vars = append(a.Vars, p.varDecl())
		case "posicao":
			p.next()
			x := p.expr()
			p.want(",")
			a.Init = append(a.Init, &Stmt{Op: "vapara", E: []*Expr{x, p.expr()}})
			p.end()
		case "tamanho":
			p.next()
			a.Init = append(a.Init, &Stmt{Op: "tamanho", E: []*Expr{p.expr()}})
			p.end()
		case "escondido":
			p.next()
			a.Init = append(a.Init, &Stmt{Op: "esconda"})
			p.end()
		case "ao_iniciar":
			p.next()
			script(&Script{Kind: "inicio"})
		case "ao_tocar":
			p.next()
			script(&Script{Kind: "toque"})
		case "ao_tocar_tela":
			p.next()
			script(&Script{Kind: "tela"})
		case "ao_clonar":
			p.next()
			script(&Script{Kind: "clone"})
		case "sempre":
			p.next()
			script(&Script{Kind: "sempre"})
		case "ao_receber":
			p.next()
			script(&Script{Kind: "receber", Msg: p.str("a mensagem").text})
		case "quando":
			p.next()
			script(&Script{Kind: "quando", Cond: p.expr()})
		case "bloco":
			p.next()
			b := &Block{Ref: p.name("o nome do bloco")}
			if p.eat("(") {
				for !p.eat(")") {
					b.Params = append(b.Params, p.name("o nome do parâmetro").Name)
					if !p.eat(",") && !p.is(")") {
						p.fail(p.peek(), "esperava , ou )")
					}
				}
			}
			b.Body = p.body()
			a.Blocks = append(a.Blocks, b)
		default:
			p.fail(t, "não entendi %s dentro do ator. Comandos (mova, diga...) vão dentro de um evento, tipo ao_iniciar { }", describe(t))
		}
	}
}

func (p *parser) body() []*Stmt {
	p.skipNL()
	p.want("{")
	var out []*Stmt
	for {
		p.skipNL()
		if p.eat("}") {
			return out
		}
		if p.peek().k == tEOF {
			p.fail(p.peek(), "faltou fechar uma chave }")
		}
		out = append(out, p.stmt())
	}
}

func (p *parser) stmt() *Stmt {
	t := p.peek()
	s := &Stmt{line: t.line, col: t.col}
	ex := func() { s.E = append(s.E, p.expr()) }
	done := func(op string) *Stmt { s.Op = op; p.end(); return s }
	if t.k != tWord {
		p.fail(t, "esperava um comando, mas veio %s", describe(t))
	}
	// atribuição: nome = / += / -=
	if n := p.t[p.i+1]; n.k == tSym && (n.key == "=" || n.key == "+=" || n.key == "-=") {
		p.next()
		p.next()
		s.S = t.text
		ex()
		return done(n.key)
	}
	// chamada de bloco personalizado: nome(...)
	if n := p.t[p.i+1]; n.k == tSym && n.key == "(" && t.key != "se" && !exprCommands[t.key] {
		p.next()
		p.next()
		s.S = t.text
		for !p.eat(")") {
			ex()
			if !p.eat(",") && !p.is(")") {
				p.fail(p.peek(), "esperava , ou )")
			}
		}
		return done("chamar")
	}
	p.next()
	switch t.key {
	case "mova":
		ex()
		p.eat("passos")
		return done("mova")
	case "gire":
		ex()
		p.eat("graus")
		if p.eat("esquerda") {
			return done("gireesq")
		}
		p.eat("direita")
		return done("giredir")
	case "va":
		p.want("para")
		if p.eat("cena") {
			s.S = p.str("o nome da cena").text
			return done("cena")
		}
		ex()
		p.want(",")
		ex()
		return done("vapara")
	case "reinicie":
		p.want("cena")
		s.S = p.str("o nome da cena").text
		return done("reiniciecena")
	case "deslize":
		p.want("para")
		ex()
		p.want(",")
		ex()
		p.want("em")
		ex()
		p.eat("segundos")
		p.eat("segundo")
		return done("deslize")
	case "mude":
		w := p.next()
		switch w.key {
		case "x", "y", "tamanho":
			p.want("por")
			ex()
			return done("mude" + w.key)
		case "fundo", "fantasia":
			p.want("para")
			s.S = p.str("o nome da imagem").text
			return done(w.key)
		}
		p.fail(w, "depois de mude vai: x, y, tamanho, fantasia ou fundo")
	case "fantasia":
		s.S = p.str("o nome da imagem").text
		return done("fantasia")
	case "proxima":
		p.want("fantasia")
		return done("proxima")
	case "aponte":
		p.eat("para")
		ex()
		p.eat("graus")
		return done("aponte")
	case "quique":
		return done("quique")
	case "vibre":
		ex()
		p.eat("segundos")
		p.eat("segundo")
		return done("vibre")
	case "diga", "pense":
		ex()
		if p.eat("por") {
			ex()
			p.eat("segundos")
			p.eat("segundo")
			return done(t.key + "por")
		}
		return done(t.key)
	case "fale":
		ex()
		return done("fale")
	case "mostre", "esconda":
		if p.peek().k == tWord {
			s.S = p.next().text
			if t.key == "mostre" {
				p.want("em")
				ex()
				p.want(",")
				ex()
			}
			return done(t.key + "var")
		}
		return done(t.key)
	case "tamanho", "transparencia", "brilho", "volume":
		ex()
		return done(t.key)
	case "limpe":
		if p.eat("efeitos") {
			return done("limpeefeitos")
		}
		s.S = p.name("efeitos ou o nome de uma lista").Name
		return done("limpelista")
	case "frente":
		return done("frente")
	case "toque":
		s.S = p.str("o nome do som").text
		if p.eat("e") {
			p.want("espere")
			return done("toqueespere")
		}
		return done("toque")
	case "pare":
		w := p.next()
		switch w.key {
		case "sons", "script", "tudo", "outros":
			return done("pare" + w.key)
		}
		p.fail(w, "depois de pare vai: sons, script, tudo ou outros")
	case "sair":
		return done("sair")
	case "espere":
		if p.eat("ate") {
			ex()
			return done("espereate")
		}
		ex()
		p.eat("segundos")
		p.eat("segundo")
		return done("espere")
	case "se":
		ex()
		s.Body = p.body()
		save := p.i
		p.skipNL()
		if p.eat("senao") {
			s.HasElse = true
			if p.is("se") {
				s.Else = []*Stmt{p.stmt()}
				s.Op = "se"
				return s
			}
			s.Else = p.body()
		} else {
			p.i = save
		}
		return done("se")
	case "repita":
		if p.eat("ate") {
			ex()
			s.Body = p.body()
			return done("repitaate")
		}
		ex()
		p.want("vezes")
		s.Body = p.body()
		return done("repita")
	case "sempre":
		s.Body = p.body()
		return done("sempre")
	case "envie":
		s.S = p.str("a mensagem").text
		if p.eat("e") {
			p.want("espere")
			return done("envieespere")
		}
		return done("envie")
	case "clone":
		return done("clone")
	case "apague":
		if p.eat("clone") {
			return done("apagueclone")
		}
		p.want("item")
		ex()
		p.want("de")
		s.S = p.name("o nome da lista").Name
		return done("apagueitem")
	case "adicione":
		ex()
		p.want("em")
		s.S = p.name("o nome da lista").Name
		return done("adicione")
	case "pergunte":
		ex()
		p.want("guarde")
		p.want("em")
		s.S = p.name("o nome da variável").Name
		return done("pergunte")
	case "carimbe":
		return done("carimbe")
	case "caneta":
		w := p.next()
		switch w.key {
		case "abaixe", "levante", "limpe":
			return done("caneta" + w.key)
		case "tamanho":
			ex()
			return done("canetatamanho")
		case "cor":
			ex()
			p.want(",")
			ex()
			p.want(",")
			ex()
			return done("canetacor")
		}
		p.fail(w, "depois de caneta vai: abaixe, levante, limpe, tamanho ou cor")
	}
	p.fail(t, "não conheço o comando %q", t.text)
	return nil
}

// comandos que podem ser seguidos de "(" por começarem com uma expressão
var exprCommands = map[string]bool{
	"mova": true, "gire": true, "diga": true, "pense": true, "fale": true, "espere": true,
	"repita": true, "vibre": true, "aponte": true, "tamanho": true, "transparencia": true,
	"brilho": true, "volume": true, "pergunte": true, "adicione": true,
}

// precedência, da mais fraca pra mais forte
var prec = map[string]int{
	"ou": 1, "e": 2,
	"=": 4, "==": 4, "!=": 4, "<": 4, ">": 4, "<=": 4, ">=": 4,
	"&": 5, "+": 6, "-": 6, "*": 7, "/": 7, "%": 7, "^": 8,
}

func (p *parser) expr() *Expr { return p.bin(1) }

func (p *parser) bin(min int) *Expr {
	l := p.unary()
	for {
		t := p.peek()
		pr, ok := prec[t.key]
		if !ok || (t.k != tSym && t.k != tWord) || pr < min {
			return l
		}
		p.next()
		r := p.bin(pr + 1)
		l = &Expr{Kind: "bin", Val: t.key, Args: []*Expr{l, r}, line: t.line, col: t.col}
	}
}

func (p *parser) unary() *Expr {
	t := p.peek()
	switch {
	case t.k == tWord && t.key == "nao":
		p.next()
		return &Expr{Kind: "un", Val: "nao", Args: []*Expr{p.bin(4)}, line: t.line, col: t.col}
	case t.k == tSym && t.key == "-":
		p.next()
		return &Expr{Kind: "un", Val: "-", Args: []*Expr{p.bin(8)}, line: t.line, col: t.col}
	}
	p.next()
	e := &Expr{line: t.line, col: t.col, Val: t.text}
	switch {
	case t.k == tNum:
		if _, err := strconv.ParseFloat(t.text, 64); err != nil {
			p.fail(t, "número inválido: %s", t.text)
		}
		e.Kind = "num"
	case t.k == tStr:
		e.Kind = "str"
	case t.k == tSym && t.key == "(":
		e.Kind = "paren"
		e.Args = []*Expr{p.expr()}
		p.want(")")
	case t.k == tWord:
		e.Kind = "name"
		if p.eat("(") {
			e.Kind = "call"
			for !p.eat(")") {
				e.Args = append(e.Args, p.expr())
				if !p.eat(",") && !p.is(")") {
					p.fail(p.peek(), "esperava , ou )")
				}
			}
			if norm(t.text) == "tecla" && !p.eat("pressionada") {
				p.eat("pressionado")
			}
		}
	default:
		p.fail(t, "esperava um valor (número, texto, variável...), mas veio %s", describe(t))
	}
	return e
}
