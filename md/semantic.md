# Semântica no código

As regras da linguagem estão em [semantica.md](semantica.md). Este arquivo explica [semantic.go](../semantic.go): o que cada função faz e por que ela existe.

`Analyze` só roda depois de um parse limpo. O `main`, em [tokenizer.go](../tokenizer.go), imprime a tabela mesmo quando há erro semântico e só então segue para o TAC.

A árvore não é reescrita. O tipo de uma expressão sobe como `string`. O escopo, o tipo de retorno e a profundidade do laço descem nos campos do analisador.

---

## O que a varredura carrega

`SemanticAnalyzer` nasce em `newSemanticAnalyzer` com a tabela global (`parent` nulo, rótulo `global`).

| Campo | Para que existe |
|---|---|
| `current` | escopo de agora. A busca sobe por `parent` |
| `returnType` | o que `rescindir` pode devolver. Vazio fora de função |
| `functionName` | monta o rótulo `local (f)` e `aninhado (f)` |
| `loopDepth` | `falta` só vale com este contador maior que zero |
| `errs` | erros ainda sem ordenar. A varredura não para no primeiro |
| `declared` | cópia de cada símbolo inserido, para imprimir a tabela depois que o escopo morreu |

`Symbol` é uma entrada. `Kind` é `"var"`, `"param"` ou `"func"`. Variável, parâmetro e função dividem o mesmo mapa: o uso é que exige a categoria certa.

`SymbolTable` é um mapa mais o `parent`. `newSymbolTable` cria a tabela vazia já apontando para a de fora. `Define` grava só no mapa local. `Resolve` acha aqui ou sobe. Duplicata é nome repetido no mapa local. O mesmo nome num bloco de dentro sombreia, e isso é válido.

`semanticError` guarda linha, coluna e texto. A posição existe para `Analyze` ordenar a saída. Sem ela, a mensagem sairia na ordem da visita, e uma função declarada antes do uso apareceria fora de ordem.

Os tipos são constantes: `TypeInt`, `TypeFloat`, `TypeString`, `TypeBool`, `TypeVoid`. `TypeError` é o tipo de uma expressão que já falhou. Quem está acima aceita esse tipo e não emite outro erro de tipo.

---

## Entrada e tabela impressa

`Analyze(root)` cria o analisador, chama `analyze` na raiz e devolve `([]Symbol, []string)`.

A lista de símbolos é ordenada por linha e coluna. `declareFunctions` insere a função antes das variáveis da mesma lista, então a ordem da visita não é a ordem do fonte. O `sort` devolve a ordem em que o nome aparece no arquivo.

Os erros passam pelo mesmo critério. Linha zero fica sem o prefixo `linha N, col M`.

`FormatSymbols` monta a tabela que o `main` imprime. `kindLabel` traduz `func` / `param` / o resto para `funcao` / `parametro` / `variavel`. `typeLabel` deixa variável e parâmetro com o tipo puro. Função ganha a assinatura: `int(int, float)`. Sem isso a coluna TIPO de uma função seria só o retorno.

`errorAt` só acumula. Não há `return` de pânico: um programa com vários erros deve listar todos.

`defineSymbol` cola o rótulo do escopo atual no símbolo, grava na tabela e acrescenta a cópia em `declared`. A cópia é necessária porque `leaveScope` joga a tabela fora e a impressão acontece depois.

`duplicate` completa a mensagem com a linha da declaração anterior. O formato recebe o nome; a linha do símbolo antigo entra no final.

---

## Escopo

`enterScope` põe uma tabela nova na frente, com a atual como `parent`. `leaveScope` volta para o `parent`. Se não houver pai, fica onde está: a global não se desfaz.

`nestedScope` escolhe o rótulo de um bloco ou de um `for`. Dentro de função sai `aninhado (f)`. Fora, só `aninhado`. O nome da função está em `functionName`, não no texto do escopo pai, porque o pai de um bloco interno ainda é `local (f)` e o de um bloco no arquivo é `global`.

`declareFunctions` percorre uma lista e insere só as `FuncDecl`, antes de qualquer corpo ser analisado. Recursão e chamada para uma função escrita mais abaixo dependem disso. Parâmetro `void` ou sem tipo entra na assinatura como `error`, para a chamada não gerar um segundo erro de tipo. O erro do parâmetro sai uma vez, na definição. Nome repetido no mesmo mapa é duplicata e a função nova não entra.

Quem chama `declareFunctions`: o arquivo (`*Program`), cada `{ }` (`*Block`) e o corpo da função (`analyzeFunction`). O `{ }` da função em si não passa por `*Block` no `analyzeFunction`: os parâmetros e o corpo dividem uma tabela só. Se o corpo abrisse outro escopo, `void f(int x) { carteira int x = 1; }` sombrearia em vez de dar duplicata.

---

## A visita

`analyze` é o único `switch` da árvore. Comando devolve `TypeVoid` no fim. Expressão devolve o tipo. Nó nulo devolve `TypeVoid`: um `senao` ausente ou um filho que o parser não montou não é erro daqui.

