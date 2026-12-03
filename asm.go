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

type geradorASM struct {
	saida []string
	// argumentos vistos desde o ultimo call.
	argumentos []operando
	// funcao aberta. O ret restaura o ra dela.
	funcao string
	// o corpo ja terminou em goto ou return.
	terminou bool
	temMain  bool
	primeira string
	// nome no TAC -> rotulo na secao .data.
	memoria  map[string]string
	palavras []string
	// lexema da string -> rotulo .asciiz.
	textoDe map[string]string
	textos  []textoDado
	// funcao -> parametros, na ordem. O TAC nao guarda a assinatura.
	parametros map[string][]string
}

type operando struct {
	// imediato, texto ou nome.
	tipo string
	// numero, lexema entre aspas, ou nome do TAC.
	texto string
	// rotulo .asciiz, so quando tipo e texto.
	rotulo string
}

type textoDado struct {
	rotulo string
	texto  string
}

type instrucao struct {
	tipo   string
	texto  string
	dest   string
	rotulo string
	op     string
	esq    operando
	dir    operando
}

// traduz o TAC. parametros liga a0, a1, ... ao nome de cada funcao.
func GerarAssembly(tac string, parametros map[string][]string) string {
	if strings.TrimSpace(tac) == "" {
		return ""
	}
	if parametros == nil {
		parametros = map[string][]string{}
	}
	gerador := &geradorASM{
		memoria:    map[string]string{},
		textoDe:    map[string]string{},
		parametros: parametros,
	}
	var programa []instrucao
	for _, linha := range strings.Split(strings.TrimRight(tac, "\n"), "\n") {
		ins := gerador.analisar(strings.TrimSpace(linha))
		programa = append(programa, ins)
		gerador.reservar(ins)
	}
	gerador.escreverDados()
	gerador.escrever(programa)
	return strings.Join(gerador.saida, "\n") + "\n"
}

// nome da funcao para os parametros, na ordem do fonte.
func assinaturas(raiz Node) map[string][]string {
	out := map[string][]string{}
	visitarAssinaturas(raiz, out)
	return out
}

func visitarAssinaturas(no Node, out map[string][]string) {
	if no == nil {
		return
	}
	switch no := no.(type) {
	case *Program:
		for _, d := range no.Decls {
			visitarAssinaturas(d, out)
		}
	case *Block:
		for _, d := range no.Decls {
			visitarAssinaturas(d, out)
		}
	case *FuncDecl:
		nomes := make([]string, 0, len(no.Params))
		for _, p := range no.Params {
			if p != nil && p.Name != "" {
				nomes = append(nomes, p.Name)
			}
		}
		out[no.Name] = nomes
		visitarAssinaturas(no.Body, out)
	case *IfStmt:
		visitarAssinaturas(no.Then, out)
		for _, e := range no.ElseIfs {
			visitarAssinaturas(e.Then, out)
		}
		visitarAssinaturas(no.Else, out)
	case *WhileStmt:
		visitarAssinaturas(no.Body, out)
	case *ForStmt:
		visitarAssinaturas(no.Init, out)
		visitarAssinaturas(no.Body, out)
	}
}

func (gerador *geradorASM) escreverDados() {
	if len(gerador.palavras) == 0 && len(gerador.textos) == 0 {
		return
	}
	gerador.linha(".data")
	for _, nome := range gerador.palavras {
		gerador.linha(gerador.memoria[nome] + ": .word 0")
	}
	for _, texto := range gerador.textos {
		gerador.linha(texto.rotulo + ": .asciiz " + texto.texto)
	}
	gerador.linha("")
}

func (gerador *geradorASM) escrever(programa []instrucao) {
	gerador.linha(".text")
	entrada := "main"
	if !gerador.temMain {
		entrada = gerador.primeira
	}
	if entrada == "" {
		entrada = "__inicio"
	}
	// jal, e nao j: o ret de main volta aqui e o ecall encerra.
	gerador.linha("jal " + entrada)
	gerador.linha("__saida:")
	gerador.instrucao("li a7, 10")
	gerador.instrucao("ecall")
	if entrada == "__inicio" {
		gerador.abreFuncao("__inicio")
	}
	for _, ins := range programa {
		gerador.emitir(ins)
	}
	gerador.fechaFuncao()
}

