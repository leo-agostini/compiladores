# Análise semântica e os testes

O código está em [semantic.go](../semantic.go). Os testes estão em [semantic_test.go](../semantic_test.go), com os programas [semantica.clt](../semantica.clt) e [semantica_erros.clt](../semantica_erros.clt).

Esta fase recebe a AST que o parser já montou e responde duas coisas: a tabela de símbolos, na ordem do fonte, e a lista de erros semânticos. A árvore não é reescrita. Nenhum nó ganha um campo de tipo. O `Pretty` continua mostrando só o que o parser construiu.

O `main`, em [tokenizer.go](../tokenizer.go), só chama `Analyze` depois de um parse limpo. Numa árvore pela metade, um nome que o parser não leu pareceria "não declarado" e esconderia o erro sintático.

```text
tokenize → Parse
  se houver erro léxico ou sintático: imprime a AST parcial e para
  Analyze(tree) → (símbolos, erros)
  imprime a tabela
  se houver erro semântico: imprime e sai com status 1
```

As regras em forma de aula estão em [semantica.md](semantica.md). Este arquivo segue o código de agora, função por função, e o que cada teste exige.

---

## O que a varredura carrega

`SemanticAnalyzer` nasce em `newSemanticAnalyzer` com uma tabela global (`parent == nil`, rótulo `"global"`). O resto fica no zero.

| Campo | Papel | Valor inicial |
|---|---|---|
| `current` | escopo de agora | tabela global |
| `returnType` | tipo de retorno da função aberta | `""`, que significa fora de função |
| `functionName` | nome da função aberta, para rotular escopos de dentro | `""` |
| `loopDepth` | quantos `for` / `while` estão abertos | `0` |
| `errs` | erros ainda sem ordenar | vazio |
| `declared` | todo símbolo inserido, mesmo de escopo já fechado | vazio |

Esses campos descem para os filhos. São o contexto. O tipo de uma expressão sobe como `string` de retorno de `analyze`. Esse é o atributo sintetizado.

| Constante | Valor | Quando sobe |
|---|---|---|
| `TypeInt` | `int` | literal inteiro, conta inteira, variável `int` |
| `TypeFloat` | `float` | literal float, conta com algum `float` |
| `TypeString` | `string` | literal string, `input` / `reclamacao` |
| `TypeBool` | `bool` | literal bool, comparação, igualdade |
| `TypeVoid` | `void` | comando, `print` / `bater_ponto`, função sem valor |
| `TypeError` | `error` | expressão que já falhou. Quem está acima aceita e não emite outro erro de tipo |

Uma entrada da tabela é um `Symbol`.

| Campo | Variável | Parâmetro | Função |
|---|---|---|---|
| `Name` | nome no fonte | nome no fonte | nome no fonte |
| `Kind` | `"var"` | `"param"` | `"func"` |
| `Type` | tipo declarado | tipo do parâmetro | tipo de retorno (`""` vira `void`) |
| `Params` | vazio | vazio | um tipo por parâmetro, na ordem do fonte |
| `Scope` | rótulo do escopo | rótulo do escopo | rótulo do escopo |
| `Line`, `Column` | posição do nome | posição do nome | posição do nome |

Variável, parâmetro e função dividem o mesmo mapa. `x = 1` e o uso de `x` recusam `Kind == "func"`. `x(...)` exige `Kind == "func"`. Parâmetro passa nos dois primeiros porque o `Kind` dele não é `"func"`. Dá para ler e atribuir a um parâmetro.

---

## Tabela de símbolos

Cada escopo é um `SymbolTable`: um mapa e o ponteiro `parent`. A busca começa no mapa local e sobe. O primeiro mapa que tem o nome ganha. É o sombreamento: o de dentro esconde o de fora.

`Define` grava só no mapa local. Não olha o pai e não recusa duplicata. Quem chama testa `current.symbols` antes. Uma segunda `Define` no mesmo nome substituiria a entrada. O código não faz isso: na duplicata ele reporta o erro e fica com a primeira.

