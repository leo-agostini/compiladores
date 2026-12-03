package main

import (
	"fmt"
	"strings"
)

// assembly RISC-V para o RARS, na estrategia ingenua da aula.
//
// cada nome do TAC e um .word. O registrador nao guarda o valor
// para a proxima instrucao: carrega, opera, guarda.
//
//	la t0, a
//	lw t1, (t0)
//	la t0, b
//	lw t2, (t0)
//	add t1, t1, t2
//	la t0, tmp_1
//	sw t1, (t0)
//
// t0 so recebe endereco. t1 e t2 morrem no sw.
// tmp_1 e a memoria do temporario t1, nao o registrador.

type ASMGenerator struct {
	output []string
	// argumentos vistos desde o ultimo call.
	arguments []operand
	// funcao aberta. O ret restaura o ra dela.
	function string
	// o corpo ja terminou em goto ou return.
	finished      bool
	hasMain       bool
	firstFunction string
	// nome no TAC -> rotulo na secao .data.
	memory map[string]string
	words  []string
	// lexema da string -> rotulo .asciiz.
	labelByLiteral map[string]string
	stringLiterals []textData
	// funcao -> parametros, na ordem. O TAC nao guarda a assinatura.
	parameters map[string][]string
}

type operand struct {
	// immediate, text ou name.
	kind string
	// numero, lexema entre aspas, ou nome do TAC.
	text string
	// rotulo .asciiz, so quando kind e text.
	label string
}

type textData struct {
	label string
	text  string
}

type instruction struct {
	kind        string
	text        string
	destination string
	label       string
	operator    string
	left        operand
	right       operand
}

func newASMGenerator(parameters map[string][]string) *ASMGenerator {
	if parameters == nil {
		parameters = map[string][]string{}
	}
	return &ASMGenerator{
		memory:         map[string]string{},
		labelByLiteral: map[string]string{},
		parameters:     parameters,
	}
}

// traduz o TAC. parameters liga a0, a1, ... ao nome de cada funcao.
func GenerateAssembly(tac string, parameters map[string][]string) string {
	if strings.TrimSpace(tac) == "" {
		return ""
	}
	generator := newASMGenerator(parameters)
	var program []instruction
	for _, line := range strings.Split(strings.TrimRight(tac, "\n"), "\n") {
		current := generator.parseLine(strings.TrimSpace(line))
		program = append(program, current)
		generator.reserveFromInstruction(current)
	}
	generator.writeData()
	generator.writeText(program)
	return strings.Join(generator.output, "\n") + "\n"
}

// nome da funcao para os parametros, na ordem do fonte.
func signatures(root Node) map[string][]string {
	collected := map[string][]string{}
	walkSignatures(root, collected)
	return collected
}

func walkSignatures(node Node, collected map[string][]string) {
	if node == nil {
		return
	}
	switch node := node.(type) {
	case *Program:
		for _, declaration := range node.Decls {
			walkSignatures(declaration, collected)
		}
	case *Block:
		for _, declaration := range node.Decls {
			walkSignatures(declaration, collected)
		}
	case *FuncDecl:
		parameterNames := make([]string, 0, len(node.Params))
		for _, parameter := range node.Params {
			if parameter != nil && parameter.Name != "" {
				parameterNames = append(parameterNames, parameter.Name)
			}
		}
		collected[node.Name] = parameterNames
		walkSignatures(node.Body, collected)
	case *IfStmt:
		walkSignatures(node.Then, collected)
		for _, elseIf := range node.ElseIfs {
			walkSignatures(elseIf.Then, collected)
		}
		walkSignatures(node.Else, collected)
	case *WhileStmt:
		walkSignatures(node.Body, collected)
	case *ForStmt:
		walkSignatures(node.Init, collected)
		walkSignatures(node.Body, collected)
	}
}

func (generator *ASMGenerator) writeData() {
	if len(generator.words) == 0 && len(generator.stringLiterals) == 0 {
		return
	}
	generator.appendLine(".data")
	for _, name := range generator.words {
		generator.appendLine(generator.memory[name] + ": .word 0")
	}
	for _, literal := range generator.stringLiterals {
		generator.appendLine(literal.label + ": .asciiz " + literal.text)
	}
	generator.appendLine("")
}

