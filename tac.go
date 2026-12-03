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

type geradorTAC struct {
	instrucoes []string
	// conta t1, t2, t3... um por operacao.
	proximaTemporaria int
	// conta os rotulos de salto (fim_caso_1, inicio_plantao_2, ...).
	proximoRotulo int
	// o break salta para o fim do laco mais de dentro.
	fimDoLaco []string
}

// devolve o programa inteiro, uma instrucao por linha.
func GerarTAC(raiz Node) string {
	gerador := &geradorTAC{}
	gerador.gerar(raiz)
	if len(gerador.instrucoes) == 0 {
		return ""
	}
	return strings.Join(gerador.instrucoes, "\n") + "\n"
}

func (gerador *geradorTAC) emitir(linha string) {
	gerador.instrucoes = append(gerador.instrucoes, linha)
}

func (gerador *geradorTAC) novaTemporaria() string {
	gerador.proximaTemporaria++
	return fmt.Sprintf("t%d", gerador.proximaTemporaria)
}

// o numero e da criacao do nome. Um goto pode citar o rotulo
// antes da linha em que ele aparece.
func (gerador *geradorTAC) rotulo(paraQue string) string {
	gerador.proximoRotulo++
	return fmt.Sprintf("%s_%d", paraQue, gerador.proximoRotulo)
}

func (gerador *geradorTAC) copiar(destino, origem string) {
	if destino == "" || origem == "" {
		return
	}
	gerador.emitir(destino + " = " + origem)
}

// gerar caminha por declaracao e comando. Expressao que produz
// valor passa por expressao.
func (gerador *geradorTAC) gerar(no Node) {
	if no == nil {
		return
	}
	switch no := no.(type) {
	case *Program:
		for _, declaracao := range no.Decls {
			gerador.gerar(declaracao)
		}
	case *Block:
		for _, declaracao := range no.Decls {
			gerador.gerar(declaracao)
		}
	case *FuncDecl:
		if len(gerador.instrucoes) > 0 {
			gerador.emitir("")
		}
		gerador.emitir(no.Name + ":")
		gerador.gerar(no.Body)
	case *VarDecl:
		// sem "=", nao ha operacao. O nome so passa a existir.
		if no.Init == nil {
			return
		}
		gerador.copiar(no.Name, gerador.expressao(no.Init))
	case *IfStmt:
		gerador.caso(no)
	case *WhileStmt:
		gerador.plantao(no)
	case *ForStmt:
		gerador.jornada(no)
	case *ReturnStmt:
		if no.Value == nil {
			gerador.emitir("return")
			return
		}
		gerador.emitir("return " + gerador.expressao(no.Value))
	case *BreakStmt:
		if len(gerador.fimDoLaco) == 0 {
			return
		}
		fim := gerador.fimDoLaco[len(gerador.fimDoLaco)-1]
		gerador.emitir("goto " + fim)
	case *PrintStmt:
		gerador.chamarSemResultado("print", no.Args)
	case *InputStmt:
		gerador.chamarSemResultado("input", no.Args)
	case *ExprStmt:
		gerador.efeito(no.Expr)
	default:
		gerador.efeito(no)
	}
}

// efeito calcula a expressao e descarta o valor.
// chamada solta nao ganha temporario: o retorno ninguem usa.
func (gerador *geradorTAC) efeito(no Node) {
	if chamada, ok := no.(*Call); ok {
		gerador.chamar(chamada, false)
		return
	}
	gerador.expressao(no)
}

// expressao devolve o nome do resultado: variavel, constante ou tN.
func (gerador *geradorTAC) expressao(no Node) string {
	if no == nil {
		return ""
	}
	switch no := no.(type) {
	case *Literal:
		return no.Value
	case *Ident:
		return no.Name
	case *Assign:
		origem := gerador.expressao(no.Value)
		gerador.copiar(no.Name, origem)
		return no.Name
	case *Binary:
		esquerda := gerador.expressao(no.Left)
		direita := gerador.expressao(no.Right)
		temporario := gerador.novaTemporaria()
		gerador.emitir(temporario + " = " + esquerda + " " + no.Op + " " + direita)
		return temporario
	case *Unary:
		valor := gerador.expressao(no.Expr)
		temporario := gerador.novaTemporaria()
		gerador.emitir(temporario + " = " + no.Op + " " + valor)
		return temporario
	case *Call:
		return gerador.chamar(no, true)
	default:
		gerador.gerar(no)
		return ""
	}
}

