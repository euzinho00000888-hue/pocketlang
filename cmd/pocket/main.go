// pocket é o compilador da linguagem PocketLang: transforma .pc em .catrobat.
// Projeto de fã, sem afiliação com a Catrobat.
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const version = "0.1.0"

const help = `PocketLang ` + version + ` — programe pro Pocket Code escrevendo código

uso:
  pocket catrobat jogo.pc              gera jogo.catrobat
  pocket catrobat jogo.pc -o saida     escolhe o arquivo de saída
  pocket checar jogo.pc                só procura erros
  pocket novo meujogo                  cria uma pasta com um projeto inicial
  pocket versao                        mostra a versão
`

const template = `projeto "%s"

ator "Gato" {
    ao_iniciar {
        diga "Olá, mundo!" por 2 segundos
        mova 100 passos
        gire 90 graus
    }

    ao_tocar {
        diga "Você me encontrou!"
    }

    sempre {
        se tecla("espaço") pressionada {
            mova 10 passos
        }
    }
}
`

func die(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "erro: "+f+"\n", a...)
	os.Exit(1)
}

func build(path string) (string, map[string][]byte) {
	src, err := os.ReadFile(path)
	if err != nil {
		die("não consegui abrir %s: %v", path, err)
	}
	prog, err := parse(string(src))
	if err != nil {
		die("%s: %v", path, err)
	}
	if prog.Name == "" {
		prog.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	xml, files, err := compile(prog, filepath.Dir(path))
	if err != nil {
		die("%s: %v", path, err)
	}
	return xml, files
}

func writeZip(out, xml string, files map[string][]byte) error {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	files["code.xml"] = []byte(xml)
	for _, name := range sortedKeys(files) {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		if _, err := w.Write(files[name]); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(help)
		return
	}
	switch args[0] {
	case "catrobat":
		var in, out string
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "-o" && i+1 < len(args):
				i++
				out = args[i]
			case in == "":
				in = args[i]
			default:
				die("não entendi %q", args[i])
			}
		}
		if in == "" {
			die("faltou o arquivo. ex: pocket catrobat jogo.pc")
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".catrobat"
		} else if !strings.HasSuffix(out, ".catrobat") {
			out += ".catrobat"
		}
		if filepath.Clean(out) == filepath.Clean(in) {
			die("a saída não pode ser o mesmo arquivo da entrada")
		}
		xml, files := build(in)
		if err := writeZip(out, xml, files); err != nil {
			die("não consegui salvar %s: %v", out, err)
		}
		fmt.Printf("pronto: %s\n", out)
	case "checar":
		if len(args) != 2 {
			die("uso: pocket checar jogo.pc")
		}
		build(args[1])
		fmt.Println("tudo certo, nenhum erro")
	case "novo":
		if len(args) != 2 {
			die("uso: pocket novo meujogo")
		}
		dir := args[1]
		if err := os.Mkdir(dir, 0o755); err != nil {
			die("não consegui criar a pasta: %v", err)
		}
		name := filepath.Base(dir)
		file := filepath.Join(dir, name+".pc")
		if err := os.WriteFile(file, []byte(fmt.Sprintf(template, strings.ReplaceAll(name, `"`, ""))), 0o644); err != nil {
			die("%v", err)
		}
		fmt.Printf("criei %s\nagora rode: pocket catrobat %s\n", file, file)
	case "versao", "versão", "--version", "-v":
		fmt.Println("PocketLang", version)
	case "ajuda", "--help", "-h":
		fmt.Print(help)
	default:
		die("comando %q não existe. Rode: pocket ajuda", args[0])
	}
}
