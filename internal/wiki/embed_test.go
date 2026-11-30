package wiki

import "testing"

func TestSectionEmbedReferences(t *testing.T) {
	text := "![[笔记#架构]]\n![[notes/计划.md#进度|说明]]\n![[image.png]]"
	refs := Embeds(text)
	if len(refs) != 2 || refs[0].Target != "笔记" || refs[0].Heading != "架构" || refs[1].Heading != "进度" {
		t.Fatalf("unexpected references: %+v", refs)
	}
	got, changed := Rename(text, "笔记", "设计")
	if !changed || got != "![[设计#架构]]\n![[notes/计划.md#进度|说明]]\n![[image.png]]" {
		t.Fatalf("rename: %q", got)
	}
}

func TestSectionEmbedHeadingAllowsColon(t *testing.T) {
	target, heading, ok := ParseSectionRef("AuditSource#API: v2")
	if !ok || target != "AuditSource" || heading != "API: v2" {
		t.Fatalf("ParseSectionRef() = %q, %q, %v", target, heading, ok)
	}
}

func TestSectionEmbedsIgnoreLiteralSyntax(t *testing.T) {
	for _, text := range []string{"`![[Note#Title]]`", "``![[Note#Title]]``", "```md\n![[Note#Title]]\n```", "~~~\n![[Note#Title]]\n~~~", "    ![[Note#Title]]", "\\![[Note#Title]]", "<!-- ![[Note#Title]] -->", "![[photo.png#Title]]", "![[file.pdf#page=2]]"} {
		if refs := Embeds(text); len(refs) != 0 {
			t.Errorf("literal %q: %+v", text, refs)
		}
	}
}

func TestOpenEmbed(t *testing.T) {
	start, typed, embed, ok := Open("![[日记模板#这")
	if !ok || !embed || start != 1 || typed != "日记模板#这" {
		t.Fatalf("Open embed = %d %q %v %v", start, typed, embed, ok)
	}
	_, _, embed, ok = Open("[[日记模板")
	if !ok || embed {
		t.Fatalf("Open link flagged as embed")
	}
}
