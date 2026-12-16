package main

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const languageVersion = "1.12"

type gen struct {
	dir     string
	seed    string
	n       int
	files   map[string][]byte // caminho dentro do zip -> conteúdo
	globals map[string]*node
	glists  map[string]*node
	scenes  map[string]bool

	// contexto atual
	scene  *Scene
	bg     *actorCtx
	actor  *actorCtx
	params map[string]bool
	keys   []string

	landscape bool
}

type actorCtx struct {
	ast    *Actor
	looks  map[string]*node
	sounds map[string]*node
	vars   map[string]*node
	lists  map[string]*node
	blocks map[string]*blockInfo
}

type blockInfo struct {
	ast  *Block
	id   string
	data *node
}

func fail(line, col int, f string, a ...any) {
	panic(compileError{line, col, fmt.Sprintf(f, a...)})
}

func (g *gen) uuid() string {
	g.n++
	h := md5.Sum([]byte(fmt.Sprintf("%s#%d", g.seed, g.n)))
	h[6] = h[6]&0x0f | 0x40
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:])
}

func (g *gen) newVar(name string) *node {
	return el("userVariable", el("userVariable", el("default",
		txt("initialIndex", "0"), txt("deviceValueKey", g.uuid()), txt("name", name),
	))).attr("type", "UserVariable").attr("serialization", "custom")
}

func (g *gen) newList(name string) *node {
	return el("userList", txt("deviceListKey", g.uuid()), txt("initialIndex", "0"), txt("name", name))
}

// ---------- fórmulas ----------

func fe(typ, val string, left, right *node) *node {
	n := el("formula", el("additionalChildren"))
	if left != nil {
		left.tag = "leftChild"
		n.add(left)
	}
	if right != nil {
		right.tag = "rightChild"
		n.add(right)
	}
	return n.add(txt("type", typ), txt("value", val))
}

func fn(name string, args ...*node) *node {
	var l, r *node
	if len(args) > 0 {
		l = args[0]
	}
	if len(args) > 1 {
		r = args[1]
	}
	return fe("FUNCTION", name, l, r)
}

var operators = map[string]string{
	"+": "PLUS", "-": "MINUS", "*": "MULT", "/": "DIVIDE",
	"=": "EQUAL", "==": "EQUAL", "!=": "NOT_EQUAL", "<": "SMALLER_THAN", ">": "GREATER_THAN",
	"<=": "SMALLER_OR_EQUAL", ">=": "GREATER_OR_EQUAL", "e": "LOGICAL_AND", "ou": "LOGICAL_OR",
}

var sensors = map[string]string{
	"x": "OBJECT_X", "y": "OBJECT_Y", "direcao": "MOTION_DIRECTION", "tamanho": "OBJECT_SIZE",
	"transparencia": "OBJECT_TRANSPARENCY", "brilho": "OBJECT_BRIGHTNESS", "camada": "OBJECT_LAYER",
	"dedo_x": "FINGER_X", "dedo_y": "FINGER_Y", "tocando_tela": "FINGER_TOUCHED",
	"tocando_dedo": "COLLIDES_WITH_FINGER", "tocando_borda": "COLLIDES_WITH_EDGE",
	"largura_tela": "STAGE_WIDTH", "altura_tela": "STAGE_HEIGHT",
	"inclinacao_x": "X_INCLINATION", "inclinacao_y": "Y_INCLINATION",
	"numero_fantasia": "OBJECT_LOOK_NUMBER", "nome_fantasia": "OBJECT_LOOK_NAME",
}

var constants = map[string]string{"verdadeiro": "TRUE", "falso": "FALSE", "pi": "PI"}

var functions = map[string]struct {
	name string
	args int
}{
	"aleatorio": {"RAND", 2}, "abs": {"ABS", 1}, "arredonde": {"ROUND", 1}, "raiz": {"SQRT", 1},
	"seno": {"SIN", 1}, "cosseno": {"COS", 1}, "tangente": {"TAN", 1},
	"piso": {"FLOOR", 1}, "teto": {"CEIL", 1}, "minimo": {"MIN", 2}, "maximo": {"MAX", 2},
	"resto": {"MOD", 2}, "potencia": {"POWER", 2}, "juntar": {"JOIN", 2},
	"comprimento": {"LENGTH", 1}, "letra": {"LETTER", 2},
}

