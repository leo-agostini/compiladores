# Análise semântica: cada função e o fluxo

O passeio atual do código está em [semantic.md](semantic.md). Este arquivo ficou para trás: `Analyze` devolve a tabela e os erros, e parâmetro é `Kind` `"param"`.

O código está em [semantic.go](../semantic.go). As regras em linguagem de aula estão em [semantica.md](semantica.md). Este arquivo segue a execução: quem chama quem, o que desce, o que sobe, e em que ponto cada erro nasce.

`Analyze(root Node) []string` é a única entrada. Recebe a AST do parser e devolve as mensagens. A árvore fica como o parser montou. A tabela de símbolos vive no analisador e desaparece quando a função retorna.

O `main` só chama `Analyze` depois de um parse sem erros.

---

## O que a varredura carrega

`SemanticAnalyzer` tem quatro campos:

| Campo | Papel | Valor inicial |
|---|---|---|
| `current` | escopo de agora | tabela global, `parent == nil` |
| `returnType` | tipo de retorno da função que está aberta | `""` (fora de função) |
| `loopDepth` | quantos `for`/`while` estão abertos | `0` |
| `errs` | erros ainda sem ordenar | vazio |

Esses quatro descem para os filhos. São o contexto herdado.

O tipo de uma expressão sobe como `string` de retorno de `analyze`. É o atributo sintetizado. Os tipos possíveis:

| Constante | Valor | Quando aparece |
|---|---|---|
| `TypeInt` | `int` | literal inteiro, conta inteira, variável `int` |
| `TypeFloat` | `float` | literal float, conta com algum `float` |
| `TypeString` | `string` | literal string, `input` / `reclamacao` |
| `TypeBool` | `bool` | literal bool, comparação, igualdade |
| `TypeVoid` | `void` | comando, `print` / `bater_ponto`, função sem valor |
| `TypeError` | `error` | expressão que já falhou. Quem está acima aceita esse tipo e não emite outro erro de tipo |

Uma entrada da tabela é um `Symbol`:

| Campo | Variável | Função |
|---|---|---|
| `Kind` | `"var"` | `"func"` |
| `Type` | tipo declarado | tipo de retorno (`""` vira `void`) |
| `Params` | vazio | um tipo por parâmetro, na ordem do fonte |

Variável e função dividem o mesmo mapa. `x = 1` exige `Kind == "var"`. `x(...)` exige `Kind == "func"`.

---

## Fluxo de cima para baixo

```text
main
  Parse limpo
  Analyze(tree)
    newSemanticAnalyzer          tabela global
    analyze(Program)
      declareFunctions(Decls)        assinaturas deste nível
      para cada decl: analyze
        FuncDecl  → analyzeFunction
        VarDecl   → analyzeVariable
        Block     → enterScope, declareFunctions, filhos, leaveScope
        If/For/While/Return/Break/Print/Input/ExprStmt
        Assign, Binary, Unary, Call, Ident, Literal
    ordena errs por linha, depois coluna
    formata "linha N, col M: texto"
    devolve []string
```

Dois momentos em cada lista de declarações (arquivo, bloco, corpo de função):

1. `declareFunctions` percorre a lista e só registra `*FuncDecl`. A assinatura entra antes de qualquer uso. Recursão e chamada adiantada enxergam o nome.
2. O segundo percurso analisa cada nó de verdade: corpo, inicializador, comando.

Expressão é o contrário da declaração. `analyzeBinary` espera os dois filhos devolverem um tipo e só então decide o tipo do operador.

Comando devolve `void` no final de `analyze`, e o chamador joga esse retorno fora. Expressão devolve cedo, com `return analyzer.analyzeX(node)`.

---

## Tabela de símbolos

### `newSymbolTable(parent) *SymbolTable`

Cria um mapa vazio ligado ao escopo de fora. A tabela global nasce com `parent == nil` dentro de `newSemanticAnalyzer`. As outras nascem em `enterScope`.

### `Define(name, sym)`

Grava no mapa local. Não olha o pai. Não recusa duplicata: quem chama é que testa `current.symbols` antes. Uma segunda `Define` no mesmo nome substituiria a entrada.

### `Resolve(name) (Symbol, bool)`

Procura no mapa local. Se não achar e houver `parent`, sobe. O primeiro mapa que tem o nome ganha. É o sombreamento: o de dentro esconde o de fora. Se a cadeia acabar, devolve `Symbol{}` e `false`.

### `enterScope` e `leaveScope`

