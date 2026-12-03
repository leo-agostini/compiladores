# Assembly no código

O TAC está em [tac.md](tac.md). Este arquivo explica [asm.go](../asm.go).

A aula pede a estratégia ingênua: cada nome do TAC mora na memória. O registrador só vive dentro de uma instrução. O alvo é RISC-V no RARS, o mesmo da aula 2: `.data`, `.text`, `la`, `lw`, `sw`, `add`, `jal`.

`GenerateAssembly(tac, parameters)` não visita a AST de novo. Lê o texto que `GenerateTAC` produziu. `parameters` vem de `signatures`, porque o TAC não lista os parâmetros da função. O `main` passa os dois.

Há duas passadas. `parseLine` transforma cada linha numa `instruction` e `reserveFromInstruction` anota os nomes que precisam de `.word`. `writeText` emite `.data` e depois `.text`. Separar as duas existe porque o `.data` tem de vir inteiro antes da primeira instrução, e um nome pode aparecer no meio do TAC.

---

## O gerador

| Campo | Para que existe |
|---|---|
| `output` | linhas do assembly, já com indentação |
| `arguments` | os `param` acumulados até o próximo `call` |
| `function` | função cujo prólogo está aberto. Vazio fora de função |
| `finished` | a função já acabou em `goto` ou `return`. Evita um `ret` dobrado |
| `hasMain`, `firstFunction` | para onde o programa entra |
| `memory` | nome do TAC para o rótulo em `.data` |
| `words` | a ordem em que os `.word` aparecem |
| `labelByLiteral`, `stringLiterals` | string literal para `str_N` e o `.asciiz` |
| `parameters` | nome da função para a lista de parâmetros, na ordem do fonte |

`operand` é um pedaço da linha. `kind` é `immediate` (`5`, e também `true`/`false` já como `1`/`0`), `text` (lexema entre aspas) ou `name`. `label` só existe na string, e aponta o `.asciiz`.

`instruction` é a linha já classificada: `empty`, `label`, `goto`, `if`, `param`, `call`, `return`, `unary`, `binary`, `copy`. `destination` é quem recebe. `left` e `right` são os operandos. `operator` é o operador.

`GenerateAssembly` devolve vazio se o TAC não tem texto. Mapa de parâmetros nulo vira mapa vazio, para a entrada da função não precisar testar nil. No fim junta com `\n`, no mesmo formato do TAC.

---

## Assinaturas

`signatures` percorre a AST e devolve `map[nome][]string`. `walkSignatures` só desce por onde uma função pode estar: arquivo, bloco, função, `if` / `recurso` / `senao`, `while`, init e corpo do `for`. O resto não contém declaração.

A lista é o nome de cada parâmetro, na ordem. `enterFunction` copia `a0` para o primeiro, `a1` para o segundo, e assim por diante. Sem esse mapa, `soma` leria `a` e `b` da memória sem ninguém ter escrito os argumentos lá. O TAC só diz `call soma, 2`.

---

## Dados e entrada

`reserveFromInstruction` é a primeira passada, chamada para cada instrução já analisada.

Rótulo que não é de controle é função. A primeira vira `firstFunction`. `main` liga `hasMain`. Cada parâmetro dessa função é reservado antes do corpo, para o `.word` existir mesmo se o parâmetro não for lido.

`reserveOperand` ignora imediato e texto. `reserveName` cria o rótulo uma vez e anexa o nome em `words`. A ordem de `words` é a ordem da primeira aparição.

`memoryLabel` decide o nome no `.data`. `t1`, `t2`, … viram `tmp_1`, `tmp_2`, para não serem o registrador `t1`. Um nome que é registrador RISC-V (`zero`, `ra`, `sp`, `a0`, …) ganha o prefixo `var_`. `la t0, sp` seria ambíguo. O restante conserva o nome do fonte: `horas` continua `horas`.

`isRegister` reconhece os nomes fixos e o padrão `a` / `t` / `s` / `x` seguido de dígitos. `isImmediate` é a checagem de "só dígitos", usada aqui e em `parseOperand`.

`writeData` emite `.data` se houver palavra ou string. Cada palavra é `.word 0`. O valor inicial não vai para o `.word`: o TAC tem a atribuição `a = 5`, e ela vira `li` + `sw`. String vira `.asciiz` com o lexema, aspas incluídas.

`writeText` emite `.text`, escolhe a entrada e percorre as instruções. A entrada é `main` se esse rótulo existe. Senão, a primeira função. Senão, `__inicio`, e nesse caso `enterFunction("__inicio")` envolve o TAC que não tem função nenhuma.

A primeira instrução é `jal entrada`, não `j`. O `j` não grava endereço de volta. O `ret` de `main` precisa voltar para `__saida`, onde `li a7, 10` e `ecall` encerram o programa no RARS. `finished` e `leaveFunction` no fim cobrem função `void` que não tem `return` no TAC: sem isso a execução cairia na função seguinte.

---

## Cada linha do TAC

`parseLine` classifica o texto. A ordem dos testes importa. `goto`, `if`, `param`, `call` e `return` são reconhecidos antes da atribuição, porque também contêm espaços. `= call` é testado antes do `=` genérico.