| Nó | O que `analyze` faz |
|---|---|
| `*Program` | assinaturas, depois cada declaração |
| `*Block` | `enterScope`, assinaturas, corpo, `leaveScope` |
| `*FuncDecl` | `analyzeFunction` |
| `*VarDecl` | `analyzeVariable` |
| `*IfStmt` | condição bool, o `then`, cada `recurso`, o `senao`. Não abre escopo |
| `*ForStmt` | abre escopo, init, condição, passo, corpo com `loopDepth`, fecha. A variável do `jornada` morre aqui |
| `*WhileStmt` | condição bool e corpo com `loopDepth`. Não abre escopo |
| `*ReturnStmt` | `analyzeReturn` |
| `*BreakStmt` | erro se `loopDepth` é zero |
| `*PrintStmt`, `*InputStmt` | cada argumento tem de ser valor. O comando em si é void |
| `*ExprStmt` | visita a expressão e descarta o tipo. `avisar();` passa por aqui e pode ser void |
| `*Assign`, `*Binary`, `*Unary`, `*Call`, `*Ident`, `*Literal` | devolve o tipo da expressão |

`analyzeFunction` troca `returnType` e `functionName`, abre `local (f)` e restaura os dois no fim. Função aninhada volta para o contexto da de fora. O corpo não chama `analyze` no `*Block` inteiro: chama `declareFunctions` e depois cada declaração, no mesmo escopo dos parâmetros. `loopDepth` não é zerado. Um `falta` dentro de uma função declarada no meio de um laço continua legal para a semântica.

`defineParameter` recusa nome vazio, nome repetido e tipo `void`. O símbolo é `Kind` `"param"`.

`analyzeVariable` avalia o inicializador antes de inserir o nome. `carteira int x = x;` não enxerga o `x` que está nascendo. Nome vazio (nó quebrado pelo parser) sai sem símbolo. Duplicata não insere de novo. `void` vira `TypeError` e ainda entra na tabela, para um uso posterior não dizer também "não declarada". O inicializador usa `assignable`: `int` cabe em `float`.

`analyzeReturn` olha `returnType`. Vazio significa fora de função. Função `void` não aceita valor. Função com tipo exige valor. Nos dois erros em que há expressão, ela ainda é visitada, para o tipo errado de dentro também aparecer.

`analyzeAssign` e `analyzeIdentifier` resolvem o nome no escopo atual. Ausente ou função no lugar de variável é erro. A atribuição devolve o tipo da variável, não o do valor: `a = b = 1` propaga o tipo de `b`. Função usada como nome ganha a dica `chame com nome(...)`.

`analyzeUnary` só aceita número. O tipo do resultado é o do operando. Menos unário em string ou bool falha.

`analyzeBinary` pede os dois lados como valor. Se um já é `TypeError`, não há segunda mensagem. `+ - * /` exigem número dos dois lados; se algum é `float`, o resultado é `float`. `==` e `!=` aceitam o mesmo tipo ou dois números, e devolvem `bool`. `< > <= >=` só entre números. `+` não junta string.

`analyzeCall` trata `print` / `bater_ponto` e `input` / `reclamacao` antes da tabela. Não são símbolos. `print` é `void`. `input` é `string`. Os argumentos passam por `analyzeArguments`. Função de usuário precisa existir, ser `Kind` `"func"`, ter a quantidade certa de argumentos e cada um `assignable` para o parâmetro. Argumento a mais ou a menos é um erro só, na chamada. Argumento cujo tipo já falhou não gera incompatibilidade, porque `assignable` aceita `TypeError`.

---

## Valor, condição e tipos

`analyzeAsValue` é a fronteira entre comando e expressão. Visita o nó e, se o tipo é `void`, emite "expressão void não pode ser usada como valor" e devolve `TypeError`. `avisar();` solto é `*ExprStmt` e não passa aqui. `x = avisar()` passa. Nó nulo devolve `TypeError` sem mensagem: o parser já registrou o buraco.

`analyzeArguments` aplica `analyzeAsValue` a cada argumento. Existe para `print`, `input` e a checagem dos argumentos não repetirem o laço.

`expectBoolean` usa `analyzeAsValue` e aceita `bool` ou `TypeError`. Outro tipo cita o lugar: `if`, `else if`, `for` ou `while`. Condição nula não é erro daqui. O `for` pode omitir o teste.

`positionOf` lê `Position()` quando o nó tem. Literal, identificador, chamada, operador e alguns comandos embutem `Pos`. Nó sem posição devolve `0, 0`.

`assignable` é a regra de encaixe. `TypeError` dos dois lados passa, para cortar a cascata. Tipo igual passa. O único outro caminho é destino `float` e origem `int`.

`isNumeric`, `bothNumeric` e `numericResult` existem para o `switch` de `analyzeBinary` não repetir `int || float`. O resultado numérico é `float` se qualquer lado for `float`.

`isPrintName` e `isInputName` reconhecem o lexema do fonte, português ou inglês. A chamada no meio de uma expressão guarda o lexema, não o concept. O comando `bater_ponto(...);` nem chega aqui: o parser monta `*PrintStmt`.

---

## Testes

[test/semantic_test.go](../test/semantic_test.go) lê [semantica.clt](../semantica.clt) e [semantica_erros.clt](../semantica_erros.clt). O primeiro exige zero erros e um conjunto de chaves da tabela. O segundo exige a mensagem do comentário `// espera:` na mesma linha.