`enterScope(scope)` cria uma tabela nova ligada à atual e guarda o rótulo. `leaveScope` volta para `parent`. Se `current` for a global (`parent == nil`), `leaveScope` não faz nada.

`defineSymbol` faz as duas gravações de uma vez: põe o rótulo do escopo atual no símbolo, chama `Define`, e acrescenta uma cópia em `declared`. A cópia sobrevive ao `leaveScope`. É ela que a tabela impressa usa.

| Lugar | Rótulo | O que mora nele |
|---|---|---|
| arquivo | `global` | variáveis e funções do arquivo |
| função `f` | `local (f)` | parâmetros e o corpo, juntos |
| `{ }` ou `jornada` dentro de `f` | `aninhado (f)` | o que está escrito ali dentro |
| `{ }` ou `jornada` fora de função | `aninhado` | o mesmo, sem nome de função |
| `if`, `while` | nenhum escopo novo | o bloco do corpo é que abre, se houver `{ }` |

O `{ }` da função é um `*Block` na AST, mas `analyzeFunction` não chama `analyze` nesse bloco. Percorre os filhos direto, ainda no escopo `local (f)`. Por isso o corpo não abre uma segunda tabela. `void f(int x) { carteira int x = 1; }` é duplicata no mesmo mapa.

Um `{ }` escrito dentro da função passa por `*Block` e aí abre `aninhado (f)`. Aí o mesmo nome sombreia. A variável do `jornada (carteira int i = ...)` nasce no escopo do `for` e morre no `leaveScope` do fim do laço. O teste vê esse `i` como `aninhado (escopos)`, não como `local`.

---

## Entrada, ordenação e tabela impressa

`Analyze(root) ([]Symbol, []string)` cria o analisador, chama `analyze(root)` e ordena as duas listas com `sort.SliceStable`: primeiro linha, na mesma linha a coluna.

A ordenação existe porque `declareFunctions` insere as funções antes do resto do escopo. No fonte de [semantica.clt](../semantica.clt), `gg` está na linha 5 e `main` na linha 7, mas `main` entra em `declared` primeiro. Sem o sort, a tabela sairia fora da ordem do fonte. O mesmo vale para o erro: a duplicata de uma função no fim do arquivo seria registrada antes do erro da primeira linha.

Cada erro vira texto assim:

- linha maior que zero: `linha %d, col %d: %s`
- linha zero: o texto puro, sem prefixo

Posição zero aparece quando o nó não tem `Pos`, ou quando o parser montou o nó no meio de um erro e deixou a posição zerada. `positionOf` usa `Position()` quando o nó implementa. Todo nó que embute `Pos` implementa. `Program`, `Block`, `IfStmt`, `ForStmt`, `WhileStmt`, `PrintStmt`, `InputStmt` e `ExprStmt` não embutem `Pos`.

`FormatSymbols` monta a tabela que o `main` imprime, com `tabwriter`:

```text
NOME  CATEGORIA  TIPO          ESCOPO           POSICAO
gg    variavel   int           global           5:14
main  funcao     int()         global           7:5
a     variavel   int           local (main)     8:18
```

`kindLabel` traduz `"func"` para `funcao`, `"param"` para `parametro`, e o resto para `variavel`. `typeLabel` numa função mostra a assinatura: `float(int, int)`. Variável e parâmetro mostram só o tipo.

`errorAt` acrescenta um `semanticError` e segue. Não para a varredura e não junta mensagens iguais. `duplicate` é o atalho da mensagem de nome repetido: o texto do chamador mais ` (linha N)`, com a linha da primeira declaração.

---

## Duas passadas em cada lista

Arquivo, bloco e corpo de função fazem a mesma coisa, nesta ordem:

1. `declareFunctions` percorre a lista e só registra `*FuncDecl`. A assinatura entra antes de qualquer uso. Recursão e chamada adiantada enxergam o nome.
2. O segundo percurso analisa cada nó de verdade: corpo, inicializador, comando.

`declareFunctions` ignora o que não é função e ignora função com nome vazio. Se o nome já está em `current.symbols` (só o mapa local), emite `'%s' ja foi declarado neste escopo` e dá `continue`. A entrada antiga fica. O corpo da segunda função ainda é analisado no segundo percurso, mas o nome de fora continua apontando para a primeira.

Tipo de retorno: `fn.Return`, ou `void` se vier vazio. O parser deixa `Return` vazio em `contratar` sem tipo depois do `)`.

Cada parâmetro na assinatura começa como `error`. Vira o tipo escrito só se o `*Param` não é nulo, o tipo não é vazio e o tipo não é `void`. Parâmetro `void` ou sem tipo fica `error` na assinatura. A chamada depois aceita qualquer argumento nesse slot, porque `assignable` trata `error` como compatível. O texto "não pode ser void" sai uma vez, em `defineParameter`.

Expressão é o contrário da declaração. `analyzeBinary` espera os dois filhos devolverem um tipo e só então decide o tipo do operador.

Comando devolve `void` no final de `analyze`, e o chamador joga esse retorno fora. Expressão devolve cedo, com `return analyzer.analyzeX(node)`.

---

## `analyze`: o despacho

Nó nulo devolve `void` e não emite erro. Quem precisa tratar buraco como falha é `analyzeAsValue`, que devolve `error` para nulo.

O `switch` não tem `default`. Nó que não está na lista (um `*Param` solto, por exemplo) cai no `return TypeVoid` do fim. Parâmetro não passa por aqui: entra por `defineParameter`.

### Programa e bloco

`*Program` chama `declareFunctions` e depois `analyze` em cada declaração, na tabela global. Não chama `enterScope`.

`*Block` faz `enterScope(nestedScope())`, `declareFunctions`, `analyze` em cada filho e `leaveScope`. É o `{ }` solto, o corpo de `if` / `while` / `for` quando o fonte tem chaves, e um bloco aninhado. O corpo direto de uma função não passa por este caso.

### Função

`analyzeFunction` guarda `returnType` e `functionName` da função de fora, porque uma função pode estar declarada dentro de outra. Calcula o retorno (`""` vira `void`), abre `local (nome)`, define cada parâmetro, e se há corpo faz `declareFunctions` mais `analyze` em cada declaração. No fim, `leaveScope` e restaura os dois campos.

Não exige `return` em todo caminho. Uma função `int` sem nenhum `rescindir` passa. Nome vazio: `declareFunctions` não registrou a função, e `analyzeFunction` ainda assim olha parâmetros e corpo. `loopDepth` não é salvo aqui. Uma função declarada dentro de um laço ainda vê o contador do laço: um `break` no corpo dela passa.

### Parâmetro

`defineParameter` volta sem erro se o parâmetro é nulo ou o nome é vazio.

Nome já no mapa local: `parametro '%s' repetido` e volta sem `Define`. Os usos daquele nome resolvem para o primeiro parâmetro.

Tipo vazio ou `void`: `parametro '%s' nao pode ser void`, e mesmo assim `Define` com `Kind: "param"` e `Type: error`. Uso desse nome devolve `error`, e a conta em volta não ganha um segundo erro de tipo.

Tipo comum: `Define` com `Kind: "param"` e o tipo escrito.

### Variável

`analyzeVariable` segue uma ordem fixa.

