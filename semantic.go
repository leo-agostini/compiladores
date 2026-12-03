package main

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
)

const (
	TypeInt    = "int"
	TypeString = "string"
	TypeFloat  = "float"
	TypeBool   = "bool"
	TypeVoid   = "void"
	// expressao que ja falhou. Quem esta acima nao gera outro erro de tipo.
	TypeError = "error"
)

// variavel, parametro e funcao dividem o nome. Params so na funcao.
type Symbol struct {
	Name string
	// "var", "param" ou "func".
	Kind   string
	Type   string
	Params []string
	// rotulo do escopo onde foi declarado: global, local (f), aninhado (f).
	Scope  string
	Line   int
	Column int
}

// parent e o escopo de fora. Duplicata so no mapa local.
type SymbolTable struct {
	symbols map[string]Symbol
	parent  *SymbolTable
	scope   string
}

func newSymbolTable(parent *SymbolTable, scope string) *SymbolTable {
	return &SymbolTable{
		symbols: make(map[string]Symbol),
		parent:  parent,
		scope:   scope,
	}
}

func (table *SymbolTable) Define(name string, symbol Symbol) {
	table.symbols[name] = symbol
}

func (table *SymbolTable) Resolve(name string) (Symbol, bool) {
	if symbol, exists := table.symbols[name]; exists {
		return symbol, true
	}
	if table.parent != nil {
		return table.parent.Resolve(name)
	}
	return Symbol{}, false
}

type SemanticAnalyzer struct {
	current    *SymbolTable
	returnType string
	// funcao em analise, para rotular os escopos de dentro dela.
	functionName string
	// break so vale dentro de for/while.
	loopDepth int
	errors    []semanticError
	// todo simbolo inserido, inclusive os de escopos ja fechados.
	declared []Symbol
}

// posicao fora do texto, para ordenar a saida por linha.
type semanticError struct {
	line   int
	column int
	text   string
}

func newSemanticAnalyzer() *SemanticAnalyzer {
	return &SemanticAnalyzer{current: newSymbolTable(nil, "global")}
}

// devolve a tabela (ordem do fonte) e os erros (ordem de linha).
func Analyze(root Node) ([]Symbol, []string) {
	analyzer := newSemanticAnalyzer()
	analyzer.analyze(root)
	// funcao entra antes do resto do escopo; a tabela volta para a ordem do fonte.
	sort.SliceStable(analyzer.declared, func(left, right int) bool {
		if analyzer.declared[left].Line != analyzer.declared[right].Line {
			return analyzer.declared[left].Line < analyzer.declared[right].Line
		}
		return analyzer.declared[left].Column < analyzer.declared[right].Column
	})
	sort.SliceStable(analyzer.errors, func(left, right int) bool {
		if analyzer.errors[left].line != analyzer.errors[right].line {
			return analyzer.errors[left].line < analyzer.errors[right].line
		}
		return analyzer.errors[left].column < analyzer.errors[right].column
	})
	messages := make([]string, len(analyzer.errors))
	for index, item := range analyzer.errors {
		if item.line > 0 {
			messages[index] = fmt.Sprintf("linha %d, col %d: %s", item.line, item.column, item.text)
			continue
		}
		messages[index] = item.text
	}
	return analyzer.declared, messages
}

// uma linha por simbolo: nome, categoria, tipo, escopo e posicao.
func FormatSymbols(symbols []Symbol) string {
	var builder strings.Builder
	writer := tabwriter.NewWriter(&builder, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "NOME\tCATEGORIA\tTIPO\tESCOPO\tPOSICAO")
	for _, symbol := range symbols {
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%d:%d\n", symbol.Name, kindLabel(symbol.Kind), typeLabel(symbol), symbol.Scope, symbol.Line, symbol.Column)
	}
	writer.Flush()
	return builder.String()
}

func kindLabel(kind string) string {
	switch kind {
	case "func":
		return "funcao"
	case "param":
		return "parametro"
	}
	return "variavel"
}

// funcao mostra a assinatura: int(int, float).
func typeLabel(symbol Symbol) string {
	if symbol.Kind != "func" {
		return symbol.Type
	}
	return symbol.Type + "(" + strings.Join(symbol.Params, ", ") + ")"
}

func (analyzer *SemanticAnalyzer) errorAt(line, column int, format string, arguments ...any) {
	analyzer.errors = append(analyzer.errors, semanticError{line: line, column: column, text: fmt.Sprintf(format, arguments...)})
}

// insere no escopo atual e guarda uma copia para a tabela impressa.
func (analyzer *SemanticAnalyzer) defineSymbol(symbol Symbol) {
	symbol.Scope = analyzer.current.scope
	analyzer.current.Define(symbol.Name, symbol)
	analyzer.declared = append(analyzer.declared, symbol)
}

