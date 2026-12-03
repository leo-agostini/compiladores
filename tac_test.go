package main

import (
	"strings"
	"testing"
)

func tacDe(t *testing.T, codigo string) string {
	t.Helper()
	arvore, erros := Parse(tokenize(codigo))
	if len(erros) > 0 {
		t.Fatalf("parse:\n%s", strings.Join(erros, "\n"))
	}
	_, errosSemanticos := Analyze(arvore)
	if len(errosSemanticos) > 0 {
		t.Fatalf("semantica:\n%s", strings.Join(errosSemanticos, "\n"))
	}
	return GerarTAC(arvore)
}

func TestTACExpressaoDaAula(t *testing.T) {
	// d = (a + b) * c  ->  soma, produto, copia para d.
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
main:
a = 5
b = 3
c = 2
t1 = a + b
t2 = t1 * c
d = t2
return d
`
	if got := tacDe(t, codigo); got != strings.TrimPrefix(esperado, "\n") {
		t.Fatalf("TAC:\n%s", got)
	}
}

func TestTACChamada(t *testing.T) {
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
soma:
t1 = a + b
return t1

main:
param 1
param 2
t2 = call soma, 2
x = t2
return x
`
	if got := tacDe(t, codigo); got != strings.TrimPrefix(esperado, "\n") {
		t.Fatalf("TAC:\n%s", got)
	}
}

func TestTACCasoPlantaoJornada(t *testing.T) {
	codigo := `
void demo() {
    carteira int horas = 44;
    caso (horas >= 44) {
        horas = horas - 1;
    } senao {
        horas = 0;
    }
    plantao (horas != 0) {
        caso (horas <= 10) {
            falta;
        }
        horas = horas - 1;
    }
    jornada (carteira int i = 0; i < 3; i = i + 1) {
        bater_ponto(i);
    }
}
`
	esperado := `
demo:
horas = 44
t1 = horas >= 44
if t1 == false goto senao_1
t2 = horas - 1
horas = t2
goto fim_caso_2
senao_1:
horas = 0
fim_caso_2:
inicio_plantao_3:
t3 = horas != 0
if t3 == false goto fim_plantao_4
t4 = horas <= 10
if t4 == false goto fim_caso_5
goto fim_plantao_4
fim_caso_5:
t5 = horas - 1
horas = t5
goto inicio_plantao_3
fim_plantao_4:
i = 0
inicio_jornada_6:
t6 = i < 3
if t6 == false goto fim_jornada_7
param i
call print, 1
t7 = i + 1
i = t7
goto inicio_jornada_6
fim_jornada_7:
`
	if got := tacDe(t, codigo); got != strings.TrimPrefix(esperado, "\n") {
		t.Fatalf("TAC:\n%s", got)
	}
}
