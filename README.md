# PocketLang

Uma linguagem de programação em português que vira projeto do Pocket Code (`.catrobat`). Feita em Go, sem dependências.

> **Aviso:** este é um projeto de fã. Não é afiliado, patrocinado nem endossado pela Catrobat ou pela equipe do Pocket Code.

## Instalar

Termux (não precisa instalar o Go):

```sh
ARCH=$(dpkg --print-architecture)
curl -LO https://github.com/euzinho00000888-hue/pocketlang/releases/download/v0.1.0/pocketlang_0.1.0_$ARCH.deb
pkg install ./pocketlang_0.1.0_$ARCH.deb
```

Os pacotes `.deb` de todas as versões ficam em [Releases](https://github.com/euzinho00000888-hue/pocketlang/releases). Pra atualizar, repita o comando com o número da versão nova.

Linux/macOS (com Go 1.21+), ou Termux compilando do código (`pkg install golang`):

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

## Lançar uma versão nova (pra quem mantém o projeto)

```sh
git tag v0.1.1
git push origin v0.1.1
```

O GitHub Actions compila e publica os `.deb` (aarch64, arm, x86_64 e i686) em Releases.

## Estado

Versão 0.1. O XML gerado foi conferido contra o código-fonte e os projetos de teste do [Catroid](https://github.com/Catrobat/Catroid) (linguagem Catrobat 1.12). Se algum projeto não abrir ou não rodar no app, abra uma issue com o `.pc`.

Licença MIT.
