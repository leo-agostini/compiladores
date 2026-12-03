# TAC no código

O formato da aula está no comentário de [tac.go](../tac.go). Este arquivo explica cada função.

`GenerateTAC` roda no `main` só depois da semântica limpa. A árvore não muda. A saída é um texto, uma instrução por linha. Cada linha faz uma coisa: cópia, uma operação, `param`, `call`, `return`, `goto` ou um teste.

A visita de expressão é pós-ordem, como o pseudocódigo do slide. Os filhos devolvem o nome do resultado. O pai emite a operação que usa esses nomes. Atribuição é o caso à parte: calcula o lado direito e só então copia para o destino.

---

## O gerador

`TACGenerator` guarda três contadores e a lista.

| Campo | Para que existe |
|---|---|
| `instructions` | o programa, na ordem de emissão |
| `nextTemporary` | o próximo `t1`, `t2`, … |
| `nextLabel` | o próximo sufixo de `senao_`, `fim_caso_`, `inicio_plantao_`, … |
| `loopEndLabels` | pilha dos rótulos de saída. O `falta` usa o do laço mais de dentro |

`GenerateTAC` cria o gerador, visita a raiz e junta as linhas com `\n` no fim. Lista vazia devolve string vazia, para não imprimir uma linha em branco.

`emitLine` só acrescenta. Rótulo, cópia e salto passam por aqui para a ordem ficar num lugar só.

`newTemporary` incrementa e devolve `tN`. Cada operação binária, cada menos unário e cada chamada com resultado ganham um nome novo. O temporário ainda não é registrador. Isso fica para [asm.md](asm.md).

`newLabel` incrementa o mesmo contador para todo salto e devolve `purpose_N`. O número é o da criação do nome, não o da linha em que o rótulo aparece. Um `goto fim_caso_2` pode ser emitido antes da linha `fim_caso_2:`. Um contador só evita dois saltos com o mesmo nome.

`emitCopy` emite `destino = origem`. Destino ou origem vazios não geram linha. Isso cobre expressão que não produziu nome. Não há temporário na cópia: `a = 5` e `d = t2` já são uma instrução de três endereços.

---

## Comando e expressão

Há duas entradas de propósito. `generate` anda por declaração e comando, que não produzem valor. `generateExpression` anda por nó que produz um nome e devolve esse nome. Misturar as duas faria o `if` tentar "devolver" um temporário.

`generate` ignora nó nulo. O `switch`:

| Nó | Efeito |
|---|---|
| `*Program`, `*Block` | cada filho, na ordem do fonte |
| `*FuncDecl` | linha em branco se já há texto, o rótulo `nome:`, depois o corpo. Parâmetro não vira instrução: o corpo usa o nome |
| `*VarDecl` | sem `=`, não emite nada. Com inicializador, uma cópia |
| `*IfStmt` | `generateIf` |
| `*WhileStmt` | `generateWhile` |
| `*ForStmt` | `generateFor` |
| `*ReturnStmt` | `return` ou `return <nome>` |
| `*BreakStmt` | `goto` para o fim do laço do topo da pilha. Pilha vazia não emite: a semântica já barrou o `falta` solto |
| `*PrintStmt` | `call print, n` |
| `*InputStmt` | `call input, n` |
| `*ExprStmt` e o resto | `generateAsStatement` |

A linha em branco antes da função separa `soma:` de `main:` no texto. A primeira função do arquivo não ganha essa linha.

`generateAsStatement` existe porque um comando pode ser uma expressão solta. Se for `*Call`, chama `generateCall` com resultado descartado: `avisar();` vira `call avisar, 0`, sem `tN`. Qualquer outra expressão passa por `generateExpression` e o nome devolvido é ignorado. `a = 1;` ainda emite a cópia, porque `generateExpression` de `*Assign` emite. `a + b;` emite o temporário e ninguém usa.

`generateExpression` devolve o nome do resultado.