// mensagem de duplicata aponta onde o nome ja estava.
func (analyzer *SemanticAnalyzer) duplicate(line, column int, previous Symbol, format string, name string) {
	analyzer.errorAt(line, column, format+" (linha %d)", name, previous.Line)
}

func (analyzer *SemanticAnalyzer) enterScope(scope string) {
	analyzer.current = newSymbolTable(analyzer.current, scope)
}

// bloco, for: aninhado dentro da funcao atual, ou do global.
func (analyzer *SemanticAnalyzer) nestedScope() string {
	if analyzer.functionName == "" {
		return "aninhado"
	}
	return "aninhado (" + analyzer.functionName + ")"
}

func (analyzer *SemanticAnalyzer) leaveScope() {
	if analyzer.current != nil && analyzer.current.parent != nil {
		analyzer.current = analyzer.current.parent
	}
}

// assinatura antes do corpo, para recursao e chamada adiantada.
func (analyzer *SemanticAnalyzer) declareFunctions(declarations []Node) {
	for _, declaration := range declarations {
		functionNode, isFunction := declaration.(*FuncDecl)
		if !isFunction || functionNode.Name == "" {
			continue
		}
		if previous, exists := analyzer.current.symbols[functionNode.Name]; exists {
			analyzer.duplicate(functionNode.Line, functionNode.Column, previous, "'%s' ja foi declarado neste escopo", functionNode.Name)
			continue
		}
		returnType := functionNode.Return
		if returnType == "" {
			returnType = TypeVoid
		}
		parameters := make([]string, len(functionNode.Params))
		for index, parameter := range functionNode.Params {
			parameters[index] = TypeError
			if parameter != nil && parameter.Type != "" && parameter.Type != TypeVoid {
				parameters[index] = parameter.Type
			}
		}
		analyzer.defineSymbol(Symbol{Name: functionNode.Name, Kind: "func", Type: returnType, Params: parameters, Line: functionNode.Line, Column: functionNode.Column})
	}
}

func (analyzer *SemanticAnalyzer) analyze(node Node) string {
	if node == nil {
		return TypeVoid
	}
	switch node := node.(type) {
	case *Program:
		analyzer.declareFunctions(node.Decls)
		for _, declaration := range node.Decls {
			analyzer.analyze(declaration)
		}
	case *Block:
		analyzer.enterScope(analyzer.nestedScope())
		analyzer.declareFunctions(node.Decls)
		for _, declaration := range node.Decls {
			analyzer.analyze(declaration)
		}
		analyzer.leaveScope()
	case *FuncDecl:
		analyzer.analyzeFunction(node)
	case *VarDecl:
		analyzer.analyzeVariable(node)
	case *IfStmt:
		analyzer.expectBoolean(node.Cond, "if")
		analyzer.analyze(node.Then)
		for _, elseIf := range node.ElseIfs {
			analyzer.expectBoolean(elseIf.Cond, "else if")
			analyzer.analyze(elseIf.Then)
		}
		analyzer.analyze(node.Else)
	case *ForStmt:
		// a variavel do init morre no fim do for.
		analyzer.enterScope(analyzer.nestedScope())
		analyzer.analyze(node.Init)
		if node.Cond != nil {
			analyzer.expectBoolean(node.Cond, "for")
		}
		analyzer.analyze(node.Post)
		analyzer.loopDepth++
		analyzer.analyze(node.Body)
		analyzer.loopDepth--
		analyzer.leaveScope()
	case *WhileStmt:
		analyzer.expectBoolean(node.Cond, "while")
		analyzer.loopDepth++
		analyzer.analyze(node.Body)
		analyzer.loopDepth--
	case *ReturnStmt:
		analyzer.analyzeReturn(node)
	case *BreakStmt:
		if analyzer.loopDepth == 0 {
			analyzer.errorAt(node.Line, node.Column, "break fora de laco")
		}
	case *PrintStmt:
		analyzer.analyzeArguments(node.Args)
	case *InputStmt:
		analyzer.analyzeArguments(node.Args)
	case *ExprStmt:
		analyzer.analyze(node.Expr)
	case *Assign:
		return analyzer.analyzeAssign(node)
	case *Binary:
		return analyzer.analyzeBinary(node)
	case *Unary:
		return analyzer.analyzeUnary(node)
	case *Call:
		return analyzer.analyzeCall(node)
	case *Ident:
		return analyzer.analyzeIdentifier(node)
	case *Literal:
		if node.Kind == "" {
			return TypeError
		}
		return node.Kind
	}
	return TypeVoid
}