`enterScope` faz `current = newSymbolTable(current)`.

`leaveScope` volta para `current.parent`. Se `current` for a tabela global (`parent == nil`), não faz nada. O arquivo nunca perde o escopo de fora.

Onde cada um abre:

| Lugar | Quem abre | O que mora nele |
|---|---|---|
| arquivo | `newSemanticAnalyzer` | variáveis e funções globais |
| `{ }` de bloco | `analyze` no `*Block` | o que está escrito dentro |
| função | `analyzeFunction` | parâmetros e o corpo, juntos |
| `for` | `analyze` no `*ForStmt` | init, condição, passo e corpo |
| `if`, `while` | ninguém | o bloco do corpo é que abre, se houver `{ }` |

O `{ }` da função é um `*Block` na AST, mas `analyzeFunction` não chama `analyze` nesse bloco. Chama `declareFunctions` e `analyze` em cada filho direto. Por isso o corpo não abre uma segunda tabela. `void f(int x) { carteira int x = 1; }` é duplicata no mesmo mapa.

Um `{ }` escrito dentro da função passa por `*Block` e aí sim abre escopo novo. Aí o mesmo nome sombreia.

---

## Entrada, erro e ordenação

### `newSemanticAnalyzer() *SemanticAnalyzer`

Uma tabela global e o resto no zero. `returnType` vazio significa "não estou dentro de função".

### `errorAt(line, col, format, args...)`

Acrescenta um `semanticError` no fim de `errs`. Não para a varredura. Não junta mensagens iguais. A posição é a do nó (`Line`, `Column` do `Pos`).

### `Analyze(root) []string`

Cria o analisador, chama `analyze(root)`, ordena com `sort.SliceStable` por linha e, na mesma linha, por coluna. Monta cada string:

- linha maior que zero: `linha %d, col %d: %s`
- linha zero: o texto puro, sem prefixo

A ordenação existe porque `declareFunctions` registra o erro de função duplicada antes de analisar o resto do arquivo. Sem o sort, a duplicata do fim do fonte sairia antes do erro da primeira linha. `SliceStable` mantém, na mesma posição, a ordem em que os erros foram achados.

Posição zero aparece quando o nó não tem `Pos`, ou quando o parser montou o nó no meio de um erro e deixou a posição zerada.

### `positionOf(node) (int, int)`

Se o nó implementa `Position() (int, int)`, usa isso. Todo nó que embute `Pos` implementa. `Program`, `Block`, `IfStmt`, `ForStmt`, `WhileStmt`, `PrintStmt`, `InputStmt` e `ExprStmt` não embutem `Pos`. Nó nulo devolve `0, 0`.

---

## `declareFunctions(declarations)`

Percorre a lista uma vez, antes dos corpos.

Para cada item:

- Não é `*FuncDecl`, ou `Name == ""`: ignora.
- O nome já está em `current.symbols` (só o mapa local): erro `'%s' ja foi declarado neste escopo` e `continue`. A entrada antiga fica. O corpo desse segundo `FuncDecl` ainda será analisado depois, no segundo percurso.
- Senão calcula a assinatura e dá `Define`.

Tipo de retorno: `fn.Return`. Vazio vira `void`. O parser deixa `Return` vazio em `contratar` sem tipo depois do `)`.

Cada parâmetro na assinatura começa como `error`. Vira o tipo escrito só se o `*Param` não é nulo, o tipo não é vazio e o tipo não é `void`. Parâmetro `void` ou sem tipo fica `error` na assinatura. A chamada depois aceita qualquer argumento nesse slot (`assignable` trata `error` como compatível). O texto "não pode ser void" sai mais tarde, em `defineParameter`, uma vez só.

`declareFunctions` não abre escopo e não olha o corpo.

---

## `analyze(node) string`

Despacha pelo tipo concreto do nó. Nó nulo devolve `void` e não emite erro. Quem precisa tratar buraco como falha é `analyzeAsValue`, que devolve `error` para nulo.

O `switch` não tem `default`. Nó que não está na lista (um `*Param` solto, por exemplo) cai no `return TypeVoid` do fim. Parâmetro não passa por aqui: entra por `defineParameter`.

### `*Program`

`declareFunctions(n.Decls)` e depois `analyze` em cada declaração. Usa a tabela global. Não chama `enterScope`. O retorno dos filhos é ignorado. A função devolve `void`.

### `*Block`

