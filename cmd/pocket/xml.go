package main

import (
	"fmt"
	"strings"
)

// node é um elemento XML. Se o mesmo *node aparece mais de uma vez na árvore,
// a primeira vez é escrita por inteiro e as outras viram reference="../..",
// que é como o XStream (usado pelo Catroid) guarda objetos compartilhados.
type node struct {
	tag   string
	attrs [][2]string
	text  string
	kids  []*node
}

func el(tag string, kids ...*node) *node { return &node{tag: tag, kids: kids} }
func txt(tag, text string) *node         { return &node{tag: tag, text: text} }
func (n *node) attr(k, v string) *node   { n.attrs = append(n.attrs, [2]string{k, v}); return n }
func (n *node) add(k ...*node) *node     { n.kids = append(n.kids, k...); return n }

var esc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\n", "&#xa;", "\t", "&#x9;")

func clean(s string) string {
	return esc.Replace(strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s))
}

type step struct{ seg string }

func relative(from, to []string) string {
	i := 0
	for i < len(from) && i < len(to) && from[i] == to[i] {
		i++
	}
	parts := make([]string, 0, len(from)+len(to))
	for j := i; j < len(from); j++ {
		parts = append(parts, "..")
	}
	return strings.Join(append(parts, to[i:]...), "/")
}

func render(root *node) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes" ?>` + "\n")
	seen := map[*node][]string{}
	var walk func(n *node, path []string, depth int)
	walk = func(n *node, path []string, depth int) {
		ind := strings.Repeat("  ", depth)
		if first, ok := seen[n]; ok {
			fmt.Fprintf(&b, "%s<%s reference=\"%s\"/>\n", ind, n.tag, clean(relative(path, first)))
			return
		}
		seen[n] = path
		b.WriteString(ind + "<" + n.tag)
		for _, a := range n.attrs {
			fmt.Fprintf(&b, ` %s="%s"`, a[0], clean(a[1]))
		}
		if len(n.kids) == 0 {
			b.WriteString(">" + clean(n.text) + "</" + n.tag + ">\n")
			return
		}
		b.WriteString(">\n")
		count := map[string]int{}
		for _, k := range n.kids {
			count[k.tag]++
			seg := k.tag
			if c := count[k.tag]; c > 1 {
				seg = fmt.Sprintf("%s[%d]", k.tag, c)
			}
			walk(k, append(path[:len(path):len(path)], seg), depth+1)
		}
		b.WriteString(ind + "</" + n.tag + ">\n")
	}
	walk(root, []string{root.tag}, 0)
	return b.String()
}