func (generator *ASMGenerator) writeText(program []instruction) {
	generator.appendLine(".text")
	entryPoint := "main"
	if !generator.hasMain {
		entryPoint = generator.firstFunction
	}
	if entryPoint == "" {
		entryPoint = "__inicio"
	}
	// jal, e nao j: o ret de main volta aqui e o ecall encerra.
	generator.appendLine("jal " + entryPoint)
	generator.appendLine("__saida:")
	generator.emitInstruction("li a7, 10")
	generator.emitInstruction("ecall")
	if entryPoint == "__inicio" {
		generator.enterFunction("__inicio")
	}
	for _, current := range program {
		generator.translateInstruction(current)
	}
	generator.leaveFunction()
}

func (generator *ASMGenerator) translateInstruction(current instruction) {
	switch current.kind {
	case "empty":
		return
	case "label":
		if isControlLabel(current.label) {
			generator.appendLine(current.label + ":")
			generator.finished = false
			return
		}
		generator.enterFunction(current.label)
	case "goto":
		generator.emitComment(current.text)
		generator.emitInstruction("j " + current.label)
		generator.finished = true
	case "if":
		generator.emitComment(current.text)
		generator.loadOperand("t1", current.left)
		generator.emitInstruction("beq t1, zero, " + current.label)
		generator.finished = false
	case "param":
		generator.emitComment(current.text)
		generator.arguments = append(generator.arguments, current.left)
		generator.finished = false
	case "call":
		generator.translateCall(current)
	case "return":
		generator.emitComment(current.text)
		if current.left.kind != "" {
			generator.loadOperand("a0", current.left)
		}
		generator.emitEpilogue()
	case "unary":
		generator.emitComment(current.text)
		generator.loadOperand("t1", current.left)
		generator.emitInstruction("sub t1, zero, t1")
		generator.storeRegister(current.destination, "t1")
		generator.finished = false
	case "binary":
		generator.emitComment(current.text)
		generator.loadOperand("t1", current.left)
		generator.loadOperand("t2", current.right)
		generator.emitBinaryOperator(current.operator)
		generator.storeRegister(current.destination, "t1")
		generator.finished = false
	case "copy":
		generator.emitComment(current.text)
		generator.loadOperand("t1", current.left)
		generator.storeRegister(current.destination, "t1")
		generator.finished = false
	default:
		if current.text != "" {
			generator.emitComment(current.text)
		}
	}
}

func (generator *ASMGenerator) translateCall(current instruction) {
	generator.emitComment(current.text)
	switch resolveBuiltin(current.label) {
	case "print":
		for _, argument := range generator.arguments {
			generator.loadOperand("a0", argument)
			if argument.kind == "text" {
				generator.emitInstruction("li a7, 4")
			} else {
				generator.emitInstruction("li a7, 1")
			}
			generator.emitInstruction("ecall")
		}
	case "input":
		generator.emitInstruction("li a7, 5")
		generator.emitInstruction("ecall")
		if current.destination != "" {
			generator.storeRegister(current.destination, "a0")
		}
	default:
		// a0-a7. O resto nao cabe na convencao desta aula.
		for index, argument := range generator.arguments {
			if index >= 8 {
				break
			}
			generator.loadOperand(fmt.Sprintf("a%d", index), argument)
		}
		generator.emitInstruction("jal " + current.label)
		if current.destination != "" {
			generator.storeRegister(current.destination, "a0")
		}
	}
	generator.arguments = nil
	generator.finished = false
}

func (generator *ASMGenerator) emitBinaryOperator(operator string) {
	switch operator {
	case "+":
		generator.emitInstruction("add t1, t1, t2")
	case "-":
		generator.emitInstruction("sub t1, t1, t2")
	case "*":
		generator.emitInstruction("mul t1, t1, t2")
	case "/":
		generator.emitInstruction("div t1, t1, t2")
	case "<":
		generator.emitInstruction("slt t1, t1, t2")
	case ">":
		generator.emitInstruction("slt t1, t2, t1")
	case ">=":
		generator.emitInstruction("slt t1, t1, t2")
		generator.emitInstruction("xori t1, t1, 1")
	case "<=":
		generator.emitInstruction("slt t1, t2, t1")
		generator.emitInstruction("xori t1, t1, 1")
	case "==":
		generator.emitInstruction("sub t1, t1, t2")
		generator.emitInstruction("sltiu t1, t1, 1")
	case "!=":
		generator.emitInstruction("sub t1, t1, t2")
		generator.emitInstruction("sltu t1, zero, t1")
	default:
		generator.emitComment("operador " + operator)
	}
}

