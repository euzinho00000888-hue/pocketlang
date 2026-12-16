package main

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"sort"
	"strconv"
	"strings"
)

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func validKey(k string) bool {
	switch k {
	case "espaco", "cima", "baixo", "esquerda", "direita":
		return true
	}
	return len(k) == 1 && (k[0] >= 'a' && k[0] <= 'z' || k[0] >= '0' && k[0] <= '9')
}

func (g *gen) keyVar(k string) *node {
	name := "_tecla_" + k
	if v, ok := g.globals[name]; !ok {
		v = g.newVar(name)
		g.globals[name] = v
	}
	for _, have := range g.keys {
		if have == k {
			return g.globals[name]
		}
	}
	g.keys = append(g.keys, k)
	return g.globals[name]
}

// keyButton cria o ator-botão que faz o papel de uma tecla no celular.
func (g *gen) keyButton(k string, index int) *node {
	a := &Actor{Ref: Ref{Name: "Tecla " + k}}
	c := newCtx(a)
	c.looks["_"] = g.generatedLook("botao", keyPNG(k))
	n := func(v int) *Expr { return &Expr{Kind: "num", Val: strconv.Itoa(v)} }
	pos := func(v int) *Expr {
		if v < 0 {
			return &Expr{Kind: "un", Val: "-", Args: []*Expr{n(-v)}}
		}
		return n(v)
	}
	w, h := 1080, 1920
	if p := g.landscape; p {
		w, h = h, w
	}
	x, y := 0, 0
	left, bottom := -w/2, -h/2
	switch k {
	case "esquerda":
		x, y = left+140, bottom+260
	case "direita":
		x, y = left+480, bottom+260
	case "cima":
		x, y = left+310, bottom+430
	case "baixo":
		x, y = left+310, bottom+110
	case "espaco":
		x, y = -left-160, bottom+180
	default:
		slot := 0
		for _, o := range g.keys[:index] {
			if len(o) == 1 {
				slot++
			}
		}
		x, y = -left-130-(slot%3)*180, bottom+400+(slot/3)*180
	}
	v := g.globals["_tecla_"+k]
	g.actor = c
	set := func(val int) *node {
		return g.brick("SetVariableBrick", el("formulaList", g.field("VARIABLE", n(val))), v)
	}
	cond := fe("SENSOR", "COLLIDES_WITH_FINGER", nil, nil)
	cond.tag = "formula"
	cond.attr("category", "IF_CONDITION")
	loop := g.brick("ForeverBrick", el("loopBricks", g.brick("IfLogicBeginBrick",
		el("formulaList", cond), el("elseBranchBricks", set(0)), el("ifBranchBricks", set(1)))))
	place := g.brick("PlaceAtBrick", el("formulaList", g.field("X_POSITION", pos(x)), g.field("Y_POSITION", pos(y))))
	return el("object",
		el("lookList", c.looks["_"]), el("soundList"),
		el("scriptList", g.script("StartScript", el("brickList", place, loop))),
		el("nfcTagList"), el("userVariables"), el("userLists"), el("userDefinedBrickList"),
	).attr("type", "Sprite").attr("name", "Tecla "+k)
}

// fonte 5x7 mínima pros rótulos dos botões
var glyphs = map[byte]string{
	'a': "01110 10001 10001 11111 10001 10001 10001", 'b': "11110 10001 10001 11110 10001 10001 11110",
	'c': "01111 10000 10000 10000 10000 10000 01111", 'd': "11110 10001 10001 10001 10001 10001 11110",
	'e': "11111 10000 10000 11110 10000 10000 11111", 'f': "11111 10000 10000 11110 10000 10000 10000",
	'g': "01111 10000 10000 10111 10001 10001 01111", 'h': "10001 10001 10001 11111 10001 10001 10001",
	'i': "11111 00100 00100 00100 00100 00100 11111", 'j': "00111 00010 00010 00010 00010 10010 01100",
	'k': "10001 10010 10100 11000 10100 10010 10001", 'l': "10000 10000 10000 10000 10000 10000 11111",
	'm': "10001 11011 10101 10101 10001 10001 10001", 'n': "10001 11001 10101 10011 10001 10001 10001",
	'o': "01110 10001 10001 10001 10001 10001 01110", 'p': "11110 10001 10001 11110 10000 10000 10000",
	'q': "01110 10001 10001 10001 10101 10010 01101", 'r': "11110 10001 10001 11110 10100 10010 10001",
	's': "01111 10000 10000 01110 00001 00001 11110", 't': "11111 00100 00100 00100 00100 00100 00100",
	'u': "10001 10001 10001 10001 10001 10001 01110", 'v': "10001 10001 10001 10001 10001 01010 00100",
	'w': "10001 10001 10001 10101 10101 10101 01010", 'x': "10001 10001 01010 00100 01010 10001 10001",
	'y': "10001 10001 01010 00100 00100 00100 00100", 'z': "11111 00001 00010 00100 01000 10000 11111",
	'0': "01110 10001 10011 10101 11001 10001 01110", '1': "00100 01100 00100 00100 00100 00100 01110",
	'2': "01110 10001 00001 00010 00100 01000 11111", '3': "11110 00001 00001 01110 00001 00001 11110",
	'4': "00010 00110 01010 10010 11111 00010 00010", '5': "11111 10000 10000 11110 00001 00001 11110",
	'6': "01110 10000 10000 11110 10001 10001 01110", '7': "11111 00001 00010 00100 01000 01000 01000",
	'8': "01110 10001 10001 01110 10001 10001 01110", '9': "01110 10001 10001 01111 00001 00001 01110",
}

var arrows = map[string]string{
	"cima":     "00100 01110 11111 00100 00100 00100 00100",
	"baixo":    "00100 00100 00100 00100 11111 01110 00100",
	"esquerda": "00000 00100 01000 11111 01000 00100 00000",
	"direita":  "00000 00100 00010 11111 00010 00100 00000",
	"espaco":   "00000 00000 00000 10001 10001 11111 00000",
}

func keyPNG(k string) []byte {
	const size = 160
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := x-size/2, y-size/2
			if dx*dx+dy*dy < size*size/4 {
				img.Set(x, y, color.NRGBA{30, 40, 55, 150})
			}
		}
	}
	art := arrows[k]
	if art == "" {
		art = glyphs[k[0]]
	}
	for row, bits := range strings.Fields(art) {
		for col, b := range bits {
			if b == '1' {
				for y := 0; y < 13; y++ {
					for x := 0; x < 13; x++ {
						img.Set(48+col*13+x, 35+row*13+y, color.NRGBA{255, 255, 255, 230})
					}
				}
			}
		}
	}
	return encode(img)
}

func ballPNG(name string) []byte {
	h := fnv.New32a()
	h.Write([]byte(name))
	s := h.Sum32()
	c := color.NRGBA{uint8(60 + s%160), uint8(60 + (s>>8)%160), uint8(60 + (s>>16)%160), 255}
	const size = 200
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := x-size/2, y-size/2
			if dx*dx+dy*dy < size*size/4 {
				img.Set(x, y, c)
			}
		}
	}
	return encode(img)
}

func encode(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}