| Nó | O que devolve | O que emite |
|---|---|---|
| nulo | `""` | nada |
| `*Literal` | o lexema (`5`, `"Ana"`, `true`, `false`) | nada. Bool já veio como `true`/`false`, não `registrado`/`pj` |
| `*Ident` | o nome do fonte | nada |
| `*Assign` | o nome do destino | a cópia, depois de calcular o valor. `a = b = 1` copia para `b` e depois `a = b` |
| `*Binary` | um `tN` novo | `tN = esquerda op direita`. Os dois lados são visitados antes, esquerda primeiro |
| `*Unary` | um `tN` novo | `tN = - valor`. O espaço depois do operador separa o menos do operando |
| `*Call` | o que `generateCall` devolver | `param` e o `call` |
| outro | `""` | manda para `generate`. Não é expressão de valor |

O exemplo da aula, `d = (a + b) * c`, sai assim porque a soma é filha do produto:

```text
t1 = a + b
t2 = t1 * c
d = t2
```

`d = t1 * c` seria três endereços válido. O gerador não faz isso. O slide pede o temporário da operação e, separado, a cópia para o destino.

---

## Chamada

`emitParameters` visita cada argumento com `generateExpression` e emite `param <nome>`. Argumento sem nome é pulado. A ordem é a do fonte, da esquerda para a direita. Num argumento que é outra chamada, os `param` de dentro saem antes, e o `call` de dentro consome esses parâmetros antes do `param` de fora.

`generateCall` existe para a mesma chamada servir de valor ou de comando. `useResult` verdadeiro emite `tN = call nome, n` e devolve `tN`. Falso emite `call nome, n` e devolve `""`. O `n` é a quantidade de argumentos, não um registrador. O nome é o lexema do fonte: `soma` continua `soma`.

`generateCallWithoutResult` é o caminho de `*PrintStmt` e `*InputStmt`. O conceito é fixo: `print` ou `input`, seja `bater_ponto` ou `print` no fonte. Uma chamada no meio de expressão (`nome = reclamacao()`) não passa aqui. Ela é `*Call` e conserva o lexema.

---

## Salto

`emitJumpIfFalse` calcula a condição e emite `if <nome> == false goto <rotulo>`. A comparação já virou temporário em `generateExpression`. `horas >= 44` são duas linhas: `t1 = horas >= 44` e depois o teste. Condição nula não emite teste. O `jornada` sem condição fica em laço aberto.

`generateIf` trata o `if` e cada `recurso` como uma lista de ramos, e o `senao` como o resto. O rótulo `fim_caso` só é criado na primeira vez em que alguém precisa dele. Um `if` sem `senao` e com um ramo só salta direto para o fim quando a condição é falsa, e não emite `goto` no fim do verdadeiro: a execução já cai ali.

Com `senao`, ou com outro ramo depois, o verdadeiro termina em `goto fim_caso`, para não executar o ramo seguinte. O falso cai no rótulo `senao_N`, que é o próximo teste ou o `else`.

```text
t1 = horas >= 44
if t1 == false goto senao_1
extra = 1
goto fim_caso_2
senao_1:
extra = 2
fim_caso_2:
```

`generateWhile` é o `while`: rótulo de início, teste, corpo, `goto` de volta, rótulo de fim. O teste está no início, então a condição falsa não executa o corpo.

`generateFor` é o `for`: o init uma vez, fora do laço; depois início, teste, corpo, passo, volta, fim. O passo passa por `generateAsStatement`. `i = i + 1` vira temporário e cópia, não uma instrução `i = i + 1`. Init nulo, condição nula e passo nulo simplesmente não emitem a parte que falta.

`generateLoopBody` empilha o rótulo de fim, gera o corpo e desempilha. O `falta` lê o topo. Laço dentro de laço sai do de dentro. O empilhar está aqui, e não em `generateWhile` / `generateFor` solto, para os dois não esquecerem o desempilhar.

---

## Testes

[test/tac_test.go](../test/tac_test.go) exige o texto inteiro. O exemplo da aula está em [tac.clt](../tac.clt). Os outros dois cobrem chamada e o trio `caso` / `plantao` / `jornada`.