func (generator *ASMGenerator) enterFunction(functionName string) {
	generator.leaveFunction()
	if len(generator.output) > 0 && generator.output[len(generator.output)-1] != "" {
		generator.appendLine("")
	}
	generator.appendLine(functionName + ":")
	generator.function = functionName
	generator.finished = false
	generator.emitInstruction("addi sp, sp, -4")
	generator.emitInstruction("sw ra, (sp)")
	for index, parameter := range generator.parameters[functionName] {
		if index >= 8 {
			break
		}
		generator.emitInstruction("la t0, " + generator.memory[parameter])
		generator.emitInstruction(fmt.Sprintf("sw a%d, (t0)", index))
	}
}

func (generator *ASMGenerator) leaveFunction() {
	if generator.function == "" || generator.finished {
		return
	}
	generator.emitEpilogue()
}

func (generator *ASMGenerator) emitEpilogue() {
	generator.emitInstruction("lw ra, (sp)")
	generator.emitInstruction("addi sp, sp, 4")
	generator.emitInstruction("ret")
	generator.finished = true
}

func (generator *ASMGenerator) loadOperand(register string, value operand) {
	switch value.kind {
	case "immediate":
		generator.emitInstruction(fmt.Sprintf("li %s, %s", register, value.text))
	case "text":
		generator.emitInstruction(fmt.Sprintf("la %s, %s", register, value.label))
	case "name":
		generator.emitInstruction("la t0, " + generator.memory[value.text])
		generator.emitInstruction(fmt.Sprintf("lw %s, (t0)", register))
	}
}

func (generator *ASMGenerator) storeRegister(name, register string) {
	generator.emitInstruction("la t0, " + generator.memory[name])
	generator.emitInstruction(fmt.Sprintf("sw %s, (t0)", register))
}

func (generator *ASMGenerator) reserveFromInstruction(current instruction) {
	if current.kind == "label" && !isControlLabel(current.label) {
		if generator.firstFunction == "" {
			generator.firstFunction = current.label
		}
		if current.label == "main" {
			generator.hasMain = true
		}
		for _, name := range generator.parameters[current.label] {
			generator.reserveName(name)
		}
	}
	generator.reserveOperand(current.left)
	generator.reserveOperand(current.right)
	if current.destination != "" {
		generator.reserveName(current.destination)
	}
}

func (generator *ASMGenerator) reserveOperand(value operand) {
	if value.kind == "name" {
		generator.reserveName(value.text)
	}
}

func (generator *ASMGenerator) reserveName(name string) {
	if name == "" {
		return
	}
	if _, exists := generator.memory[name]; exists {
		return
	}
	generator.memory[name] = memoryLabel(name)
	generator.words = append(generator.words, name)
}

func (generator *ASMGenerator) parseLine(line string) instruction {
	if line == "" {
		return instruction{kind: "empty"}
	}
	if strings.HasSuffix(line, ":") && !strings.Contains(line, " ") {
		return instruction{kind: "label", label: strings.TrimSuffix(line, ":"), text: line}
	}
	if strings.HasPrefix(line, "goto ") {
		return instruction{kind: "goto", label: strings.TrimPrefix(line, "goto "), text: line}
	}
	if strings.HasPrefix(line, "if ") && strings.Contains(line, " goto ") {
		rest := strings.TrimPrefix(line, "if ")
		parts := strings.Split(rest, " goto ")
		condition := strings.TrimSuffix(parts[0], " == false")
		return instruction{
			kind:  "if",
			left:  generator.parseOperand(strings.TrimSpace(condition)),
			label: strings.TrimSpace(parts[1]),
			text:  line,
		}
	}
	if strings.HasPrefix(line, "param ") {
		return instruction{kind: "param", left: generator.parseOperand(strings.TrimPrefix(line, "param ")), text: line}
	}
	if strings.HasPrefix(line, "call ") {
		return instruction{kind: "call", label: functionNameFromCall(strings.TrimPrefix(line, "call ")), text: line}
	}
	if callAt := strings.Index(line, " = call "); callAt >= 0 {
		return instruction{
			kind:        "call",
			destination: line[:callAt],
			label:       functionNameFromCall(line[callAt+len(" = call "):]),
			text:        line,
		}
	}
	if line == "return" {
		return instruction{kind: "return", text: line}
	}
	if strings.HasPrefix(line, "return ") {
		return instruction{kind: "return", left: generator.parseOperand(strings.TrimPrefix(line, "return ")), text: line}
	}
	parts := strings.SplitN(line, " = ", 2)
	if len(parts) != 2 {
		return instruction{text: line}
	}
	rightHandSide := splitTokens(parts[1])
	if len(rightHandSide) == 2 && rightHandSide[0] == "-" {
		return instruction{kind: "unary", destination: parts[0], operator: "-", left: generator.parseOperand(rightHandSide[1]), text: line}
	}
	if len(rightHandSide) == 3 {
		return instruction{
			kind:        "binary",
			destination: parts[0],
			left:        generator.parseOperand(rightHandSide[0]),
			operator:    rightHandSide[1],
			right:       generator.parseOperand(rightHandSide[2]),
			text:        line,
		}
	}
	if len(rightHandSide) == 1 {
		return instruction{kind: "copy", destination: parts[0], left: generator.parseOperand(rightHandSide[0]), text: line}
	}
	return instruction{text: line}
}