`splitTokens` parte o lado direito respeitando aspas e `\`. `a + b` vira três tokens. `"oi mundo"` continua um. Dois tokens começando com `-` são unário. Três tokens são binário. Um token é cópia.

`parseOperand` classifica o token. `true` e `false` viram imediatos `1` e `0`, que é o que o `beq` com `zero` entende. String repetida reusa o mesmo `str_N`. Número é imediato. O resto é nome.

`functionNameFromCall` corta no primeiro vírgula. `call soma, 2` fica `soma`. A contagem não é relida: os `param` já empilhados é que viram `a0`, `a1`, …

`translateInstruction` é o `switch` da segunda passada.

| Tipo | O que emite |
|---|---|
| `empty` | nada. A linha em branco do TAC não vai para o assembly |
| `label` de controle | o rótulo na coluna zero e `finished = false`. Dá para cair ali |
| `label` de função | `enterFunction` |
| `goto` | `j rotulo` e `finished = true` |
| `if` | carrega o operando em `t1` e `beq t1, zero, rotulo`. É o `if t == false goto` |
| `param` | só anota e guarda o operando. O load sai no `translateCall`, quando se sabe se é `jal` ou `ecall` |
| `call` | `translateCall` |
| `return` | comentário, `a0` se há valor, `emitEpilogue` |
| `unary` | carrega, `sub t1, zero, t1`, guarda |
| `binary` | carrega `t1` e `t2`, `emitBinaryOperator`, guarda |
| `copy` | carrega em `t1` e guarda no destino |

`isControlLabel` reconhece o prefixo que `tac.go` cria: `senao_`, `fim_caso_`, `inicio_plantao_`, `fim_plantao_`, `inicio_jornada_`, `fim_jornada_`. Esses rótulos ficam no meio da função. Tratar todos como função inseriria prólogo no meio do `if`.

`enterFunction` fecha a função anterior se ela não terminou em salto ou `return`, deixa uma linha em branco, emite o rótulo, salva `ra` com `addi sp, sp, -4` e `sw ra, (sp)`, e copia cada parâmetro de `aN` para a memória. No máximo oito. A cópia usa `t0` como endereço e não mexe nos `aN` ainda não copiados.

`leaveFunction` não faz nada se não há função aberta ou se `finished` já é verdadeiro. `emitEpilogue` restaura `ra`, devolve o `sp` e emite `ret`. O valor de retorno, se houve, já está em `a0`. Essas duas existem separadas porque o `return` do TAC e o fim implícito de uma função `void` compartilham o mesmo fecho.

`loadOperand` põe um operando num registrador. Imediato é `li`. String é `la` do `.asciiz`. Nome é `la t0` mais `lw`. `t0` não conserva o valor: a próxima carga escreve nele de novo.

`storeRegister` faz `la t0` no destino e `sw` do registrador. É o "devolve para a memória" da estratégia ingênua. Quem chama deixa o resultado em `t1` ou em `a0`, nunca em `t0`, porque `t0` é o endereço.

`emitBinaryOperator` escolhe a instrução com `t1` e `t2` já carregados. O resultado fica em `t1`.

| Operador do TAC | RISC-V |
|---|---|
| `+ - * /` | `add`, `sub`, `mul`, `div` |
| `<` | `slt t1, t1, t2` |
| `>` | `slt` com os operandos trocados |
| `>=` | `slt` e `xori` com 1, que inverte o bit |
| `<=` | o `>` invertido |
| `==` | `sub` e `sltiu t1, t1, 1`: o resultado é 1 só se a diferença é zero |
| `!=` | `sub` e `sltu t1, zero, t1`: 1 se a diferença não é zero |

Comparação grava 0 ou 1. O `beq` do `if` testa esse 0.

`translateCall` distingue builtin de função. `resolveBuiltin` mapeia `print` / `bater_ponto` para impressão e `input` / `reclamacao` para leitura.

`print` carrega cada argumento em `a0`. String usa `ecall` 4. O resto usa `ecall` 1, inteiro. Um `ecall` por argumento, porque o RARS imprime o que está em `a0` e o próximo argumento não pode depender de `a1` ter sobrevivido.

`input` é `ecall` 5: lê um inteiro para `a0`. Se o TAC guardou destino (`t = call input`), esse `a0` vai para a memória. O TAC não diz o tipo, e a linguagem devolve string. Aqui a leitura é inteira, que é o que a aula 2 opera.

Função de usuário carrega os argumentos em `a0` … `a7`, faz `jal` e, se há destino, guarda `a0`. Argumento além do oitavo não é passado. No fim a lista de `param` zera, para a próxima chamada não herdar a anterior.

`appendLine`, `emitInstruction` e `emitComment` são a saída. Rótulo e diretiva ficam na coluna zero. Instrução e comentário `#` ganham quatro espaços, no formato do RARS. O comentário é a linha do TAC, para dar para conferir a tradução ao lado do assembly.

---

## O que esta passagem não faz

Float não vira instrução de ponto flutuante. O TAC não carrega tipo, e a aula 2 é de palavra inteira.

Não há alocação esperta. Linear scan e coloração de grafos ficam para depois, como o slide pede: primeiro a tradução correta, com tudo na memória.

---

## Testes

[test/asm_test.go](../test/asm_test.go) exige o texto inteiro de três programas: `d = (a + b) * c`, uma chamada com parâmetros, e um `caso` / `senao`.