func (g *gen) findVar(name string) *node {
	k := norm(name)
	if v, ok := g.actor.vars[k]; ok {
		return v
	}
	return g.globals[k]
}

func (g *gen) findList(name string) *node {
	k := norm(name)
	if v, ok := g.actor.lists[k]; ok {
		return v
	}
	return g.glists[k]
}

func nodeName(v *node) string {
	if v.tag == "userList" {
		return v.kids[2].text
	}
	return v.kids[0].kids[0].kids[2].text
}

func (g *gen) listArg(e *Expr) *node {
	if e.Kind != "name" {
		fail(e.line, e.col, "aqui precisa ir o nome de uma lista")
	}
	l := g.findList(e.Val)
	if l == nil {
		fail(e.line, e.col, "a lista %q não existe. Crie com: lista %s", e.Val, e.Val)
	}
	return fe("USER_LIST", nodeName(l), nil, nil)
}

func (g *gen) formula(e *Expr) *node {
	switch e.Kind {
	case "num":
		return fe("NUMBER", e.Val, nil, nil)
	case "str":
		return fe("STRING", e.Val, nil, nil)
	case "paren":
		return fe("BRACKET", "", nil, g.formula(e.Args[0]))
	case "un":
		op := "MINUS"
		if e.Val == "nao" {
			op = "LOGICAL_NOT"
		}
		return fe("OPERATOR", op, nil, g.formula(e.Args[0]))
	case "bin":
		l, r := g.formula(e.Args[0]), g.formula(e.Args[1])
		switch e.Val {
		case "&":
			return fn("JOIN", l, r)
		case "%":
			return fn("MOD", l, r)
		case "^":
			return fn("POWER", l, r)
		}
		return fe("OPERATOR", operators[e.Val], l, r)
	case "name":
		k := norm(e.Val)
		if g.params[k] {
			for _, b := range g.actor.blocks {
				for _, p := range b.ast.Params {
					if norm(p) == k {
						return fe("USER_DEFINED_BRICK_INPUT", e.Val, nil, nil)
					}
				}
			}
		}
		if v := g.findVar(e.Val); v != nil {
			return fe("USER_VARIABLE", nodeName(v), nil, nil)
		}
		if l := g.findList(e.Val); l != nil {
			return fe("USER_LIST", nodeName(l), nil, nil)
		}
		if s, ok := sensors[k]; ok {
			return fe("SENSOR", s, nil, nil)
		}
		if c, ok := constants[k]; ok {
			return fn(c)
		}
		fail(e.line, e.col, "%q não existe. Se for uma variável, declare antes: variavel %s = 0", e.Val, e.Val)
	case "call":
		k := norm(e.Val)
		argc := func(n int) {
			if len(e.Args) != n {
				fail(e.line, e.col, "%s() recebe %d valor(es), você passou %d", e.Val, n, len(e.Args))
			}
		}
		switch k {
		case "tecla":
			argc(1)
			if e.Args[0].Kind != "str" {
				fail(e.line, e.col, `tecla() precisa de um texto fixo, ex: tecla("espaço")`)
			}
			key := norm(e.Args[0].Val)
			if !validKey(key) {
				fail(e.line, e.col, "tecla %q não existe. Use: espaço, cima, baixo, esquerda, direita, uma letra (a-z) ou um número (0-9)", e.Args[0].Val)
			}
			v := g.keyVar(key)
			return fe("OPERATOR", "EQUAL", fe("USER_VARIABLE", nodeName(v), nil, nil), fe("NUMBER", "1", nil, nil))
		case "tocando":
			argc(1)
			if e.Args[0].Kind != "str" {
				fail(e.line, e.col, `tocando() precisa do nome de um ator, ex: tocando("Bola")`)
			}
			for _, a := range g.scene.Actors {
				if a.Name == e.Args[0].Val {
					return fe("COLLISION_FORMULA", a.Name, nil, nil)
				}
			}
			fail(e.line, e.col, "não tem nenhum ator chamado %q nessa cena", e.Args[0].Val)
		case "item":
			argc(2)
			return fn("LIST_ITEM", g.formula(e.Args[0]), g.listArg(e.Args[1]))
		case "contem":
			argc(2)
			return fn("CONTAINS", g.listArg(e.Args[0]), g.formula(e.Args[1]))
		case "indice":
			argc(2)
			return fn("INDEX_OF_ITEM", g.formula(e.Args[1]), g.listArg(e.Args[0]))
		case "total":
			argc(1)
			return fn("NUMBER_OF_ITEMS", g.listArg(e.Args[0]))
		}
		f, ok := functions[k]
		if !ok {
			fail(e.line, e.col, "a função %s() não existe", e.Val)
		}
		argc(f.args)
		var args []*node
		for _, a := range e.Args {
			args = append(args, g.formula(a))
		}
		return fn(f.name, args...)
	}
	panic("expressão desconhecida: " + e.Kind)
}