1. Se há inicializador, o tipo dele é `analyzeAsValue` agora. A variável ainda não está na tabela. `carteira int x = x + 1;` no escopo em que `x` é novo procura o `x` de fora. Sem `x` de fora, o uso é "não declarada". O símbolo novo entra mesmo assim, no passo final.
2. Nome vazio: volta. O inicializador já foi checado. Nada é definido.
3. Nome já em `current.symbols`: duplicata e volta sem substituir a entrada. A checagem de "tipos incompatíveis" não roda, porque o `return` acontece antes.
4. Tipo vazio ou `void`: `variavel '%s' nao pode ser void`, `Define` com `Type: error`, e volta. Não compara o inicializador com `void`.
5. Há inicializador e `assignable` falha: `tipos incompativeis na declaracao de '%s'`. A variável entra mesmo assim, com o tipo declarado. O uso seguinte vê `int`, não `error`.
6. Senão `Define` com o tipo declarado.

`int` na inicialização de `float` passa. `float` na inicialização de `int` cai no passo 5.

### Return

| `returnType` | `Value` | O que acontece |
|---|---|---|
| `""` | qualquer | `return fora de funcao`. Se há valor, `analyzeAsValue` ainda checa a expressão |
| `void` | não nulo | `return com valor em funcao void`, e `analyzeAsValue` checa a expressão |
| `void` | nulo | válido |
| outro | nulo | `return sem valor em funcao %s` |
| outro | não nulo | `analyzeAsValue`. Se `assignable` falha: `return incompativel: esperado %s, encontrado %s` |

`int` devolvido de uma função `float` passa. O contrário não.

### If, for, while, break

`*IfStmt`: `expectBoolean` na condição, analisa o `then`, cada `else if`, e o `else`. `Else` nulo vira `void` sem mensagem. `if` não abre escopo. Condição nula também não gera mensagem.

`*ForStmt`: abre escopo, analisa init, exige `bool` na condição se ela existir, analisa o passo, sobe `loopDepth` em volta do corpo, e fecha o escopo. `jornada (;;)` não tem condição: é o laço sem teste, sem erro de tipo. Init e post passam por `analyze`, não por `analyzeAsValue`. Um `void` usado ali como comando (`avisar()`) não dispara "expressão void".

`*WhileStmt`: exige `bool`, sobe `loopDepth` em volta do corpo. Não abre escopo.

`*BreakStmt`: se `loopDepth == 0`, `break fora de laco`.

### Print, input e comando de expressão

`*PrintStmt` e `*InputStmt` chamam `analyzeArguments`. São o comando (`bater_ponto(...);`, `reclamacao(...);`). Cada argumento tem de ser um valor. Lista vazia não gera erro. O tipo do comando é `void`.

Quando `print` ou `input` aparecem no meio de uma expressão, o parser monta um `*Call`, e o caminho é `analyzeCall`. O nome no `Call` é o lexema do fonte (`bater_ponto` ou `print`, `reclamacao` ou `input`), não o concept.

`*ExprStmt` chama `analyze` no filho e descarta o tipo. É o que torna `avisar();` válido: a chamada devolve `void` e ninguém pede um valor. `soma(1, 2);` também passa. O inteiro resultante é ignorado. Não há aviso de valor não usado.

---

## Expressões

### Atribuição

O valor é `analyzeAsValue`. Se `Value` é nulo, fica `error` sem mensagem, e `assignable` aceita esse `error`. Não sai "tipos incompatíveis" numa atribuição furada pelo parser.

Depois `Resolve` no nome, subindo os pais:

- Não achou: `variavel '%s' nao declarada` e devolve `error`.
- Achou e `Kind == "func"`: `'%s' e uma funcao; chame com '%s(...)'` e devolve `error`.
- Achou variável ou parâmetro e o valor não cabe: `tipos incompativeis na atribuicao de '%s'`.

Quando o nome é variável ou parâmetro, o retorno é o tipo desse símbolo, inclusive depois do erro de incompatibilidade. Não é o tipo do valor e não é `error`.

```clt
carteira int a = 0;
carteira float b = 0.0;
b = a = true;
```

`a = true` emite o erro e devolve `int`. `b = <int>` cabe, porque `int` cabe em `float`. Não sai um segundo erro. `a = naoExiste` emite "não declarada", o valor sobe como `error`, e a atribuição devolve `int`.

