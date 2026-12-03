package main

import (
	"fmt"
	"strings"
)

// codigo de tres enderecos, no formato da aula:
//
//	t1 = a + b
//	t2 = t1 * c
//	d = t2
//
// cada linha faz uma coisa so. O nome t1, t2, ... guarda o resultado
// do passo anterior. Variavel do fonte continua com o nome do fonte.
//
// a arvore e percorrida em pos-ordem: primeiro os filhos, depois a
// operacao que usa esses filhos. Atribuicao e diferente: calcula o
// lado direito e so entao copia para o destino.

type TACGenerator struct {
	instructions []string
	// conta t1, t2, t3... um por operacao.
	nextTemporary int
	// conta os rotulos de salto (fim_caso_1, inicio_plantao_2, ...).
	nextLabel int
	// o break salta para o fim do laco mais de dentro.
	loopEndLabels []string
}

func newTACGenerator() *TACGenerator {
	return &TACGenerator{}
}

// devolve o programa inteiro, uma instrucao por linha.
func GenerateTAC(root Node) string {
	generator := newTACGenerator()
	generator.generate(root)
	if len(generator.instructions) == 0 {
		return ""
	}
	return strings.Join(generator.instructions, "\n") + "\n"
}

func (generator *TACGenerator) emitLine(line string) {
	generator.instructions = append(generator.instructions, line)
}

func (generator *TACGenerator) newTemporary() string {
	generator.nextTemporary++
	return fmt.Sprintf("t%d", generator.nextTemporary)
}

// o numero e da criacao do nome. Um goto pode citar o rotulo
// antes da linha em que ele aparece.
func (generator *TACGenerator) newLabel(purpose string) string {
	generator.nextLabel++
	return fmt.Sprintf("%s_%d", purpose, generator.nextLabel)
}

func (generator *TACGenerator) emitCopy(destination, source string) {
	if destination == "" || source == "" {
		return
	}
	generator.emitLine(destination + " = " + source)
}

// generate caminha por declaracao e comando. Expressao que produz
// valor passa por generateExpression.
func (generator *TACGenerator) generate(node Node) {
	if node == nil {
		return
	}
	switch node := node.(type) {
	case *Program:
		for _, declaration := range node.Decls {
			generator.generate(declaration)
		}
	case *Block:
		for _, declaration := range node.Decls {
			generator.generate(declaration)
		}
	case *FuncDecl:
		if len(generator.instructions) > 0 {
			generator.emitLine("")
		}
		generator.emitLine(node.Name + ":")
		generator.generate(node.Body)
	case *VarDecl:
		// sem "=", nao ha operacao. O nome so passa a existir.
		if node.Init == nil {
			return
		}
		generator.emitCopy(node.Name, generator.generateExpression(node.Init))
	case *IfStmt:
		generator.generateIf(node)
	case *WhileStmt:
		generator.generateWhile(node)
	case *ForStmt:
		generator.generateFor(node)
	case *ReturnStmt:
		if node.Value == nil {
			generator.emitLine("return")
			return
		}
		generator.emitLine("return " + generator.generateExpression(node.Value))
	case *BreakStmt:
		if len(generator.loopEndLabels) == 0 {
			return
		}
		endLabel := generator.loopEndLabels[len(generator.loopEndLabels)-1]
		generator.emitLine("goto " + endLabel)
	case *PrintStmt:
		generator.generateCallWithoutResult("print", node.Args)
	case *InputStmt:
		generator.generateCallWithoutResult("input", node.Args)
	case *ExprStmt:
		generator.generateAsStatement(node.Expr)
	default:
		generator.generateAsStatement(node)
	}
}

// generateAsStatement calcula a expressao e descarta o valor.
// chamada solta nao ganha temporario: o retorno ninguem usa.
func (generator *TACGenerator) generateAsStatement(node Node) {
	if callNode, isCall := node.(*Call); isCall {
		generator.generateCall(callNode, false)
		return
	}
	generator.generateExpression(node)
}

// generateExpression devolve o nome do resultado: variavel, constante ou tN.
func (generator *TACGenerator) generateExpression(node Node) string {
	if node == nil {
		return ""
	}
	switch node := node.(type) {
	case *Literal:
		return node.Value
	case *Ident:
		return node.Name
	case *Assign:
		source := generator.generateExpression(node.Value)
		generator.emitCopy(node.Name, source)
		return node.Name
	case *Binary:
		left := generator.generateExpression(node.Left)
		right := generator.generateExpression(node.Right)
		temporary := generator.newTemporary()
		generator.emitLine(temporary + " = " + left + " " + node.Op + " " + right)
		return temporary
	case *Unary:
		value := generator.generateExpression(node.Expr)
		temporary := generator.newTemporary()
		generator.emitLine(temporary + " = " + node.Op + " " + value)
		return temporary
	case *Call:
		return generator.generateCall(node, true)
	default:
		generator.generate(node)
		return ""
	}
}

