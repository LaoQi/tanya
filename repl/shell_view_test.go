package repl

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/texts"
)

func TestShellArgsViewKeepsMultiline(t *testing.T) {
	args := `{"command":"cat > a <<'EOF'\n  line one \n\nline two\nEOF"}`
	v, _ := shellArgsView(args, 80)
	if v.Inline != "" {
		t.Errorf("多行命令不应内联: %q", v.Inline)
	}
	var body []string
	for _, l := range v.Body {
		body = append(body, strings.TrimPrefix(l, commandPrefix))
	}
	if got, want := strings.Join(body, "\n"), "cat > a <<'EOF'\n  line one \n\nline two\nEOF"; got != want {
		t.Errorf("多行命令应保留换行与缩进（只去首尾空行）: got %q, want %q", got, want)
	}
}

func TestShellArgsViewCwd(t *testing.T) {
	cases := []struct {
		label, args string
		wantCwd     string
		wantCmd     string
	}{
		{"未指定 cwd", `{"command":"ls -la"}`, "", "ls -la"},
		{"显式 cwd 原样", `{"command":"ls","cwd":"/tmp/abc"}`, "/tmp/abc", "ls"},
		{"cwd 相对路径", `{"command":"ls","cwd":"sub"}`, "sub", "ls"},
		{"cwd 带空白", `{"command":"ls","cwd":" /tmp/a "}`, "/tmp/a", "ls"},
		{"cwd 空串", `{"command":"ls","cwd":""}`, "", "ls"},
	}
	for _, c := range cases {
		v, _ := shellArgsView(c.args, 80)
		body := strings.Join(v.Body, "\n")
		if c.wantCwd == "" {
			if strings.Contains(body, "cwd") || strings.Contains(body, "timeout") {
				t.Errorf("%s: 不应出现 cwd/timeout 行: %q", c.label, body)
			}
			if v.Inline != c.wantCmd {
				t.Errorf("%s: 应内联命令: got %q, want %q", c.label, v.Inline, c.wantCmd)
			}
			continue
		}
		want := cwdPrefix + c.wantCwd + "\n" + commandPrefix + c.wantCmd
		if body != want || v.Inline != "" {
			t.Errorf("%s: got (%q, %q), want (%q, 内联为空)", c.label, body, v.Inline, want)
		}
	}
	bad, _ := shellArgsView(`{bad`, 80)
	if bad.Inline != `{bad` || len(bad.Body) != 1 || bad.Body[0] != commandPrefix+`{bad` {
		t.Errorf("坏 JSON 应原样展示: %+v", bad)
	}
	if empty, _ := shellArgsView(`{}`, 80); empty.Inline != "" || len(empty.Body) != 0 {
		t.Errorf("空参数不应产生任何行: %+v", empty)
	}
}

func TestShellArgsViewCommandOmitted(t *testing.T) {
	var lines []string
	for i := 1; i <= 12; i++ {
		lines = append(lines, fmt.Sprintf("step-%02d", i))
	}
	args, _ := json.Marshal(map[string]string{"command": strings.Join(lines, "\n")})
	v, ok := shellArgsView(string(args), 80)
	if !ok {
		t.Fatal("自带视图应处理 run_shell 参数")
	}
	body := v.Body
	if len(body) != present.MaxLines {
		t.Fatalf("命令行数应为上限 %d，实际 %d: %q", present.MaxLines, len(body), body)
	}
	wantOmitted := fmt.Sprintf(texts.MsgToolCmdOmittedFmt, 12-present.HeadLines-present.TailLines)
	if body[present.HeadLines] != commandPrefix+wantOmitted {
		t.Errorf("省略行 = %q, want %q", body[present.HeadLines], commandPrefix+wantOmitted)
	}
	if body[0] != commandPrefix+"step-01" || body[len(body)-1] != commandPrefix+"step-12" {
		t.Errorf("应保留头尾: %q", body)
	}
}

func TestShellTitle(t *testing.T) {
	cases := []struct {
		label, in, want string
	}{
		{"内置解释器", "vbash", "vbash$"},
		{"系统 shell", "bash", "bash$"},
		{"带空白", " zsh ", "zsh$"},
		{"空串回落工具名", "", ""},
		{"纯空白回落工具名", "   ", ""},
	}
	for _, c := range cases {
		if got := shellTitle(c.in); got != c.want {
			t.Errorf("%s: shellTitle(%q) = %q, want %q", c.label, c.in, got, c.want)
		}
	}
	v := ShellView("fish")
	if v.Title != "fish$" || v.Args == nil {
		t.Errorf("ShellView 应带上带 $ 的标题与参数区回调: %+v", v)
	}
	if got := ShellView("").Title; got != "" {
		t.Errorf("空 shell 名不应给标题: %q", got)
	}
}
