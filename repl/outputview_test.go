package repl

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/agent"
)

func TestOutputViewStatusAndBody(t *testing.T) {
	r := &agent.Output{
		Streams: []agent.Stream{
			{Chunks: []agent.Chunk{{Data: "ok\n"}}},
			{Stderr: true, Chunks: []agent.Chunk{{Data: "boom\n"}}},
		},
		Duration: 1500 * time.Millisecond,
		ExitCode: 0,
	}
	v, ok := outputView(r, 80, 20)
	if !ok {
		t.Fatal("结构化执行结果应由通用结果视图处理")
	}
	if want := "exit 0 · 1.5s · 2 行"; v.Status != want {
		t.Errorf("状态行 = %q, want %q", v.Status, want)
	}
	if want := "  ok\n  2| boom\n"; v.Body != want {
		t.Errorf("正文 = %q, want %q", v.Body, want)
	}
}

func TestOutputViewTruncatesMiddle(t *testing.T) {
	var lines []string
	for i := 1; i <= 10; i++ {
		lines = append(lines, fmt.Sprintf("L%02d", i))
	}
	r := &agent.Output{Streams: []agent.Stream{{Chunks: []agent.Chunk{{Data: strings.Join(lines, "\n") + "\n"}}}}}
	v, _ := outputView(r, 80, 4)
	body := strings.Split(strings.Trim(v.Body, "\n"), "\n")
	if len(body) != outputHeadLines+outputTailLines {
		t.Fatalf("应保留头 %d + 尾 %d 行: %q", outputHeadLines, outputTailLines, body)
	}
	if body[0] != "  L01" || body[len(body)-1] != "  L10" {
		t.Errorf("头尾不符: %q", body)
	}
	if want := "共 10 行"; !strings.Contains(v.Status, want) {
		t.Errorf("截断时状态行应报总行数 %q: %q", want, v.Status)
	}
}

func TestOutputViewTruncationMarkerAndStatus(t *testing.T) {
	r := &agent.Output{
		Streams: []agent.Stream{{Chunks: []agent.Chunk{{Truncated: 2048}, {Data: "x\n"}}}},
		Err:     "cwd 不存在",
	}
	v, _ := outputView(r, 80, 20)
	if !strings.Contains(v.Body, "…中间省略 2048 字节…") {
		t.Errorf("捕获截断应带标记: %q", v.Body)
	}
	if !strings.Contains(v.Status, "错误: cwd 不存在") {
		t.Errorf("错误状态不符: %q", v.Status)
	}
}

func TestOutputViewRejectsNil(t *testing.T) {
	if _, ok := outputView(nil, 80, 20); ok {
		t.Error("nil Output 不应被认领，应回落纯文本")
	}
}
