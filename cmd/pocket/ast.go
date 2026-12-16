package main

type Expr struct {
	Kind      string // num str name call bin un paren
	Val       string
	Args      []*Expr
	line, col int
}

type Stmt struct {
	Op         string
	E          []*Expr
	S          string // nome / texto literal
	Body, Else []*Stmt
	HasElse    bool
	line, col  int
}

type Ref struct {
	Name      string
	line, col int
}

type VarDecl struct {
	Ref
	List bool
	Init *Expr
}

type Script struct {
	Kind string // inicio toque tela receber clone quando sempre
	Msg  string
	Cond *Expr
	Body []*Stmt
}

type Block struct {
	Ref
	Params []string
	Body   []*Stmt
}

type Actor struct {
	Ref
	Background     bool
	Images, Sounds []Ref
	Vars           []*VarDecl
	Init           []*Stmt
	Scripts        []*Script
	Blocks         []*Block
}

type Scene struct {
	Ref
	Actors []*Actor
}

type Program struct {
	Name, Desc    string
	Width, Height int
	Landscape     bool
	Vars          []*VarDecl
	Scenes        []*Scene
}