func (analyzer *SemanticAnalyzer) analyzeFunction(node *FuncDecl) {
	returnType := node.Return
	if returnType == "" {
		returnType = TypeVoid
	}
	previousReturn, previousName := analyzer.returnType, analyzer.functionName
	analyzer.returnType, analyzer.functionName = returnType, node.Name
	analyzer.enterScope("local (" + node.Name + ")")
	for _, parameter := range node.Params {
		analyzer.defineParameter(parameter)
	}
	// mesmo escopo dos parametros, senao o nome repetido sombreia.
	if node.Body != nil {
		analyzer.declareFunctions(node.Body.Decls)
		for _, declaration := range node.Body.Decls {
			analyzer.analyze(declaration)
		}
	}
	analyzer.leaveScope()
	analyzer.returnType, analyzer.functionName = previousReturn, previousName
}

func (analyzer *SemanticAnalyzer) defineParameter(parameter *Param) {
	if parameter == nil || parameter.Name == "" {
		return
	}
	if previous, exists := analyzer.current.symbols[parameter.Name]; exists {
		analyzer.duplicate(parameter.Line, parameter.Column, previous, "parametro '%s' repetido", parameter.Name)
		return
	}
	parameterType := parameter.Type
	if parameterType == "" || parameterType == TypeVoid {
		analyzer.errorAt(parameter.Line, parameter.Column, "parametro '%s' nao pode ser void", parameter.Name)
		parameterType = TypeError
	}
	analyzer.defineSymbol(Symbol{Name: parameter.Name, Kind: "param", Type: parameterType, Line: parameter.Line, Column: parameter.Column})
}

func (analyzer *SemanticAnalyzer) analyzeVariable(node *VarDecl) {
	var initType string
	if node.Init != nil {
		initType = analyzer.analyzeAsValue(node.Init)
	}
	if node.Name == "" {
		return
	}
	if previous, exists := analyzer.current.symbols[node.Name]; exists {
		analyzer.duplicate(node.Line, node.Column, previous, "'%s' ja foi declarado neste escopo", node.Name)
		return
	}
	symbol := Symbol{Name: node.Name, Kind: "var", Type: node.Type, Line: node.Line, Column: node.Column}
	if symbol.Type == "" || symbol.Type == TypeVoid {
		analyzer.errorAt(node.Line, node.Column, "variavel '%s' nao pode ser void", node.Name)
		symbol.Type = TypeError
		analyzer.defineSymbol(symbol)
		return
	}
	if node.Init != nil && !assignable(symbol.Type, initType) {
		analyzer.errorAt(node.Line, node.Column, "tipos incompativeis na declaracao de '%s': esperado %s, encontrado %s", node.Name, symbol.Type, initType)
	}
	analyzer.defineSymbol(symbol)
}

func (analyzer *SemanticAnalyzer) analyzeReturn(node *ReturnStmt) {
	if analyzer.returnType == "" {
		analyzer.errorAt(node.Line, node.Column, "return fora de funcao")
		if node.Value != nil {
			analyzer.analyzeAsValue(node.Value)
		}
		return
	}
	if analyzer.returnType == TypeVoid {
		if node.Value != nil {
			analyzer.errorAt(node.Line, node.Column, "return com valor em funcao void")
			analyzer.analyzeAsValue(node.Value)
		}
		return
	}
	if node.Value == nil {
		analyzer.errorAt(node.Line, node.Column, "return sem valor em funcao %s", analyzer.returnType)
		return
	}
	foundType := analyzer.analyzeAsValue(node.Value)
	if !assignable(analyzer.returnType, foundType) {
		analyzer.errorAt(node.Line, node.Column, "return incompativel: esperado %s, encontrado %s", analyzer.returnType, foundType)
	}
}

func (analyzer *SemanticAnalyzer) analyzeAssign(node *Assign) string {
	valueType := TypeError
	if node.Value != nil {
		valueType = analyzer.analyzeAsValue(node.Value)
	}
	symbol, found := analyzer.current.Resolve(node.Name)
	if !found {
		analyzer.errorAt(node.Line, node.Column, "variavel '%s' nao declarada", node.Name)
		return TypeError
	}
	if symbol.Kind == "func" {
		analyzer.errorAt(node.Line, node.Column, "'%s' e uma funcao; chame com '%s(...)'", node.Name, node.Name)
		return TypeError
	}
	if !assignable(symbol.Type, valueType) {
		analyzer.errorAt(node.Line, node.Column, "tipos incompativeis na atribuicao de '%s': esperado %s, encontrado %s", node.Name, symbol.Type, valueType)
	}
	return symbol.Type
}

func (analyzer *SemanticAnalyzer) analyzeIdentifier(node *Ident) string {
	symbol, found := analyzer.current.Resolve(node.Name)
	if !found {
		analyzer.errorAt(node.Line, node.Column, "variavel '%s' nao declarada", node.Name)
		return TypeError
	}
	if symbol.Kind == "func" {
		analyzer.errorAt(node.Line, node.Column, "'%s' e uma funcao; chame com '%s(...)'", node.Name, node.Name)
		return TypeError
	}
	return symbol.Type
}

