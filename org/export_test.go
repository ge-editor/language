package org

import (
	"strings"
	"testing"
)

const exportSample = `#+TITLE: Notes
#+AUTHOR: Me
#+STARTUP: overview
* TODO [#A] Tasks [1/2] :work:
SCHEDULED: <2026-12-03 Thu>
:PROPERTIES:
:CUSTOM_ID: tasks
:END:
Some *bold*, /italic/, =verb=, ~code~, +gone+ and _under_ text.
See [[https://example.com][the site]], [[*Other][the other]], [[#tasks]] and https://go.dev.
snake_case stays.
- [X] one
- [ ] two
  - nested
- term :: its description
1. first
2. second
** Sub
#+BEGIN_SRC go
fmt.Println("<x>")
#+END_SRC
| Name | Qty |
|------+-----|
| a    |   1 |
: fixed
-----
* Hidden :noexport:
secret
* COMMENT draft
secret too
* Other
# a comment
<<here>> [[file:other.org::*Head][other file]] [[./pic.png]]
`

func TestExportMarkdown(t *testing.T) {
	got := string(Export(rowsOf(exportSample), Markdown))
	t.Log("\n" + got)
	for _, want := range []string{
		"# Notes\n\nMe\n\n",
		"## Table of Contents\n\n- [1 TODO Tasks [1/2]](#1-todo-tasks-12-work)\n  - [1.1 Sub](#11-sub)\n- [2 Other](#2-other)\n",
		"## 1 TODO Tasks [1/2] `:work:`\n",
		"Some **bold**, *italic*, `verb`, `code`, ~~gone~~ and <u>under</u> text.",
		"[the site](https://example.com), [the other](#2-other), [tasks](#1-todo-tasks-12-work) and <https://go.dev>.",
		"snake_case stays.",
		"- [x] one\n- [ ] two\n  - nested\n- **term**: its description\n",
		"1. first\n2. second\n",
		"### 1.1 Sub\n",
		"```go\nfmt.Println(\"<x>\")\n```",
		"| Name | Qty |\n| --- | --- |\n| a | 1 |\n",
		"```\nfixed\n```",
		"---\n",
		"[other file](other.md#head)",
		"![](./pic.png)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, not := range []string{"secret", "SCHEDULED", "CUSTOM_ID", "a comment", "STARTUP", "<<here>>"} {
		if strings.Contains(got, not) {
			t.Errorf("exported %q", not)
		}
	}
}

func TestExportHTML(t *testing.T) {
	got := string(Export(rowsOf(exportSample), HTML))
	t.Log("\n" + got)
	for _, want := range []string{
		"<title>Notes</title>",
		`<h1 class="title">Notes</h1>`,
		`<h2 id="tasks">1 <span class="todo">TODO</span> Tasks [1/2] <span class="tag">work</span></h2>`,
		`<li><a href="#sub">1.1 Sub</a></li>`,
		"<b>bold</b>, <i>italic</i>, <code>verb</code>",
		`<a href="https://example.com">the site</a>`,
		`<a href="#other">the other</a>`,
		"<li><code>[X]</code> one</li>",
		"<li><code>[&#xa0;]</code> two\n<ul>\n<li>nested</li>\n</ul>\n</li>",
		"<ol>\n<li>first</li>",
		`<pre><code class="language-go">fmt.Println(&#34;&lt;x&gt;&#34;)</code></pre>`,
		"<thead>\n<tr><th>Name</th><th>Qty</th></tr>\n</thead>\n<tbody>\n<tr><td>a</td><td>1</td></tr>",
		`<a id="here"></a>`,
		`<a href="other.html#head">other file</a>`,
		`<img src="./pic.png" alt="">`,
		"<hr>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(got, "secret") {
		t.Error("noexport exported")
	}
}

func TestExportOptions(t *testing.T) {
	src := `#+OPTIONS: toc:nil num:nil H:1 todo:nil tags:nil pri:t p:t prop:t *:nil author:nil
#+AUTHOR: Me
* TODO [#A] Top :x:
SCHEDULED: <2026-12-03 Thu>
:PROPERTIES:
:ID: 1
:END:
*not bold*
** Deep
text`
	got := string(Export(rowsOf(src), Markdown))
	t.Log("\n" + got)
	for _, want := range []string{
		"# \\[#A\\] Top\n",
		"SCHEDULED: <2026-12-03 Thu>",
		"```\n:ID: 1\n```",
		"\\*not bold\\*",
		"- **Deep**\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, not := range []string{"Table of Contents", "TODO", "`:x:`", "Me", "1 "} {
		if strings.Contains(got, not) {
			t.Errorf("exported %q", not)
		}
	}

	src = "#+SELECT_TAGS: pub\n#+EXCLUDE_TAGS: draft\n* A\na text\n** B :pub:\nb text\n*** C :draft:\nc text\n* D\nd text"
	got = string(Export(rowsOf(src), Markdown))
	t.Log("\n" + got)
	for _, want := range []string{"# 1 A\n", "## 1.1 B `:pub:`\n", "b text"} {
		if !strings.Contains(got, want) {
			t.Errorf("select: missing %q", want)
		}
	}
	for _, not := range []string{"a text", "# C", "c text", "# D", "d text"} {
		if strings.Contains(got, not) {
			t.Errorf("select: exported %q", not)
		}
	}
}