func (g *gen) field(cat string, e *Expr) *node {
	f := g.formula(e)
	f.tag = "formula"
	f.attrs = [][2]string{{"category", cat}}
	return f
}

// ---------- blocos ----------

func (g *gen) brick(typ string, kids ...*node) *node {
	return el("brick", txt("brickId", g.uuid()), txt("commentedOut", "false")).add(kids...).attr("type", typ)
}

func (g *gen) fbrick(typ string, s *Stmt, cats ...string) *node {
	fl := el("formulaList")
	for i, c := range cats {
		fl.add(g.field(c, s.E[i]))
	}
	return g.brick(typ, fl)
}

var simple = map[string]string{
	"quique": "IfOnEdgeBounceBrick", "proxima": "NextLookBrick", "mostre": "ShowBrick", "esconda": "HideBrick",
	"limpeefeitos": "ClearGraphicEffectBrick", "frente": "ComeToFrontBrick", "paresons": "StopAllSoundsBrick",
	"sair": "ExitStageBrick", "clone": "CloneBrick", "apagueclone": "DeleteThisCloneBrick",
	"carimbe": "StampBrick", "canetaabaixe": "PenDownBrick", "canetalevante": "PenUpBrick",
	"canetalimpe": "ClearBackgroundBrick",
}

var withFormulas = map[string][]string{
	"mova":          {"MoveNStepsBrick", "STEPS"},
	"gireesq":       {"TurnLeftBrick", "TURN_LEFT_DEGREES"},
	"giredir":       {"TurnRightBrick", "TURN_RIGHT_DEGREES"},
	"vapara":        {"PlaceAtBrick", "X_POSITION", "Y_POSITION"},
	"deslize":       {"GlideToBrick", "X_DESTINATION", "Y_DESTINATION", "DURATION_IN_SECONDS"},
	"mudex":         {"ChangeXByNBrick", "X_POSITION_CHANGE"},
	"mudey":         {"ChangeYByNBrick", "Y_POSITION_CHANGE"},
	"mudetamanho":   {"ChangeSizeByNBrick", "SIZE_CHANGE"},
	"aponte":        {"PointInDirectionBrick", "DEGREES"},
	"vibre":         {"VibrationBrick", "VIBRATE_DURATION_IN_SECONDS"},
	"diga":          {"SayBubbleBrick", "STRING"},
	"digapor":       {"SayForBubbleBrick", "STRING", "DURATION_IN_SECONDS"},
	"pense":         {"ThinkBubbleBrick", "STRING"},
	"pensepor":      {"ThinkForBubbleBrick", "STRING", "DURATION_IN_SECONDS"},
	"fale":          {"SpeakBrick", "SPEAK"},
	"tamanho":       {"SetSizeToBrick", "SIZE"},
	"transparencia": {"SetTransparencyBrick", "TRANSPARENCY"},
	"brilho":        {"SetBrightnessBrick", "BRIGHTNESS"},
	"volume":        {"SetVolumeToBrick", "VOLUME"},
	"espere":        {"WaitBrick", "TIME_TO_WAIT_IN_SECONDS"},
	"espereate":     {"WaitUntilBrick", "IF_CONDITION"},
	"canetatamanho": {"SetPenSizeBrick", "PEN_SIZE"},
	"canetacor":     {"SetPenColorBrick", "PEN_COLOR_RED", "PEN_COLOR_GREEN", "PEN_COLOR_BLUE"},
}

func (g *gen) bricks(tag string, ss []*Stmt) *node {
	out := el(tag)
	for _, s := range ss {
		out.add(g.stmt(s))
	}
	return out
}