### Nome

`Resolve`. Nome ausente: `variavel '%s' nao declarada` e `error`. Função: a mesma mensagem de "chame com `(...)`" e `error`. Variável ou parâmetro: devolve `sym.Type`. Não olha se o nome foi inicializado.

### Menos unário

`analyzeAsValue` no filho. Filho `error`: devolve `error` sem falar do operador. Filho que não é `int` nem `float`: `operador '%s' invalido para %s`. Número: devolve o mesmo tipo. `-1` é `int`. `-1.0` é `float`.

### Operação binária

`analyzeAsValue` nos dois lados, sempre os dois. Um lado quebrado não impede a checagem do outro. Se qualquer lado é `error`, devolve `error` na hora e não emite "operação inválida".

| Operador | Aceita | Devolve |
|---|---|---|
| `+` `-` `*` `/` | os dois numéricos | `float` se algum lado é `float`, senão `int` |
| `==` `!=` | os dois do mesmo tipo, ou os dois numéricos | `bool` |
| `<` `>` `<=` `>=` | os dois numéricos | `bool` |
| qualquer outro | — | `operador '%s' desconhecido` e `error` |

Fora isso: `operacao '%s' invalida entre %s e %s`.

Consequências diretas:

- `int / int` é `int`. Não há divisão real.
- `1 + 2.0` é `float`.
- `==` entre `bool` e `bool`, e entre `string` e `string`, passa porque os tipos são iguais.
- `==` entre `int` e `float` passa pelo ramo numérico.
- `==` entre `string` e `int` é operação inválida.
- `+` entre strings é operação inválida. Não há concatenação.
- `<` entre `bool` ou entre `string` é erro. Comparação é só numérica.

### Chamada

`print` e `bater_ponto` não consultam a tabela. `analyzeArguments` nos argumentos, qualquer quantidade, e o resultado é `void`. `input` e `reclamacao` fazem o mesmo e devolvem `string`. Esses quatro nomes não entram na tabela. A checagem do nome acontece antes do `Resolve`, então uma função de usuário com um desses nomes não é a que a chamada encontra.

Nome de usuário:

- Não achou: `funcao '%s' nao declarada`, `analyzeArguments` nos argumentos (para ainda achar erro dentro deles) e `error`.
- `Kind != "func"`: `'%s' nao e uma funcao`, `analyzeArguments` e `error`.

Achou função: para cada argumento, `analyzeAsValue`. Se o índice cabe em `Params` e `assignable` falha, emite `chamada de '%s': argumento %d esperado %s, encontrado %s`. O número do argumento começa em 1. Argumento extra é checado como valor, sem comparação de tipo. Argumento faltando não entra nesse laço.

Depois, se a quantidade não bate: `chamada de '%s': esperado %d argumento(s), encontrado %d`. Tipo errado e quantidade errada saem os dois, quando os dois acontecem.

O retorno é o tipo da função, mesmo com argumento ruim. `carteira int x = soma("a");` emite o erro do argumento. Se `soma` devolve `int`, a declaração de `x` não emite um segundo erro. Chamada `void` devolve `void`. Se alguém pediu um valor, a mensagem de "expressão void" nasce em `analyzeAsValue`, não aqui.

### Fronteira entre comando e valor

`analyzeAsValue` é essa fronteira. Nulo devolve `error` sem mensagem. Chama `analyze`. Se o tipo que sobe é `void`, emite `expressao void nao pode ser usada como valor` e devolve `error`. Qualquer outro tipo, inclusive `error`, sobe como está.

Passa por `analyzeAsValue`: inicializador, valor de `return`, lado direito de `=`, filho do unário, os dois lados do binário, cada item de `analyzeArguments`, condição de `expectBoolean`.

Chama `analyze` direto, e portanto aceita `void`: lista do arquivo, lista de bloco, ramos de `if`, init / post / corpo de `for`, corpo de `while`, `ExprStmt`, corpo de função.