// chamar emite um param por argumento, da esquerda para a direita,
// e depois a chamada. n e a quantidade de argumentos.
//
//	param a
//	param b
//	t1 = call soma, 2
func (gerador *geradorTAC) chamar(chamada *Call, usarResultado bool) string {
	if chamada == nil {
		return ""
	}
	gerador.parametros(chamada.Args)
	quantidade := len(chamada.Args)
	if !usarResultado {
		gerador.emitir(fmt.Sprintf("call %s, %d", chamada.Name, quantidade))
		return ""
	}
	temporario := gerador.novaTemporaria()
	gerador.emitir(fmt.Sprintf("%s = call %s, %d", temporario, chamada.Name, quantidade))
	return temporario
}

// print e input sao o conceito do comando, seja bater_ponto ou print no fonte.
func (gerador *geradorTAC) chamarSemResultado(nome string, argumentos []Node) {
	gerador.parametros(argumentos)
	gerador.emitir(fmt.Sprintf("call %s, %d", nome, len(argumentos)))
}

func (gerador *geradorTAC) parametros(argumentos []Node) {
	for _, argumento := range argumentos {
		valor := gerador.expressao(argumento)
		if valor == "" {
			continue
		}
		gerador.emitir("param " + valor)
	}
}

// se a condicao for falsa, pula para o rotulo.
// horas >= 44 vira duas linhas: a comparacao, depois o salto.
//
//	t1 = horas >= 44
//	if t1 == false goto fim_caso_1
func (gerador *geradorTAC) seFalso(condicao Node, rotulo string) {
	if condicao == nil {
		return
	}
	resultado := gerador.expressao(condicao)
	if resultado == "" {
		return
	}
	gerador.emitir("if " + resultado + " == false goto " + rotulo)
}

// caso vira saltos. Sem senao, o falso cai direto no fim.
// com senao, o verdadeiro pula o senao por um goto.
func (gerador *geradorTAC) caso(no *IfStmt) {
	ramos := []ElseIf{{Cond: no.Cond, Then: no.Then}}
	ramos = append(ramos, no.ElseIfs...)

	var fim string
	garantirFim := func() string {
		if fim == "" {
			fim = gerador.rotulo("fim_caso")
		}
		return fim
	}

	for indice, ramo := range ramos {
		ultimoESemSenao := indice == len(ramos)-1 && no.Else == nil
		if ultimoESemSenao {
			gerador.seFalso(ramo.Cond, garantirFim())
			gerador.gerar(ramo.Then)
			continue
		}
		senao := gerador.rotulo("senao")
		gerador.seFalso(ramo.Cond, senao)
		gerador.gerar(ramo.Then)
		gerador.emitir("goto " + garantirFim())
		gerador.emitir(senao + ":")
	}
	gerador.gerar(no.Else)
	gerador.emitir(garantirFim() + ":")
}

// plantao testa de novo a cada volta. break sai no fim_plantao.
func (gerador *geradorTAC) plantao(no *WhileStmt) {
	inicio := gerador.rotulo("inicio_plantao")
	fim := gerador.rotulo("fim_plantao")
	gerador.emitir(inicio + ":")
	gerador.seFalso(no.Cond, fim)
	gerador.dentroDoLaco(fim, no.Body)
	gerador.emitir("goto " + inicio)
	gerador.emitir(fim + ":")
}

// jornada: init uma vez, teste, corpo, passo, volta.
func (gerador *geradorTAC) jornada(no *ForStmt) {
	gerador.gerar(no.Init)
	inicio := gerador.rotulo("inicio_jornada")
	fim := gerador.rotulo("fim_jornada")
	gerador.emitir(inicio + ":")
	gerador.seFalso(no.Cond, fim)
	gerador.dentroDoLaco(fim, no.Body)
	gerador.efeito(no.Post)
	gerador.emitir("goto " + inicio)
	gerador.emitir(fim + ":")
}

func (gerador *geradorTAC) dentroDoLaco(fim string, corpo Node) {
	gerador.fimDoLaco = append(gerador.fimDoLaco, fim)
	gerador.gerar(corpo)
	gerador.fimDoLaco = gerador.fimDoLaco[:len(gerador.fimDoLaco)-1]
}