`enterScope`, `declareFunctions`, `analyze` em cada declaração, `leaveScope`. É o `{ }` solto, o corpo de `if`/`while`/`for` quando o fonte tem chaves, e um bloco aninhado. O corpo direto de uma função não passa por este caso.

### `*FuncDecl`

`analyzeFunction`. A assinatura já está na tabela do escopo de fora, colocada por `declareFunctions`.

### `*VarDecl`

`analyzeVariable`.

### `*IfStmt`

`expectBoolean(Cond, "if")`, `analyze(Then)`, e para cada `ElseIf`: `expectBoolean(Cond, "else if")` e `analyze(Then)`. No fim `analyze(Else)`. `Else` nulo vira `void` sem mensagem. `if` não abre escopo. Condição nula também não gera mensagem: `expectBoolean` volta logo.

### `*ForStmt`

Abre escopo. A variável do `jornada (carteira int i = ...)` morre no `leaveScope` do fim.

Ordem:

1. `analyze(Init)`. Pode ser `*VarDecl` (o parser viu `carteira` e comeu o `;`) ou uma expressão (`i = 0`). Nulo não faz nada.
2. Se `Cond != nil`, `expectBoolean(Cond, "for")`. Condição ausente é o `jornada (;;)`: laço sem teste, sem erro de tipo.
3. `analyze(Post)`.
4. `loopDepth++`, `analyze(Body)`, `loopDepth--`.
5. `leaveScope`.

Init e post passam por `analyze`, não por `analyzeAsValue`. Um `void` usado ali como comando (`avisar()`) não dispara "expressão void". O tipo do init/post é descartado. Os filhos dessa expressão continuam sendo checados.

### `*WhileStmt`

`expectBoolean(Cond, "while")`, `loopDepth++`, `analyze(Body)`, `loopDepth--`. Não abre escopo.

### `*ReturnStmt`

`analyzeReturn`.

### `*BreakStmt`

Se `loopDepth == 0`, erro `break fora de laco`. `loopDepth` sobe em `for` e `while` e não é salvo em `analyzeFunction`. Uma função declarada dentro do laço ainda vê o contador do laço: um `break` no corpo dela passa.

### `*PrintStmt` e `*InputStmt`

`analyzeArguments(Args)`. São o comando (`bater_ponto(...);`, `reclamacao(...);`). Cada argumento tem de ser um valor. Lista vazia não gera erro. O tipo do comando é `void`.

Quando `print`/`input` aparecem no meio de uma expressão, o parser monta um `*Call`, e o caminho é `analyzeCall`.

### `*ExprStmt`

`analyze(Expr)` e descarta o tipo. É o que torna `avisar();` válido: a chamada devolve `void`, ninguém pede um valor. `soma(1, 2);` também passa. O inteiro resultante é ignorado. Não há aviso de valor não usado.

### `*Assign`, `*Binary`, `*Unary`, `*Call`, `*Ident`

Devolvem o retorno da função específica. São os únicos casos que propagam tipo para cima.

### `*Literal`

`Kind` vazio devolve `error` sem mensagem nova (nó furado pelo parser). Senão devolve `Kind`: `int`, `float`, `string` ou `bool`, gravado pelo parser. O `Value` não entra na conta. `1` e `2` são o mesmo tipo.

---

## `analyzeFunction(node)`

Guarda o tipo de retorno da função de fora em `prev`, porque uma função pode estar declarada dentro de outra.

`ret` é `n.Return`, ou `void` se vier vazio. Esse valor vai para `analyzer.returnType` durante o corpo. `analyzeReturn` lê esse campo.

Abre um escopo. Para cada parâmetro, `defineParameter`. Se há corpo, `declareFunctions(Body.Decls)` e `analyze` em cada declaração do corpo. Não chama `analyze(Body)`.

No fim, `leaveScope` e `analyzer.returnType = prev`.

Não exige `return` em todo caminho. Uma função `int` sem nenhum `rescindir` passa.

Nome vazio: `declareFunctions` não registrou a função. `analyzeFunction` ainda assim olha parâmetros e corpo.

---

## `defineParameter(parameter)`

Nulo ou nome vazio: volta sem erro e sem entrada.

Nome já no mapa local: `parametro '%s' repetido` e volta sem `Define`. Os usos daquele nome resolvem para o primeiro parâmetro.

Tipo vazio ou `void`: `parametro '%s' nao pode ser void`, e mesmo assim `Define` com `Kind: "var"` e `Type: error`. Uso desse nome devolve `error`, e a conta em volta não ganha um segundo erro de tipo.