`analyzeArguments` é `analyzeAsValue` em cada item, com o tipo descartado. Serve para os argumentos de `PrintStmt`, `InputStmt`, e para os argumentos de uma chamada que já falhou. A chamada de uma função que está na tabela não usa `analyzeArguments`: o laço de `analyzeCall` compara com `Params`.

`expectBoolean` volta logo se a condição é nula. `analyzeAsValue`. Se o tipo é `error` ou `bool`, volta. Qualquer outro: `condicao do %s deve ser bool, encontrado %s`. O `%s` é `"if"`, `"else if"`, `"for"` ou `"while"`. `int` na condição não vira teste. Não há verdade numérica.

---

## Compatibilidade

`assignable(dst, src)` é verdadeiro em três casos:

- `dst` ou `src` é `error`
- os dois tipos são iguais
- o destino é `float` e a origem é `int`

`float` no destino `int` é falso. Não há nó de conversão na árvore. A coerção `int` → `float` só existe nesta função, mais a promoção da conta em `numericResult`: se algum lado de `+` `-` `*` `/` é `float`, o resultado é `float`.

`isNumeric` é `int` ou `float`. `bothNumeric` exige os dois.

---

## Onde a cascata para

```clt
carteira int a = 0;
a = naoExiste + true;
```

`analyzeBinary` avalia os dois lados. `naoExiste` emite `variavel 'naoExiste' nao declarada` e devolve `error`. `true` devolve `bool`. Como o esquerdo é `error`, a soma devolve `error` sem "operação inválida". `analyzeAssign` recebe `error`, `assignable("int", "error")` é verdadeiro, e não emite "tipos incompatíveis". Sobe `int`, o tipo de `a`.

Uma mensagem, a do nome. O `error` é o que segura as outras.

O caso com dois nomes ausentes continua emitindo os dois, porque cada `Ident` gera o seu antes de a conta desistir:

```clt
carteira int e = (z + 1) * 2 + w2;
```

`z` falha, a soma interna vira `error`, a multiplicação devolve `error` sem mensagem nova, e `w2` ainda é avaliado. Saem duas mensagens de "não declarada".

---

## Um arquivo válido, na ordem das chamadas

Trecho de [semantica.clt](../semantica.clt):

```clt
carteira int gg = 4;

int main() {
    carteira int a = 5;
    carteira int b = a + 2;
    caso (b > a) {
        carteira int c = 4 + b;
        a = a + c + gg;
    }
    rescindir a;
}
```

`Analyze` cria a tabela global e entra em `analyze(Program)`.

`declareFunctions` vê `main` e as outras funções do arquivo antes de qualquer corpo. `main` entra como `{Kind: func, Type: int, Params: []}`. `gg` ainda não está na tabela: variável entra no segundo percurso.

`analyzeVariable` de `gg`. O literal `4` devolve `int`. `assignable("int", "int")`. `Define` com escopo `global`.

`analyzeFunction` de `main`. `returnType` passa a `int`, `functionName` a `main`. Novo escopo `local (main)`, sem parâmetros.

`a` e `b` nascem nesse escopo. `b = a + 2` resolve `a` no mapa local, os dois lados são `int`, a soma devolve `int`.

O `caso` pede `bool`. `b > a` é comparação numérica e sobe `bool`. O `then` é `*Block`: `enterScope("aninhado (main)")`, `c` é definido ali, `a = a + c + gg` resolve `a` subindo até `local (main)` e `gg` até `global`. `leaveScope` do bloco.

`rescindir a` está numa função `int`, o valor é `int`, `assignable` aceita. `leaveScope` da função. `returnType` e `functionName` voltam ao que eram.