// generateCall emite um param por argumento, da esquerda para a direita,
// e depois a chamada. argumentCount e a quantidade de argumentos.
//
//	param a
//	param b
//	t1 = call soma, 2
func (generator *TACGenerator) generateCall(callNode *Call, useResult bool) string {
	if callNode == nil {
		return ""
	}
	generator.emitParameters(callNode.Args)
	argumentCount := len(callNode.Args)
	if !useResult {
		generator.emitLine(fmt.Sprintf("call %s, %d", callNode.Name, argumentCount))
		return ""
	}
	temporary := generator.newTemporary()
	generator.emitLine(fmt.Sprintf("%s = call %s, %d", temporary, callNode.Name, argumentCount))
	return temporary
}

// print e input sao o conceito do comando, seja bater_ponto ou print no fonte.
func (generator *TACGenerator) generateCallWithoutResult(name string, arguments []Node) {
	generator.emitParameters(arguments)
	generator.emitLine(fmt.Sprintf("call %s, %d", name, len(arguments)))
}

func (generator *TACGenerator) emitParameters(arguments []Node) {
	for _, argument := range arguments {
		value := generator.generateExpression(argument)
		if value == "" {
			continue
		}
		generator.emitLine("param " + value)
	}
}

// se a condicao for falsa, pula para o rotulo.
// horas >= 44 vira duas linhas: a comparacao, depois o salto.
//
//	t1 = horas >= 44
//	if t1 == false goto fim_caso_1
func (generator *TACGenerator) emitJumpIfFalse(condition Node, label string) {
	if condition == nil {
		return
	}
	result := generator.generateExpression(condition)
	if result == "" {
		return
	}
	generator.emitLine("if " + result + " == false goto " + label)
}

// generateIf vira saltos. Sem senao, o falso cai direto no fim.
// com senao, o verdadeiro pula o senao por um goto.
func (generator *TACGenerator) generateIf(node *IfStmt) {
	branches := []ElseIf{{Cond: node.Cond, Then: node.Then}}
	branches = append(branches, node.ElseIfs...)

	var endLabel string
	ensureEndLabel := func() string {
		if endLabel == "" {
			endLabel = generator.newLabel("fim_caso")
		}
		return endLabel
	}

	for index, branch := range branches {
		lastWithoutElse := index == len(branches)-1 && node.Else == nil
		if lastWithoutElse {
			generator.emitJumpIfFalse(branch.Cond, ensureEndLabel())
			generator.generate(branch.Then)
			continue
		}
		elseLabel := generator.newLabel("senao")
		generator.emitJumpIfFalse(branch.Cond, elseLabel)
		generator.generate(branch.Then)
		generator.emitLine("goto " + ensureEndLabel())
		generator.emitLine(elseLabel + ":")
	}
	generator.generate(node.Else)
	generator.emitLine(ensureEndLabel() + ":")
}

// generateWhile testa de novo a cada volta. break sai no fim_plantao.
func (generator *TACGenerator) generateWhile(node *WhileStmt) {
	startLabel := generator.newLabel("inicio_plantao")
	endLabel := generator.newLabel("fim_plantao")
	generator.emitLine(startLabel + ":")
	generator.emitJumpIfFalse(node.Cond, endLabel)
	generator.generateLoopBody(endLabel, node.Body)
	generator.emitLine("goto " + startLabel)
	generator.emitLine(endLabel + ":")
}

// generateFor: init uma vez, teste, corpo, passo, volta.
func (generator *TACGenerator) generateFor(node *ForStmt) {
	generator.generate(node.Init)
	startLabel := generator.newLabel("inicio_jornada")
	endLabel := generator.newLabel("fim_jornada")
	generator.emitLine(startLabel + ":")
	generator.emitJumpIfFalse(node.Cond, endLabel)
	generator.generateLoopBody(endLabel, node.Body)
	generator.generateAsStatement(node.Post)
	generator.emitLine("goto " + startLabel)
	generator.emitLine(endLabel + ":")
}

func (generator *TACGenerator) generateLoopBody(endLabel string, body Node) {
	generator.loopEndLabels = append(generator.loopEndLabels, endLabel)
	generator.generate(body)
	generator.loopEndLabels = generator.loopEndLabels[:len(generator.loopEndLabels)-1]
}