func (gerador *geradorASM) emitir(ins instrucao) {
	switch ins.tipo {
	case "vazio":
		return
	case "rotulo":
		if ehControle(ins.rotulo) {
			gerador.linha(ins.rotulo + ":")
			gerador.terminou = false
			return
		}
		gerador.abreFuncao(ins.rotulo)
	case "goto":
		gerador.nota(ins.texto)
		gerador.instrucao("j " + ins.rotulo)
		gerador.terminou = true
	case "se":
		gerador.nota(ins.texto)
		gerador.carregar("t1", ins.esq)
		gerador.instrucao("beq t1, zero, " + ins.rotulo)
		gerador.terminou = false
	case "param":
		gerador.nota(ins.texto)
		gerador.argumentos = append(gerador.argumentos, ins.esq)
		gerador.terminou = false
	case "call":
		gerador.chamar(ins)
	case "return":
		gerador.nota(ins.texto)
		if ins.esq.tipo != "" {
			gerador.carregar("a0", ins.esq)
		}
		gerador.epilogo()
	case "unario":
		gerador.nota(ins.texto)
		gerador.carregar("t1", ins.esq)
		gerador.instrucao("sub t1, zero, t1")
		gerador.guardar(ins.dest, "t1")
		gerador.terminou = false
	case "binario":
		gerador.nota(ins.texto)
		gerador.carregar("t1", ins.esq)
		gerador.carregar("t2", ins.dir)
		gerador.operar(ins.op)
		gerador.guardar(ins.dest, "t1")
		gerador.terminou = false
	case "copia":
		gerador.nota(ins.texto)
		gerador.carregar("t1", ins.esq)
		gerador.guardar(ins.dest, "t1")
		gerador.terminou = false
	default:
		if ins.texto != "" {
			gerador.nota(ins.texto)
		}
	}
}

func (gerador *geradorASM) chamar(ins instrucao) {
	gerador.nota(ins.texto)
	switch builtin(ins.rotulo) {
	case "print":
		for _, op := range gerador.argumentos {
			gerador.carregar("a0", op)
			if op.tipo == "texto" {
				gerador.instrucao("li a7, 4")
			} else {
				gerador.instrucao("li a7, 1")
			}
			gerador.instrucao("ecall")
		}
	case "input":
		gerador.instrucao("li a7, 5")
		gerador.instrucao("ecall")
		if ins.dest != "" {
			gerador.guardar(ins.dest, "a0")
		}
	default:
		// a0-a7. O resto nao cabe na convencao desta aula.
		for i, op := range gerador.argumentos {
			if i >= 8 {
				break
			}
			gerador.carregar(fmt.Sprintf("a%d", i), op)
		}
		gerador.instrucao("jal " + ins.rotulo)
		if ins.dest != "" {
			gerador.guardar(ins.dest, "a0")
		}
	}
	gerador.argumentos = nil
	gerador.terminou = false
}

func (gerador *geradorASM) operar(op string) {
	switch op {
	case "+":
		gerador.instrucao("add t1, t1, t2")
	case "-":
		gerador.instrucao("sub t1, t1, t2")
	case "*":
		gerador.instrucao("mul t1, t1, t2")
	case "/":
		gerador.instrucao("div t1, t1, t2")
	case "<":
		gerador.instrucao("slt t1, t1, t2")
	case ">":
		gerador.instrucao("slt t1, t2, t1")
	case ">=":
		gerador.instrucao("slt t1, t1, t2")
		gerador.instrucao("xori t1, t1, 1")
	case "<=":
		gerador.instrucao("slt t1, t2, t1")
		gerador.instrucao("xori t1, t1, 1")
	case "==":
		gerador.instrucao("sub t1, t1, t2")
		gerador.instrucao("sltiu t1, t1, 1")
	case "!=":
		gerador.instrucao("sub t1, t1, t2")
		gerador.instrucao("sltu t1, zero, t1")
	default:
		gerador.nota("operador " + op)
	}
}