func (generator *ASMGenerator) parseOperand(token string) operand {
	switch {
	case token == "true":
		return operand{kind: "immediate", text: "1"}
	case token == "false":
		return operand{kind: "immediate", text: "0"}
	case strings.HasPrefix(token, "\""):
		if label, exists := generator.labelByLiteral[token]; exists {
			return operand{kind: "text", text: token, label: label}
		}
		label := fmt.Sprintf("str_%d", len(generator.stringLiterals))
		generator.labelByLiteral[token] = label
		generator.stringLiterals = append(generator.stringLiterals, textData{label: label, text: token})
		return operand{kind: "text", text: token, label: label}
	case isImmediate(token):
		return operand{kind: "immediate", text: token}
	default:
		return operand{kind: "name", text: token}
	}
}

func (generator *ASMGenerator) appendLine(line string) {
	generator.output = append(generator.output, line)
}

func (generator *ASMGenerator) emitInstruction(text string) {
	generator.appendLine("    " + text)
}

func (generator *ASMGenerator) emitComment(text string) {
	generator.appendLine("    # " + text)
}

func functionNameFromCall(text string) string {
	name, _, _ := strings.Cut(text, ",")
	return strings.TrimSpace(name)
}

func splitTokens(source string) []string {
	var tokens []string
	index := 0
	for index < len(source) {
		if source[index] == ' ' {
			index++
			continue
		}
		if source[index] == '"' {
			limit := index + 1
			for limit < len(source) {
				if source[limit] == '\\' && limit+1 < len(source) {
					limit += 2
					continue
				}
				if source[limit] == '"' {
					limit++
					break
				}
				limit++
			}
			tokens = append(tokens, source[index:limit])
			index = limit
			continue
		}
		limit := index
		for limit < len(source) && source[limit] != ' ' {
			limit++
		}
		tokens = append(tokens, source[index:limit])
		index = limit
	}
	return tokens
}

func memoryLabel(name string) string {
	if len(name) > 1 && name[0] == 't' && isImmediate(name[1:]) {
		return "tmp_" + name[1:]
	}
	if isRegister(name) {
		return "var_" + name
	}
	return name
}

func isImmediate(text string) bool {
	if text == "" {
		return false
	}
	for _, digit := range text {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func isRegister(name string) bool {
	switch name {
	case "zero", "ra", "sp", "gp", "tp", "fp", "pc":
		return true
	}
	if len(name) >= 2 && (name[0] == 'a' || name[0] == 't' || name[0] == 's' || name[0] == 'x') && isImmediate(name[1:]) {
		return true
	}
	return false
}

// rotulo de salto gerado pelo TAC, nao entrada de funcao.
func isControlLabel(name string) bool {
	for _, prefix := range []string{
		"senao_", "fim_caso_", "inicio_plantao_", "fim_plantao_",
		"inicio_jornada_", "fim_jornada_",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func resolveBuiltin(name string) string {
	switch name {
	case "print", "bater_ponto":
		return "print"
	case "input", "reclamacao":
		return "input"
	default:
		return ""
	}
}