No mesmo arquivo, `fatorial` já está na tabela global quando o corpo chama `fatorial(n - 1)`. `foo` chama `bar` mesmo com `bar` escrita depois, porque as duas assinaturas entraram em `declareFunctions` antes dos corpos. `carteira float m = total` passa pela coerção `int` → `float`. `m / qtd` promove para `float` porque `m` é `float`.

---

## O que esta fase deixa quieto

Não exige `return` em todo caminho. Não olha se a variável foi inicializada antes do uso. Não calcula constante: `1 / 0` não é erro daqui. Não reabre o fonte: linha e coluna vêm do `Pos` do nó.

Não trata `&&`, `||`, `%`, `++`, `--` nem atribuição composta. Esses lexemas já são erro do tokenizer, antes daqui.

---

## `semantic_test.go`

São dois testes e um helper. Os dois programas `.clt` são a especificação. O teste não monta AST na mão: passa pelo tokenizer e pelo parser, e só então chama `Analyze`. Se o arquivo nem parseia, `t.Fatalf` e a semântica não chega a rodar. Isso trava a regra do `main`: análise semântica só em parse limpo.

```text
go test ./...
```

### `analyzeFile`

Lê o arquivo, faz `Parse(tokenize(...))` e, sem erro léxico ou sintático, devolve três coisas: o fonte como `string`, a lista de `Symbol` e a lista de mensagens. `t.Helper()` faz o `Fatalf` apontar para o teste que chamou, não para a linha do helper.

### `TestSemanticaValida`

Roda [semantica.clt](../semantica.clt). Exige lista de erros vazia. Qualquer mensagem derruba o teste e imprime o que veio.

A tabela não é comparada inteira. O teste monta um conjunto com a chave `nome categoria tipo escopo`, usando `kindLabel` e `typeLabel`, as mesmas funções da tabela impressa. Depois exige que estas entradas existam:

| Chave exigida | De onde vem no fonte |
|---|---|
| `gg variavel int global` | `carteira int gg` no arquivo |
| `main funcao int() global` | `int main()` |
| `a variavel int local (main)` | corpo de `main`, mesmo escopo dos parâmetros |
| `b variavel int local (main)` | idem |
| `c variavel int aninhado (main)` | `{ }` do `caso` dentro de `main` |
| `fatorial funcao int(int) global` | a assinatura, com um `int` |
| `n parametro int local (fatorial)` | parâmetro no escopo da função, `Kind` `"param"` |
| `media funcao float(int, int) global` | retorno `float`, dois `int` |
| `x variavel int local (escopos)` | `x` do corpo de `escopos` |
| `x variavel int aninhado (escopos)` | `x` do bloco interno, sombreando o de fora |
| `i variavel int aninhado (escopos)` | `carteira int i` do `jornada` |

O comentário no teste chama isso de "a tabela do slide 19, mais parâmetro, sombreamento e for". `foo`, `bar`, `avisar`, `y`, `z`, `nome` e os parâmetros de `media` também entram na tabela de verdade. O teste não os cobra. Faltar uma das chaves acima falha e imprime `FormatSymbols` inteira, para ver o que foi gerado. Sobra não falha.

Esse teste segura, ao mesmo tempo, o programa válido (zero erros: recursão, chamada adiantada, coerção, `reclamacao` devolvendo `string`, `bater_ponto` como comando) e o rótulo de cada escopo.

### `TestSemanticaErros`

Roda [semantica_erros.clt](../semantica_erros.clt). O fonte carrega o resultado esperado num comentário de fim de linha:

```clt
rescindir "dois"; // espera: return incompativel: esperado int, encontrado string
carteira int e = (z + 1) * 2 + w2; // espera: variavel 'z' nao declarada | variavel 'w2' nao declarada
```

`esperaRe` é `//\s*espera:\s*(.+)`. Para cada linha do fonte que casa, o teste parte o miolo em ` | `, tira o espaço das pontas e guarda `linha N: mensagem`, com `N` igual ao número da linha no arquivo (o índice do `Split` mais um). Se nenhum comentário aparecer, o teste falha na hora: um arquivo de erros vazio não conta como sucesso.

