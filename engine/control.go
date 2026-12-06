package engine

type BreakSignal struct {
	Position SourcePosition
}

type ContinueSignal struct {
	Position SourcePosition
}

type ThrowSignal struct {
	Value    interface{}
	Position SourcePosition
	Stack    []CallFrame
}

type programExitSignal struct {
	code int
}