func (gerador *geradorASM) abreFuncao(nome string) {
	gerador.fechaFuncao()
	if len(gerador.saida) > 0 && gerador.saida[len(gerador.saida)-1] != "" {
		gerador.linha("")
	}
	gerador.linha(nome + ":")
	gerador.funcao = nome
	gerador.terminou = false
	gerador.instrucao("addi sp, sp, -4")
	gerador.instrucao("sw ra, (sp)")
	for i, nomeParam := range gerador.parametros[nome] {
		if i >= 8 {
			break
		}
		gerador.instrucao("la t0, " + gerador.memoria[nomeParam])
		gerador.instrucao(fmt.Sprintf("sw a%d, (t0)", i))
	}
}

func (gerador *geradorASM) fechaFuncao() {
	if gerador.funcao == "" || gerador.terminou {
		return
	}
	gerador.epilogo()
}

func (gerador *geradorASM) epilogo() {
	gerador.instrucao("lw ra, (sp)")
	gerador.instrucao("addi sp, sp, 4")
	gerador.instrucao("ret")
	gerador.terminou = true
}

func (gerador *geradorASM) carregar(reg string, op operando) {
	switch op.tipo {
	case "imediato":
		gerador.instrucao(fmt.Sprintf("li %s, %s", reg, op.texto))
	case "texto":
		gerador.instrucao(fmt.Sprintf("la %s, %s", reg, op.rotulo))
	case "nome":
		gerador.instrucao("la t0, " + gerador.memoria[op.texto])
		gerador.instrucao(fmt.Sprintf("lw %s, (t0)", reg))
	}
}

func (gerador *geradorASM) guardar(nome, reg string) {
	gerador.instrucao("la t0, " + gerador.memoria[nome])
	gerador.instrucao(fmt.Sprintf("sw %s, (t0)", reg))
}

func (gerador *geradorASM) reservar(ins instrucao) {
	if ins.tipo == "rotulo" && !ehControle(ins.rotulo) {
		if gerador.primeira == "" {
			gerador.primeira = ins.rotulo
		}
		if ins.rotulo == "main" {
			gerador.temMain = true
		}
		for _, nome := range gerador.parametros[ins.rotulo] {
			gerador.reservarNome(nome)
		}
	}
	gerador.reservarOp(ins.esq)
	gerador.reservarOp(ins.dir)
	if ins.dest != "" {
		gerador.reservarNome(ins.dest)
	}
}

func (gerador *geradorASM) reservarOp(op operando) {
	if op.tipo == "nome" {
		gerador.reservarNome(op.texto)
	}
}

func (gerador *geradorASM) reservarNome(nome string) {
	if nome == "" {
		return
	}
	if _, ok := gerador.memoria[nome]; ok {
		return
	}
	gerador.memoria[nome] = rotuloMemoria(nome)
	gerador.palavras = append(gerador.palavras, nome)
}

func (gerador *geradorASM) analisar(linha string) instrucao {
	if linha == "" {
		return instrucao{tipo: "vazio"}
	}
	if strings.HasSuffix(linha, ":") && !strings.Contains(linha, " ") {
		return instrucao{tipo: "rotulo", rotulo: strings.TrimSuffix(linha, ":"), texto: linha}
	}
	if strings.HasPrefix(linha, "goto ") {
		return instrucao{tipo: "goto", rotulo: strings.TrimPrefix(linha, "goto "), texto: linha}
	}
	if strings.HasPrefix(linha, "if ") && strings.Contains(linha, " goto ") {
		miolo := strings.TrimPrefix(linha, "if ")
		partes := strings.Split(miolo, " goto ")
		cond := strings.TrimSuffix(partes[0], " == false")
		return instrucao{
			tipo:   "se",
			esq:    gerador.operando(strings.TrimSpace(cond)),
			rotulo: strings.TrimSpace(partes[1]),
			texto:  linha,
		}
	}
	if strings.HasPrefix(linha, "param ") {
		return instrucao{tipo: "param", esq: gerador.operando(strings.TrimPrefix(linha, "param ")), texto: linha}
	}
	if strings.HasPrefix(linha, "call ") {
		return instrucao{tipo: "call", rotulo: nomeChamada(strings.TrimPrefix(linha, "call ")), texto: linha}
	}
	if i := strings.Index(linha, " = call "); i >= 0 {
		return instrucao{
			tipo:   "call",
			dest:   linha[:i],
			rotulo: nomeChamada(linha[i+len(" = call "):]),
			texto:  linha,
		}
	}
	if linha == "return" {
		return instrucao{tipo: "return", texto: linha}
	}
	if strings.HasPrefix(linha, "return ") {
		return instrucao{tipo: "return", esq: gerador.operando(strings.TrimPrefix(linha, "return ")), texto: linha}
	}
	partes := strings.SplitN(linha, " = ", 2)
	if len(partes) != 2 {
		return instrucao{texto: linha}
	}
	rhs := tokensDe(partes[1])
	if len(rhs) == 2 && rhs[0] == "-" {
		return instrucao{tipo: "unario", dest: partes[0], op: "-", esq: gerador.operando(rhs[1]), texto: linha}
	}
	if len(rhs) == 3 {
		return instrucao{
			tipo:  "binario",
			dest:  partes[0],
			esq:   gerador.operando(rhs[0]),
			op:    rhs[1],
			dir:   gerador.operando(rhs[2]),
			texto: linha,
		}
	}
	if len(rhs) == 1 {
		return instrucao{tipo: "copia", dest: partes[0], esq: gerador.operando(rhs[0]), texto: linha}
	}
	return instrucao{texto: linha}
}