func (g *gen) stmt(s *Stmt) *node {
	if t, ok := simple[s.Op]; ok {
		return g.brick(t)
	}
	if w, ok := withFormulas[s.Op]; ok {
		return g.fbrick(w[0], s, w[1:]...)
	}
	needVar := func() *node {
		v := g.findVar(s.S)
		if v == nil {
			if g.params[norm(s.S)] {
				fail(s.line, s.col, "%q é um parâmetro do bloco, e o Pocket Code não deixa alterar parâmetro. Copie pra uma variável", s.S)
			}
			fail(s.line, s.col, "a variável %q não existe. Declare antes: variavel %s = 0", s.S, s.S)
		}
		return v
	}
	needList := func() *node {
		l := g.findList(s.S)
		if l == nil {
			fail(s.line, s.col, "a lista %q não existe. Crie com: lista %s", s.S, s.S)
		}
		return l
	}
	switch s.Op {
	case "=", "+=", "-=":
		k := norm(s.S)
		e := s.E[0]
		if s.Op == "-=" {
			e = &Expr{Kind: "un", Val: "-", Args: []*Expr{{Kind: "paren", Args: []*Expr{e}}}}
		}
		if (k == "x" || k == "y") && g.findVar(s.S) == nil {
			up := strings.ToUpper(k)
			if s.Op == "=" {
				return g.brick("Set"+up+"Brick", el("formulaList", g.field(up+"_POSITION", e)))
			}
			return g.brick("Change"+up+"ByNBrick", el("formulaList", g.field(up+"_POSITION_CHANGE", e)))
		}
		v := needVar()
		if s.Op == "=" {
			return g.brick("SetVariableBrick", el("formulaList", g.field("VARIABLE", e)), v)
		}
		return g.brick("ChangeVariableBrick", el("formulaList", g.field("VARIABLE_CHANGE", e)), v)
	case "mostrevar":
		return g.fbrick("ShowTextBrick", s, "X_POSITION", "Y_POSITION").add(needVar())
	case "escondavar":
		return g.brick("HideTextBrick", needVar())
	case "pergunte":
		return g.fbrick("AskBrick", s, "ASK_QUESTION").add(needVar())
	case "adicione":
		return g.fbrick("AddItemToUserListBrick", s, "LIST_ADD_ITEM").add(needList())
	case "apagueitem":
		return g.fbrick("DeleteItemOfUserListBrick", s, "LIST_DELETE_ITEM").add(needList())
	case "limpelista":
		return g.brick("ClearUserListBrick", el("formulaList"), needList())
	case "fantasia":
		return g.brick("SetLookBrick", g.look(g.actor, Ref{s.S, s.line, s.col}))
	case "fundo":
		return g.brick("SetBackgroundBrick", g.look(g.bg, Ref{s.S, s.line, s.col}))
	case "toque":
		return g.brick("PlaySoundBrick", g.sound(Ref{s.S, s.line, s.col}))
	case "toqueespere":
		return g.brick("PlaySoundAndWaitBrick", g.sound(Ref{s.S, s.line, s.col}))
	case "envie":
		return g.brick("BroadcastBrick", txt("broadcastMessage", s.S))
	case "envieespere":
		return g.brick("BroadcastWaitBrick", txt("broadcastMessage", s.S))
	case "cena", "reiniciecena":
		if !g.scenes[s.S] {
			fail(s.line, s.col, "a cena %q não existe", s.S)
		}
		if s.Op == "cena" {
			return g.brick("SceneTransitionBrick", txt("sceneForTransition", s.S))
		}
		return g.brick("SceneStartBrick", txt("sceneToStart", s.S))
	case "parescript":
		return g.brick("StopScriptBrick", txt("spinnerSelection", "0"))
	case "paretudo":
		return g.brick("StopScriptBrick", txt("spinnerSelection", "1"))
	case "pareoutros":
		return g.brick("StopScriptBrick", txt("spinnerSelection", "2"))
	case "sempre":
		return g.brick("ForeverBrick", g.bricks("loopBricks", s.Body))
	case "repita":
		return g.fbrick("RepeatBrick", s, "TIMES_TO_REPEAT").add(g.bricks("loopBricks", s.Body))
	case "repitaate":
		return g.fbrick("RepeatUntilBrick", s, "REPEAT_UNTIL_CONDITION").add(g.bricks("loopBricks", s.Body))
	case "se":
		if s.HasElse {
			b := g.fbrick("IfLogicBeginBrick", s, "IF_CONDITION")
			yes := g.bricks("ifBranchBricks", s.Body)
			return b.add(g.bricks("elseBranchBricks", s.Else), yes)
		}
		return g.fbrick("IfThenLogicBeginBrick", s, "IF_CONDITION").add(g.bricks("ifBranchBricks", s.Body))
	case "chamar":
		b, ok := g.actor.blocks[norm(s.S)]
		if !ok {
			fail(s.line, s.col, "o bloco %q não existe nesse ator. Crie com: bloco %s() { ... }", s.S, s.S)
		}
		if len(s.E) != len(b.ast.Params) {
			fail(s.line, s.col, "o bloco %s recebe %d valor(es), você passou %d", s.S, len(b.ast.Params), len(s.E))
		}
		fl := el("formulaList")
		for i, e := range s.E {
			f := g.field("", e)
			f.attrs = [][2]string{{"input", b.ast.Params[i]}}
			fl.add(f)
		}
		return g.brick("UserDefinedBrick", fl, txt("isCallingBrick", "true"), b.data, txt("userDefinedBrickID", b.id))
	}
	panic("comando desconhecido: " + s.Op)
}

