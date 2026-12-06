package engine

type Stmt interface{ stmtNode() }
type Expr interface{ exprNode() }

type Program struct{ Statements []Stmt }
type BlockStmt struct{ Statements []Stmt }

func (BlockStmt) stmtNode() {}

type ExprStmt struct{ Expr Expr }

func (ExprStmt) stmtNode() {}

type LetStmt struct {
	Name  string
	Value Expr
}

func (LetStmt) stmtNode() {}

type AssignStmt struct {
	Target   Expr
	Operator TokenKind
	Value    Expr
}

func (AssignStmt) stmtNode() {}

type IfStmt struct {
	Cond Expr
	Then *BlockStmt
	Else *BlockStmt
}

func (IfStmt) stmtNode() {}

type ForStmt struct {
	Name      string
	ValueName string
	Start     Expr
	End       Expr
	Iterable  Expr
	Body      *BlockStmt
}

func (ForStmt) stmtNode() {}

type WhileStmt struct {
	Cond Expr
	Body *BlockStmt
}

func (WhileStmt) stmtNode() {}

type BreakStmt struct{}

func (BreakStmt) stmtNode() {}

type ContinueStmt struct{}

func (ContinueStmt) stmtNode() {}

type ThrowStmt struct {
	Value Expr
}

func (ThrowStmt) stmtNode() {}

type TryStmt struct {
	Body      *BlockStmt
	CatchName string
	CatchBody *BlockStmt
	Finally   *BlockStmt
}

func (TryStmt) stmtNode() {}

type ReturnStmt struct{ Value Expr }

func (ReturnStmt) stmtNode() {}

type FunctionStmt struct {
	Name     string
	Params   []Parameter
	Body     *BlockStmt
	Position SourcePosition
}

func (FunctionStmt) stmtNode() {}

type Parameter struct {
	Name     string
	Default  Expr
	Position SourcePosition
}

type ImportBinding struct {
	Exported string
	Local    string
}

type ImportStmt struct {
	Bindings  []ImportBinding
	Namespace string
	Source    string
}

func (ImportStmt) stmtNode() {}

type ExportStmt struct {
	Declaration Stmt
}

func (ExportStmt) stmtNode() {}

type LiteralExpr struct{ Value interface{} }

func (LiteralExpr) exprNode() {}

type VariableExpr struct{ Name string }

func (VariableExpr) exprNode() {}

type ArrayExpr struct{ Items []Expr }

func (ArrayExpr) exprNode() {}

type ObjectExpr struct{ Entries []ObjectEntry }

func (ObjectExpr) exprNode() {}

type ObjectEntry struct {
	Key   string
	Value Expr
}

type IndexExpr struct {
	Object Expr
	Index  Expr
}

func (IndexExpr) exprNode() {}

type UnaryExpr struct {
	Op    TokenKind
	Right Expr
}

func (UnaryExpr) exprNode() {}

type BinaryExpr struct {
	Left  Expr
	Op    TokenKind
	Right Expr
}

func (BinaryExpr) exprNode() {}

type TemplateExpr struct {
	Parts []TemplatePart
}

func (TemplateExpr) exprNode() {}

type TemplatePart struct {
	Text       string
	Expression Expr
}

type CallExpr struct {
	Callee Expr
	Args   []Expr
}

func (CallExpr) exprNode() {}

type FunctionExpr struct {
	Params   []Parameter
	Body     *BlockStmt
	Position SourcePosition
}

func (FunctionExpr) exprNode() {}

type PropertyExpr struct {
	Object Expr
	Name   string
}

func (PropertyExpr) exprNode() {}