Tipo comum: `Define` com `Kind: "var"` e o tipo escrito. Parâmetro é variável. Dá para atribuir a ele.

---

## `analyzeVariable(node)`

A ordem é fixa.

1. Se há `Init`, o tipo dele é `analyzeAsValue(Init)` agora. A variável ainda não está na tabela. `carteira int x = x + 1;` no escopo em que `x` é novo procura o `x` de fora. Sem `x` de fora, o uso é "não declarada".
2. Nome vazio: volta. O inicializador já foi checado. Nada é definido.
3. Nome já em `current.symbols`: `'%s' ja foi declarado neste escopo` e volta sem substituir a entrada. O inicializador já foi checado. A checagem de "tipos incompatíveis" não roda, porque o `return` acontece antes.
4. Tipo vazio ou `void`: `variavel '%s' nao pode ser void`, `Define` com `Type: error`, e volta. Não compara o inicializador com `void`. Os erros de dentro do inicializador já saíram no passo 1.
5. Há inicializador e `assignable` falha: `tipos incompativeis na declaracao de '%s': esperado %s, encontrado %s`. A variável entra mesmo assim, com o tipo declarado. O uso seguinte vê `int`, não `error`.
6. Senão `Define` com o tipo declarado.

`int` na inicialização de `float` passa. `float` na inicialização de `int` cai no passo 5.

---

## `analyzeReturn(node)`

Quatro situações, nesta ordem:

| `returnType` | `Value` | O que acontece |
|---|---|---|
| `""` | qualquer | `return fora de funcao`. Se há valor, `analyzeAsValue` ainda checa a expressão |
| `void` | não nulo | `return com valor em funcao void`, e `analyzeAsValue` checa a expressão |
| `void` | nulo | válido. Função `void` retorna vazio |
| outro | nulo | `return sem valor em funcao %s` |
| outro | não nulo | `analyzeAsValue`. Se `assignable` falha: `return incompativel: esperado %s, encontrado %s` |

`int` devolvido de uma função `float` passa. O contrário não.

---

## `analyzeAssign(node) string`

Tipo do valor: `analyzeAsValue(Value)`. Se `Value` é nulo, fica `error` sem mensagem. Atribuição furada pelo parser não ganha "tipos incompatíveis", porque `assignable` aceita `error`.

Depois `Resolve(Name)`, subindo os pais:

- Não achou: `variavel '%s' nao declarada` e devolve `error`.
- Achou e `Kind != "var"`: `'%s' e uma funcao; chame com '%s(...)'` e devolve `error`. Não testa compatibilidade.
- Achou variável e o valor não cabe: `tipos incompativeis na atribuicao de '%s': esperado %s, encontrado %s`.

O retorno, quando o nome é uma variável, é o tipo da variável, inclusive depois do erro de incompatibilidade. Não é o tipo do valor e não é `error`.

Isso muda a cadeia `b = a = true`:

```clt
carteira int a = 0;
carteira float b = 0.0;
b = a = true;
```

`a = true` emite o erro e devolve `int` (o tipo de `a`). `b = <int>` cabe, porque `int` cabe em `float`. Não sai um segundo erro.

`a = naoExiste` emite "não declarada", o valor sobe como `error`, `assignable` aceita, e a atribuição devolve `int`.

---

## `analyzeIdentifier(node) string`

`Resolve` no nome.

- Não achou: `variavel '%s' nao declarada`, devolve `error`.
- `Kind != "var"`: a mesma mensagem de função usada como valor, devolve `error`.
- Variável: devolve `sym.Type`.

Não olha se o nome foi inicializado. Lê o tipo declarado.

---

## `analyzeUnary(node) string`

Só existe o menos prefixo. `analyzeAsValue` no filho.

Filho `error`: devolve `error` sem falar do operador.

Filho que não é `int` nem `float`: `operador '%s' invalido para %s` e devolve `error`.

Número: devolve o mesmo tipo. `-1` é `int`. `-1.0` é `float`.

---

## `analyzeBinary(node) string`

`analyzeAsValue` nos dois lados, sempre os dois. Um lado quebrado não impede a checagem do outro.

Se qualquer lado é `error`, devolve `error` na hora. Não emite "operação inválida".

| Operador | Aceita | Devolve |
|---|---|---|
| `+` `-` `*` `/` | os dois numéricos | `float` se algum lado é `float`, senão `int` |
| `==` `!=` | os dois do mesmo tipo, ou os dois numéricos | `bool` |
| `<` `>` `<=` `>=` | os dois numéricos | `bool` |
| qualquer outro | — | `operador '%s' desconhecido`, devolve `error` |