func (gerador *geradorASM) operando(tok string) operando {
	switch {
	case tok == "true":
		return operando{tipo: "imediato", texto: "1"}
	case tok == "false":
		return operando{tipo: "imediato", texto: "0"}
	case strings.HasPrefix(tok, "\""):
		if rot, ok := gerador.textoDe[tok]; ok {
			return operando{tipo: "texto", texto: tok, rotulo: rot}
		}
		rot := fmt.Sprintf("str_%d", len(gerador.textos))
		gerador.textoDe[tok] = rot
		gerador.textos = append(gerador.textos, textoDado{rotulo: rot, texto: tok})
		return operando{tipo: "texto", texto: tok, rotulo: rot}
	case imediato(tok):
		return operando{tipo: "imediato", texto: tok}
	default:
		return operando{tipo: "nome", texto: tok}
	}
}

func (gerador *geradorASM) linha(s string) {
	gerador.saida = append(gerador.saida, s)
}

func (gerador *geradorASM) instrucao(s string) {
	gerador.linha("    " + s)
}

func (gerador *geradorASM) nota(s string) {
	gerador.linha("    # " + s)
}

func nomeChamada(s string) string {
	nome, _, _ := strings.Cut(s, ",")
	return strings.TrimSpace(nome)
}

func tokensDe(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		if s[i] == ' ' {
			i++
			continue
		}
		if s[i] == '"' {
			j := i + 1
			for j < len(s) {
				if s[j] == '\\' && j+1 < len(s) {
					j += 2
					continue
				}
				if s[j] == '"' {
					j++
					break
				}
				j++
			}
			out = append(out, s[i:j])
			i = j
			continue
		}
		j := i
		for j < len(s) && s[j] != ' ' {
			j++
		}
		out = append(out, s[i:j])
		i = j
	}
	return out
}

func rotuloMemoria(nome string) string {
	if len(nome) > 1 && nome[0] == 't' && imediato(nome[1:]) {
		return "tmp_" + nome[1:]
	}
	if ehRegistrador(nome) {
		return "var_" + nome
	}
	return nome
}

func imediato(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func ehRegistrador(nome string) bool {
	switch nome {
	case "zero", "ra", "sp", "gp", "tp", "fp", "pc":
		return true
	}
	if len(nome) >= 2 && (nome[0] == 'a' || nome[0] == 't' || nome[0] == 's' || nome[0] == 'x') && imediato(nome[1:]) {
		return true
	}
	return false
}

// rotulo de salto gerado pelo TAC, nao entrada de funcao.
func ehControle(nome string) bool {
	for _, prefixo := range []string{
		"senao_", "fim_caso_", "inicio_plantao_", "fim_plantao_",
		"inicio_jornada_", "fim_jornada_",
	} {
		if strings.HasPrefix(nome, prefixo) {
			return true
		}
	}
	return false
}

func builtin(nome string) string {
	switch nome {
	case "print", "bater_ponto":
		return "print"
	case "input", "reclamacao":
		return "input"
	default:
		return ""
	}
}
