package main

import (
	"strings"
	"testing"
)

func assemblyDe(t *testing.T, codigo string) string {
	t.Helper()
	arvore, erros := Parse(tokenize(codigo))
	if len(erros) > 0 {
		t.Fatalf("parse:\n%s", strings.Join(erros, "\n"))
	}
	_, errosSemanticos := Analyze(arvore)
	if len(errosSemanticos) > 0 {
		t.Fatalf("semantica:\n%s", strings.Join(errosSemanticos, "\n"))
	}
	return GerarAssembly(GerarTAC(arvore), assinaturas(arvore))
}

func TestAssemblyDaAula(t *testing.T) {
	codigo := `
int main() {
    carteira int a = 5;
    carteira int b = 3;
    carteira int c = 2;
    carteira int d = (a + b) * c;
    rescindir d;
}
`
	esperado := `
.data
a: .word 0
b: .word 0
c: .word 0
tmp_1: .word 0
tmp_2: .word 0
d: .word 0

.text
jal main
__saida:
    li a7, 10
    ecall

main:
    addi sp, sp, -4
    sw ra, (sp)
    # a = 5
    li t1, 5
    la t0, a
    sw t1, (t0)
    # b = 3
    li t1, 3
    la t0, b
    sw t1, (t0)
    # c = 2
    li t1, 2
    la t0, c
    sw t1, (t0)
    # t1 = a + b
    la t0, a
    lw t1, (t0)
    la t0, b
    lw t2, (t0)
    add t1, t1, t2
    la t0, tmp_1
    sw t1, (t0)
    # t2 = t1 * c
    la t0, tmp_1
    lw t1, (t0)
    la t0, c
    lw t2, (t0)
    mul t1, t1, t2
    la t0, tmp_2
    sw t1, (t0)
    # d = t2
    la t0, tmp_2
    lw t1, (t0)
    la t0, d
    sw t1, (t0)
    # return d
    la t0, d
    lw a0, (t0)
    lw ra, (sp)
    addi sp, sp, 4
    ret
`
	if got := assemblyDe(t, codigo); got != strings.TrimPrefix(esperado, "\n") {
		t.Fatalf("assembly:\n%s", got)
	}
}

func TestAssemblyChamada(t *testing.T) {
	codigo := `
int soma(int a, int b) {
    rescindir a + b;
}
int main() {
    carteira int x = soma(1, 2);
    rescindir x;
}
`
	esperado := `
.data
a: .word 0
b: .word 0
tmp_1: .word 0
tmp_2: .word 0
x: .word 0

.text
jal main
__saida:
    li a7, 10
    ecall

soma:
    addi sp, sp, -4
    sw ra, (sp)
    la t0, a
    sw a0, (t0)
    la t0, b
    sw a1, (t0)
    # t1 = a + b
    la t0, a
    lw t1, (t0)
    la t0, b
    lw t2, (t0)
    add t1, t1, t2
    la t0, tmp_1
    sw t1, (t0)
    # return t1
    la t0, tmp_1
    lw a0, (t0)
    lw ra, (sp)
    addi sp, sp, 4
    ret

main:
    addi sp, sp, -4
    sw ra, (sp)
    # param 1
    # param 2
    # t2 = call soma, 2
    li a0, 1
    li a1, 2
    jal soma
    la t0, tmp_2
    sw a0, (t0)
    # x = t2
    la t0, tmp_2
    lw t1, (t0)
    la t0, x
    sw t1, (t0)
    # return x
    la t0, x
    lw a0, (t0)
    lw ra, (sp)
    addi sp, sp, 4
    ret
`
	if got := assemblyDe(t, codigo); got != strings.TrimPrefix(esperado, "\n") {
		t.Fatalf("assembly:\n%s", got)
	}
}

func TestAssemblyCaso(t *testing.T) {
	codigo := `
int main() {
    carteira int horas = 44;
    carteira int extra = 0;
    caso (horas >= 44) {
        extra = 1;
    } senao {
        extra = 2;
    }
    rescindir extra;
}
`
	esperado := `
.data
horas: .word 0
extra: .word 0
tmp_1: .word 0

.text
jal main
__saida:
    li a7, 10
    ecall

main:
    addi sp, sp, -4
    sw ra, (sp)
    # horas = 44
    li t1, 44
    la t0, horas
    sw t1, (t0)
    # extra = 0
    li t1, 0
    la t0, extra
    sw t1, (t0)
    # t1 = horas >= 44
    la t0, horas
    lw t1, (t0)
    li t2, 44
    slt t1, t1, t2
    xori t1, t1, 1
    la t0, tmp_1
    sw t1, (t0)
    # if t1 == false goto senao_1
    la t0, tmp_1
    lw t1, (t0)
    beq t1, zero, senao_1
    # extra = 1
    li t1, 1
    la t0, extra
    sw t1, (t0)
    # goto fim_caso_2
    j fim_caso_2
senao_1:
    # extra = 2
    li t1, 2
    la t0, extra
    sw t1, (t0)
fim_caso_2:
    # return extra
    la t0, extra
    lw a0, (t0)
    lw ra, (sp)
    addi sp, sp, 4
    ret
`
	if got := assemblyDe(t, codigo); got != strings.TrimPrefix(esperado, "\n") {
		t.Fatalf("assembly:\n%s", got)
	}
}