Fora isso: `operacao '%s' invalida entre %s e %s` e `error`.

Consequências diretas:

- `int / int` é `int`. Não há divisão real.
- `1 + 2.0` é `float`.
- `==` entre `bool` e `bool`, e entre `string` e `string`, passa porque os tipos são iguais.
- `==` entre `int` e `float` passa pelo ramo numérico.
- `==` entre `bool` e `int` cai na mensagem de operação inválida.
- `+` entre strings cai na mesma mensagem. Não há concatenação.
- `<` entre strings é erro. Comparação é só numérica.

O `default` do `switch` trata operador que o parser não deveria ter deixado passar. Ele devolve antes da mensagem genérica.

---

## `analyzeCall(node) string`

`Call.Name` é o lexema do fonte, não o concept. Por isso os testes olham as duas grafias.

### Prontas

`isPrintName`: `print` e `bater_ponto`. Não consulta a tabela. `analyzeArguments` nos argumentos (qualquer quantidade, cada um um valor) e devolve `void`.

`isInputName`: `input` e `reclamacao`. Igual, e devolve `string`. É o tipo de `nome = reclamacao()`.

Esses quatro nomes não entram na tabela. Declarar uma variável com esse nome é outro assunto: o comando `bater_ponto` vira `PrintStmt` pelo concept, e a chamada no meio da expressão usa o lexema.

### Nome de usuário

`Resolve`:

- Não achou: `funcao '%s' nao declarada`, `analyzeArguments` nos argumentos (para ainda achar erro dentro deles) e devolve `error`.
- `Kind != "func"`: `'%s' nao e uma funcao`, `analyzeArguments`, devolve `error`.

Achou função:

Para cada argumento que existe, `analyzeAsValue`. Se o índice cabe em `Params` e `assignable` falha: `chamada de '%s': argumento %d esperado %s, encontrado %s`. O número do argumento é 1-based.

Argumento extra (índice além de `Params`) é checado como valor, sem comparação de tipo. Argumento faltando não entra nesse laço.

Depois, se `len(Args) != len(Params)`: `chamada de '%s': esperado %d argumento(s), encontrado %d`.

Tipo errado e quantidade errada saem os dois, quando os dois acontecem.

O retorno é `sym.Type`, o tipo da função, mesmo com argumento ruim. `carteira int x = soma("a");` emite o erro do argumento. Se `soma` devolve `int`, a declaração de `x` não emite um segundo erro.

Chamada `void` neste caminho devolve `void`. Se alguém pediu um valor (`analyzeAsValue`), a mensagem de "expressão void" nasce lá, não aqui. O comando `avisar();` é `ExprStmt` e não passa por `analyzeAsValue`.

---

## `analyzeAsValue(node) string`

É a fronteira entre "pode ser comando" e "preciso de um valor".

Nulo devolve `error` sem mensagem.

Chama `analyze`. Se o tipo que sobe é `void`: `expressao void nao pode ser usada como valor`, na posição de `positionOf`, e devolve `error`. Qualquer outro tipo, inclusive `error`, sobe como está.

Quem passa por aqui: inicializador de variável, valor de `return`, lado direito de `=`, filho do unário, os dois lados do binário, cada item de `analyzeArguments`, condição de `expectBoolean`.

Quem chama `analyze` direto e portanto aceita `void`: lista do arquivo, lista de bloco, ramos de `if`, init/post/corpo de `for`, corpo de `while`, `ExprStmt`, corpo de função.

---

## `analyzeArguments(arguments)`

`analyzeAsValue` em cada item. O tipo é descartado. Serve para os argumentos de `PrintStmt`, `InputStmt`, e para os argumentos de uma chamada que já falhou (nome inexistente ou nome que não é função). A chamada de uma função que está na tabela não usa `analyzeArguments`: o laço de `analyzeCall` compara com `Params`.

---

## `expectBoolean(node, where)`

Nulo: volta. É a condição omitida.

`analyzeAsValue`. Se o tipo é `error` ou `bool`, volta. `error` não gera "deve ser bool".

Qualquer outro tipo: `condicao do %s deve ser bool, encontrado %s`. O `%s` é o `where` que o chamador passou: `"if"`, `"else if"`, `"for"` ou `"while"`.

`int` na condição não vira teste. Não há verdade numérica.

---

## Compatibilidade e contas