func (analyzer *SemanticAnalyzer) analyzeUnary(node *Unary) string {
	exprType := analyzer.analyzeAsValue(node.Expr)
	if exprType == TypeError {
		return TypeError
	}
	if !isNumeric(exprType) {
		analyzer.errorAt(node.Line, node.Column, "operador '%s' invalido para %s", node.Op, exprType)
		return TypeError
	}
	return exprType
}

func (analyzer *SemanticAnalyzer) analyzeBinary(node *Binary) string {
	left := analyzer.analyzeAsValue(node.Left)
	right := analyzer.analyzeAsValue(node.Right)
	if left == TypeError || right == TypeError {
		return TypeError
	}
	switch node.Op {
	case "+", "-", "*", "/":
		if bothNumeric(left, right) {
			return numericResult(left, right)
		}
	case "==", "!=":
		if left == right || bothNumeric(left, right) {
			return TypeBool
		}
	case "<", ">", "<=", ">=":
		if bothNumeric(left, right) {
			return TypeBool
		}
	default:
		analyzer.errorAt(node.Line, node.Column, "operador '%s' desconhecido", node.Op)
		return TypeError
	}
	analyzer.errorAt(node.Line, node.Column, "operacao '%s' invalida entre %s e %s", node.Op, left, right)
	return TypeError
}

func (analyzer *SemanticAnalyzer) analyzeCall(node *Call) string {
	// reservada, nao entra na tabela. input devolve string.
	if isPrintName(node.Name) {
		analyzer.analyzeArguments(node.Args)
		return TypeVoid
	}
	if isInputName(node.Name) {
		analyzer.analyzeArguments(node.Args)
		return TypeString
	}
	symbol, found := analyzer.current.Resolve(node.Name)
	if !found {
		analyzer.errorAt(node.Line, node.Column, "funcao '%s' nao declarada", node.Name)
		analyzer.analyzeArguments(node.Args)
		return TypeError
	}
	if symbol.Kind != "func" {
		analyzer.errorAt(node.Line, node.Column, "'%s' nao e uma funcao", node.Name)
		analyzer.analyzeArguments(node.Args)
		return TypeError
	}
	for index, argument := range node.Args {
		foundType := analyzer.analyzeAsValue(argument)
		if index < len(symbol.Params) && !assignable(symbol.Params[index], foundType) {
			analyzer.errorAt(node.Line, node.Column, "chamada de '%s': argumento %d esperado %s, encontrado %s", node.Name, index+1, symbol.Params[index], foundType)
		}
	}
	if len(node.Args) != len(symbol.Params) {
		analyzer.errorAt(node.Line, node.Column, "chamada de '%s': esperado %d argumento(s), encontrado %d", node.Name, len(symbol.Params), len(node.Args))
	}
	return symbol.Type
}

// void lido como valor. O comando "avisar();" nao passa aqui.
func (analyzer *SemanticAnalyzer) analyzeAsValue(node Node) string {
	if node == nil {
		return TypeError
	}
	exprType := analyzer.analyze(node)
	if exprType == TypeVoid {
		line, column := positionOf(node)
		analyzer.errorAt(line, column, "expressao void nao pode ser usada como valor")
		return TypeError
	}
	return exprType
}

func (analyzer *SemanticAnalyzer) analyzeArguments(arguments []Node) {
	for _, argument := range arguments {
		analyzer.analyzeAsValue(argument)
	}
}

func (analyzer *SemanticAnalyzer) expectBoolean(node Node, where string) {
	if node == nil {
		return
	}
	exprType := analyzer.analyzeAsValue(node)
	if exprType == TypeError || exprType == TypeBool {
		return
	}
	line, column := positionOf(node)
	analyzer.errorAt(line, column, "condicao do %s deve ser bool, encontrado %s", where, exprType)
}

func positionOf(node Node) (int, int) {
	if node == nil {
		return 0, 0
	}
	if positioned, hasPosition := node.(interface{ Position() (int, int) }); hasPosition {
		return positioned.Position()
	}
	return 0, 0
}

// int cabe em float. Float em int continua erro.
func assignable(destination, source string) bool {
	if destination == TypeError || source == TypeError {
		return true
	}
	if destination == source {
		return true
	}
	return destination == TypeFloat && source == TypeInt
}

func isNumeric(exprType string) bool {
	return exprType == TypeInt || exprType == TypeFloat
}

func bothNumeric(left, right string) bool {
	return isNumeric(left) && isNumeric(right)
}

func numericResult(left, right string) string {
	if left == TypeFloat || right == TypeFloat {
		return TypeFloat
	}
	return TypeInt
}

func isPrintName(name string) bool {
	return name == "print" || name == "bater_ponto"
}

func isInputName(name string) bool {
	return name == "input" || name == "reclamacao"
}
