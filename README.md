# PocketLang

Uma linguagem de programação em português que vira projeto do Pocket Code (`.catrobat`). Feita em Go, sem dependências.

> **Aviso:** este é um projeto de fã. Não é afiliado, patrocinado nem endossado pela Catrobat ou pela equipe do Pocket Code.

## Instalar

Termux:

```sh
pkg install golang
GOBIN=$PREFIX/bin go install github.com/euzinho00000888-hue/pocketlang/cmd/pocket@latest
```

Linux/macOS (com Go 1.21+):

```sh
go install github.com/euzinho00000888-hue/pocketlang/cmd/pocket@latest
```

## Usar

```sh
pocket novo meujogo
pocket catrobat meujogo/meujogo.pc
```

```
projeto "Meu primeiro jogo"

ator "Gato" {
    imagem "gato.png"   # na mesma pasta do .pc

    ao_iniciar {
        diga "Olá, mundo!" por 2 segundos
    }

    sempre {
        se tecla("espaço") pressionada {
            mova 10 passos
        }
    }
}
```

Documentação completa: https://euzinho00000888-hue.github.io/pocketlang/ (ou abra `docs/index.html`).

## Estado

Versão 0.1. O XML gerado foi conferido contra o código-fonte e os projetos de teste do [Catroid](https://github.com/Catrobat/Catroid) (linguagem Catrobat 1.12). Se algum projeto não abrir ou não rodar no app, abra uma issue com o `.pc`.

Licença MIT.