### `assignable(dst, src) bool`

Verdadeiro em três casos:

- `dst` ou `src` é `error`
- os dois tipos são iguais
- o destino é `float` e a origem é `int`

`float` no destino `int` é falso. `void` com `void` é verdadeiro por igualdade, mas o caminho de valor já transformou `void` em `error` dentro de `analyzeAsValue`. Não há nó de conversão na árvore: o tipo que sobe da conta já é o resultado, e a coerção `int` → `float` só existe nesta função.

### `isNumeric(t) bool`

`int` ou `float`.

### `bothNumeric(a, b) bool`

Os dois lados numéricos. É o predicado de `+` `-` `*` `/` e das comparações.

### `numericResult(a, b) string`

`float` se algum lado é `float`. Senão `int`.

### `isPrintName(name) bool`

`name == "print" || name == "bater_ponto"`.

### `isInputName(name) bool`

`name == "input" || name == "reclamacao"`.

---

## Um arquivo, na ordem das chamadas

```clt
carteira int n = 1;

int soma(int a, int b) {
    rescindir a + b;
}

void principal() {
    carteira float x = soma(n, 2);
    caso (x > 1.0) {
        bater_ponto(x);
    }
}
```

`Analyze` cria a tabela global e entra em `analyze(Program)`.

`declareFunctions` vê dois `FuncDecl`:

- `soma` → `{Kind: func, Type: int, Params: [int, int]}`
- `principal` → `{Kind: func, Type: void, Params: []}`

Segundo percurso.

`analyzeVariable` de `n`. O literal `1` devolve `int`. Não há duplicata. O tipo declarado é `int`. `assignable("int", "int")`. `Define` `{Kind: var, Type: int}`.

`analyzeFunction` de `soma`. `returnType` passa a `int`. Novo escopo. `defineParameter` grava `a` e `b` como variáveis `int`. O corpo não tem função, `declareFunctions` não grava nada. O `return` cai em `analyzeReturn`: destino `int`, valor é um `Binary`.

`analyzeBinary` de `+`: `analyzeIdentifier(a)` sobe `int`, `analyzeIdentifier(b)` sobe `int`, `numericResult` devolve `int`. `assignable("int", "int")`. `leaveScope`. `returnType` volta a `""`.

`analyzeFunction` de `principal`. `returnType` passa a `void`. Novo escopo, sem parâmetros. `declareFunctions` do corpo não acha função.

`analyzeVariable` de `x`. O inicializador é `Call soma`. `analyzeCall` resolve `soma` como função. Argumento 1: `Ident n` sobe até a global e acha `int`. Argumento 2: literal `int`. Quantidade 2. Devolve `int`. Destino `float`, `assignable` aceita `int` em `float`. `Define` de `x` como `float` neste escopo.

`IfStmt`. `expectBoolean` no `>`: `x` é `float`, `1.0` é `float`, comparação numérica, sobe `bool`.

O `then` é `Block`: `enterScope`, `declareFunctions` vazio, `PrintStmt`. `analyzeArguments` pede `analyzeAsValue` de `x`. A tabela de dentro não tem `x`, `Resolve` sobe e acha o `x` da função, tipo `float`. Não é `void`. `leaveScope` do bloco. `leaveScope` da função. `returnType` volta a `""`.

`errs` está vazio. `Analyze` devolve uma fatia vazia. O `main` não imprime erro.

---

## Onde a cascata para

```clt
carteira int a = 0;
a = naoExiste + true;
```

`analyzeBinary` de `+` avalia os dois lados. `naoExiste` emite `variavel 'naoExiste' nao declarada` e devolve `error`. `true` devolve `bool`. Como o esquerdo é `error`, `analyzeBinary` devolve `error` sem "operação inválida entre error e bool". `analyzeAssign` recebe `error`, `assignable("int", "error")` é verdadeiro, e não emite "tipos incompatíveis". Sobe `int`, o tipo de `a`.

Uma mensagem, a do nome. O `error` é o que segura as outras.

---

## O que esta fase deixa quieto

Não devolve a tabela e não escreve tipo no nó. `Pretty` continua mostrando a árvore do parser.

Não exige `return` em todo caminho. Não olha se a variável foi inicializada antes do uso. Não calcula constante: `1 / 0` não é erro daqui. Não reabre o fonte: linha e coluna vêm do `Pos` do nó.

Não trata `&&`, `||`, `%`, `++`, `--` nem atribuição composta. Esses lexemas já são erro do tokenizer, antes daqui.