// ---------- arquivos ----------

func (g *gen) asset(r Ref, folder string, exts ...string) string {
	name := r.Name
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || name == "" {
		fail(r.line, r.col, "use só o nome do arquivo (%q). Ele tem que estar na mesma pasta do .pc", name)
	}
	ok := false
	for _, e := range exts {
		ok = ok || strings.EqualFold(filepath.Ext(name), e)
	}
	if !ok {
		fail(r.line, r.col, "%q: formato não aceito aqui. Use %s", name, strings.Join(exts, ", "))
	}
	data, err := os.ReadFile(filepath.Join(g.dir, name))
	if err != nil {
		fail(r.line, r.col, "não achei o arquivo %q na mesma pasta do .pc", name)
	}
	file := fmt.Sprintf("%x_%s", md5.Sum(data), name)
	g.files[g.scene.Name+"/"+folder+"/"+file] = data
	return file
}

func (g *gen) look(a *actorCtx, r Ref) *node {
	if n, ok := a.looks[r.Name]; ok {
		return n
	}
	f := g.asset(r, "images", ".png", ".jpg", ".jpeg")
	n := el("look", txt("valid", "true"), txt("isWebRequest", "false")).
		attr("fileName", f).attr("name", strings.TrimSuffix(r.Name, filepath.Ext(r.Name)))
	a.looks[r.Name] = n
	return n
}

func (g *gen) sound(r Ref) *node {
	if n, ok := g.actor.sounds[r.Name]; ok {
		return n
	}
	f := g.asset(r, "sounds", ".mp3", ".wav", ".ogg", ".m4a")
	n := el("sound").attr("fileName", f).attr("name", strings.TrimSuffix(r.Name, filepath.Ext(r.Name)))
	g.actor.sounds[r.Name] = n
	return n
}

func (g *gen) generatedLook(name string, data []byte) *node {
	file := fmt.Sprintf("%x_%s.png", md5.Sum(data), "gerado")
	g.files[g.scene.Name+"/images/"+file] = data
	return el("look", txt("valid", "true"), txt("isWebRequest", "false")).attr("fileName", file).attr("name", name)
}

// ---------- scripts, atores, cenas ----------

func (g *gen) script(typ string, body *node, extra ...*node) *node {
	return el("script", body, txt("commentedOut", "false"), txt("scriptId", g.uuid())).add(extra...).
		attr("type", typ).attr("posX", "0.0").attr("posY", "0.0")
}

func (g *gen) declare(vars []*VarDecl, vm, lm map[string]*node) {
	for _, v := range vars {
		k := norm(v.Name)
		if vm[k] != nil || lm[k] != nil {
			fail(v.line, v.col, "%q foi declarado duas vezes", v.Name)
		}
		if v.List {
			lm[k] = g.newList(v.Name)
		} else {
			vm[k] = g.newVar(v.Name)
		}
	}
}

func inits(vars []*VarDecl) []*Stmt {
	var out []*Stmt
	for _, v := range vars {
		if v.Init != nil {
			out = append(out, &Stmt{Op: "=", S: v.Name, E: []*Expr{v.Init}, line: v.line, col: v.col})
		}
	}
	return out
}