Do lado do analisador, a coluna sai fora. `linhaRe` troca `linha 12, col 5: ` por `linha 12: `. O comentário marca a linha, não a coluna. Por isso a mensagem do `// espera:` tem de ser o texto exato que `errorAt` montou, sem o prefixo de posição, e tem de estar na mesma linha do nó que gerou o erro.

As duas listas são ordenadas com `sort.Strings` e comparadas como um texto só. A ordem do ` | ` no comentário não precisa seguir a ordem em que os erros foram emitidos. Duas mensagens iguais na mesma linha contam duas vezes.

Se divergir, `diff` separa o que falta e o que sobra, contando repetição. O mapa soma um para cada esperado e tira um para cada obtido. O que resta positivo faltou. O que resta negativo sobrou. A ordem dessas duas listas na mensagem de falha não é estável, porque a iteração do mapa não é.

### O que [semantica_erros.clt](../semantica_erros.clt) cobre

O arquivo é um programa só, com um `// espera:` por verificação. `soma` no topo é a função válida que as chamadas ruins usam.

| Trecho | O que o comentário trava |
|---|---|
| `rescindir "dois"` em `int dobro` | retorno de outro tipo |
| `rescindir 1` em `void nada` | valor em função `void` |
| `rescindir;` em `int semValor` | retorno vazio em função com tipo |
| uso de `y` depois do bloco | nome morre no `leaveScope` |
| `a + z` | nome não declarado, sem erro extra na soma |
| segunda `carteira int a` | duplicata, com a linha da primeira |
| `int` inicializado com `bool`, `string` ou `float` | incompatível na declaração |
| `float` com `string`, `bool` com conta `float` | o tipo esperado é o da variável |
| `3 + registrado`, `"a" + "b"`, `"a" == 1`, `registrado < pj` | operação inválida |
| `-registrado` | menos unário em não-número |
| `caso (a)` e `plantao (a + 1)` | condição tem de ser `bool` |
| `soma(3, "texto")`, `soma(3)`, `soma(3, 4, 5)` | argumento e quantidade |
| `naoexiste(1)`, `a(1)`, `soma` sem chamada | função ausente, variável chamada, função usada como valor |
| `nada()` lido como valor | expressão `void` |
| `(z + 1) * 2 + w2` | dois "não declarada", sem cascata no meio |
| `int p, int p` | parâmetro repetido, citando a linha do primeiro |
| `carteira int n` no corpo de `h(int n)` | parâmetro e corpo no mesmo escopo |
| segunda `void soma` e `carteira int soma` | função e variável dividem o nome |
| `carteira int auto = auto` | o inicializador não vê a própria variável |
| `rescindir 1` e `falta` no arquivo | `return` e `break` fora de lugar |

Para cobrir um caso novo: uma linha que gera exatamente aquelas mensagens, com `// espera:` na mesma linha. Se a mensagem do código mudar uma letra, este teste quebra.

---

## Mapa rápido de quem chama quem

```text
main (parse limpo) ou analyzeFile
  Analyze
    analyze(Program)
      declareFunctions
      analyze em cada declaração
        analyzeFunction
          defineParameter
          declareFunctions do corpo
          analyze de cada declaração do corpo
        analyzeVariable → analyzeAsValue no inicializador
        Block → enterScope, declareFunctions, analyze, leaveScope
        If / While → expectBoolean, analyze
        For → enterScope, analyze, expectBoolean, loopDepth, leaveScope
        analyzeReturn → analyzeAsValue
        BreakStmt
        PrintStmt / InputStmt → analyzeArguments → analyzeAsValue
        ExprStmt → analyze
        analyzeAssign / analyzeBinary / analyzeUnary / analyzeCall / analyzeIdentifier
    ordena declared e errs
    formata as mensagens
  FormatSymbols, no main e na falha de TestSemanticaValida
```