func (g *gen) genActor(c *actorCtx, extraInit []*Stmt) *node {
	a := c.ast
	g.actor = c
	var looks []*node
	for _, r := range a.Images {
		looks = append(looks, g.look(c, r))
	}
	var sounds []*node
	for _, r := range a.Sounds {
		sounds = append(sounds, g.sound(r))
	}
	scripts := el("scriptList")
	init := append(append(append([]*Stmt{}, extraInit...), inits(a.Vars)...), a.Init...)
	if len(init) > 0 {
		scripts.add(g.script("StartScript", g.bricks("brickList", init)))
	}
	defs := el("userDefinedBrickList")
	for _, b := range a.Blocks {
		k := norm(b.Name)
		if c.blocks[k] != nil {
			fail(b.line, b.col, "o bloco %q foi definido duas vezes", b.Name)
		}
		data := el("userDefinedBrickDataList", el("userDefinedBrickLabel", txt("type", "LABEL"), txt("label", b.Name)))
		seen := map[string]bool{}
		for _, p := range b.Params {
			if seen[norm(p)] {
				fail(b.line, b.col, "parâmetro %q repetido", p)
			}
			seen[norm(p)] = true
			data.add(el("userDefinedBrickInput", txt("type", "INPUT"), el("input", txt("input", p))))
		}
		c.blocks[k] = &blockInfo{b, g.uuid(), data}
	}
	for _, b := range a.Blocks {
		info := c.blocks[norm(b.Name)]
		g.params = map[string]bool{}
		inputs := el("userDefinedBrickInputs")
		for _, p := range b.Params {
			g.params[norm(p)] = true
			inputs.add(g.newVar(p))
		}
		scripts.add(g.script("UserDefinedScript", g.bricks("brickList", b.Body),
			txt("userDefinedBrickID", info.id), inputs, txt("screenRefresh", "true")))
		g.params = nil
		defs.add(g.brick("UserDefinedBrick", el("formulaList"), txt("isCallingBrick", "false"), info.data, txt("userDefinedBrickID", info.id)))
	}
	for _, s := range a.Scripts {
		switch s.Kind {
		case "inicio":
			scripts.add(g.script("StartScript", g.bricks("brickList", s.Body)))
		case "sempre":
			scripts.add(g.script("StartScript", el("brickList", g.brick("ForeverBrick", g.bricks("loopBricks", s.Body)))))
		case "toque":
			scripts.add(g.script("WhenScript", g.bricks("brickList", s.Body)))
		case "tela":
			scripts.add(g.script("WhenTouchDownScript", g.bricks("brickList", s.Body)))
		case "clone":
			scripts.add(g.script("WhenClonedScript", g.bricks("brickList", s.Body)))
		case "receber":
			scripts.add(g.script("BroadcastScript", g.bricks("brickList", s.Body), txt("receivedMessage", s.Msg)))
		case "quando":
			scripts.add(g.script("WhenConditionScript", g.bricks("brickList", s.Body), el("formulaMap", g.field("IF_CONDITION", s.Cond))))
		}
	}
	// ator sem imagem ganha uma bolinha, senão ele ficaria invisível
	if len(c.looks) == 0 && !a.Background {
		looks = append(looks, g.generatedLook("padrao", ballPNG(a.Name)))
	}
	// imagens citadas só dentro dos scripts também entram na lista
	listed := map[*node]bool{}
	for _, l := range looks {
		listed[l] = true
	}
	for _, name := range sortedKeys(c.looks) {
		if !listed[c.looks[name]] {
			looks = append(looks, c.looks[name])
		}
	}
	listed = map[*node]bool{}
	for _, s := range sounds {
		listed[s] = true
	}
	for _, name := range sortedKeys(c.sounds) {
		if !listed[c.sounds[name]] {
			sounds = append(sounds, c.sounds[name])
		}
	}
	uv, ul := el("userVariables"), el("userLists")
	for _, v := range a.Vars {
		if v.List {
			ul.add(c.lists[norm(v.Name)])
		} else {
			uv.add(c.vars[norm(v.Name)])
		}
	}
	return el("object",
		el("lookList", looks...), el("soundList", sounds...), scripts, el("nfcTagList"), uv, ul, defs,
	).attr("type", "Sprite").attr("name", a.Name)
}

func newCtx(a *Actor) *actorCtx {
	return &actorCtx{a, map[string]*node{}, map[string]*node{}, map[string]*node{}, map[string]*node{}, map[string]*blockInfo{}}
}

func (g *gen) genScene(s *Scene, first bool, globalInit []*Stmt) *node {
	g.scene, g.keys = s, nil
	var bgAST *Actor
	var rest []*Actor
	names := map[string]bool{}
	for _, a := range s.Actors {
		if names[a.Name] || a.Name == "" {
			fail(a.line, a.col, "nome de ator vazio ou repetido na mesma cena: %q", a.Name)
		}
		names[a.Name] = true
		if a.Background {
			bgAST = a
		} else {
			rest = append(rest, a)
		}
	}
	if bgAST == nil {
		if names["Fundo"] {
			fail(s.line, s.col, `o nome "Fundo" é reservado pro fundo da cena`)
		}
		bgAST = &Actor{Ref: Ref{Name: "Fundo"}, Background: true}
	}
	all := []*actorCtx{newCtx(bgAST)}
	for _, a := range rest {
		all = append(all, newCtx(a))
	}
	g.bg = all[0]
	for _, c := range all {
		g.declare(c.ast.Vars, c.vars, c.lists)
	}
	// imagens do fundo entram antes, na ordem em que foram declaradas
	for _, r := range bgAST.Images {
		g.look(g.bg, r)
	}
	// o fundo é gerado por último porque outros atores podem adicionar imagens nele
	objs := make([]*node, len(all))
	for i := len(all) - 1; i >= 0; i-- {
		var extra []*Stmt
		if i == 0 && first {
			extra = globalInit
		}
		objs[i] = g.genActor(all[i], extra)
	}
	list := el("objectList", objs...)
	for i, k := range g.keys {
		list.add(g.keyButton(k, i))
	}
	return el("scene", txt("name", s.Name), list)
}

func compile(p *Program, dir string) (xml string, files map[string][]byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(compileError); ok {
				err = e
				return
			}
			panic(r)
		}
	}()
	g := &gen{landscape: p.Landscape, dir: dir, seed: p.Name, files: map[string][]byte{}, globals: map[string]*node{}, glists: map[string]*node{}, scenes: map[string]bool{}}
	for _, s := range p.Scenes {
		if g.scenes[s.Name] || s.Name == "" || strings.ContainsAny(s.Name, `/\:`) || s.Name == "." || s.Name == ".." {
			fail(s.line, s.col, "nome de cena inválido ou repetido: %q", s.Name)
		}
		g.scenes[s.Name] = true
	}
	g.declare(p.Vars, g.globals, g.glists)
	w, h := p.Width, p.Height
	if w == 0 {
		w, h = 1080, 1920
		if p.Landscape {
			w, h = h, w
		}
	}
	header := el("header",
		txt("applicationBuildName", ""), txt("applicationBuildNumber", "0"), txt("applicationBuildType", "release"),
		txt("applicationName", "Pocket Code"), txt("applicationVersion", "1.0.0"),
		txt("catrobatLanguageVersion", languageVersion), txt("dateTimeUpload", ""), txt("description", p.Desc),
		txt("deviceName", "PocketLang"), txt("isCastProject", "false"), txt("landscapeMode", strconv.FormatBool(p.Landscape)),
		txt("listeningLanguageTag", ""), txt("mediaLicense", ""), txt("notesAndCredits", "Feito com a linguagem PocketLang (projeto de fã)"),
		txt("platform", "Android"), txt("platformVersion", "28"), txt("programLicense", ""), txt("programName", p.Name),
		txt("remixOf", ""), txt("scenesEnabled", "true"), txt("screenHeight", strconv.Itoa(h)), txt("screenMode", "STRETCH"),
		txt("screenWidth", strconv.Itoa(w)), txt("tags", ""), txt("url", ""), txt("userHandle", ""),
	)
	scenes := el("scenes")
	for i, s := range p.Scenes {
		scenes.add(g.genScene(s, i == 0, inits(p.Vars)))
	}
	pv, pl := el("programVariableList"), el("programListOfLists")
	for _, k := range sortedKeys(g.globals) {
		pv.add(g.globals[k])
	}
	for _, k := range sortedKeys(g.glists) {
		pl.add(g.glists[k])
	}
	root := el("program", header, el("settings"), scenes, pv, pl, el("programMultiplayerVariableList"))
	for _, s := range p.Scenes {
		for _, f := range []string{"images", "sounds"} {
			g.files[s.Name+"/"+f+"/.nomedia"] = nil
		}
	}
	return render(root), g.files, nil
}
