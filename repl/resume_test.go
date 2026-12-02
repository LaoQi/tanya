package repl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaoQi/tanya/texts"
)

// TestResumeReportsLoadedSession 是接线用例：WithResume 应在欢迎屏之后打出载入报告。
func TestResumeReportsLoadedSession(t *testing.T) {
	dir := t.TempDir()
	a := newSessTestAgent(t, dir)
	seedIntoSessionDir(t, dir, "20260101-100000.jsonl", `{"role":"user","content":"旧"}`+"\n")
	if err := a.LoadSession("20260101-100000"); err != nil {
		t.Fatal(err)
	}

	out, errb := &syncBuf{}, &syncBuf{}
	r, err := NewREPL(a, "› ", WithStreams(NewStreams(out, errb, modeRich)), WithProfile(plainProf), WithConsole(newFakeTerm()), WithResume("20260101-100000"))
	if err != nil {
		t.Fatal(err)
	}
	r.st.out.emit(KindDecor, texts.Welcome(Version, BuildTime))
	if r.resumeID != "" {
		r.st.out.emit(KindNotice, r.loadNotice(r.resumeID))
	}
	got := out.String()
	if want := "已载入会话 20260101-100000"; !strings.Contains(got, want) {
		t.Errorf("输出应含 %q:\n%s", want, got)
	}
}

// TestResumeBeforeAutoArchive 钉住顺序不变量：被恢复的会话必须在自动归档的排除面上，
// 即使它是 mtime 最老的一个（autoArchivePrompt 的 Exclude 取当前会话 id）。
func TestResumeBeforeAutoArchive(t *testing.T) {
	dir := t.TempDir()
	a := newAutoArchiveAgent(t, dir, 4, 2)
	seedAutoArchiveSessions(t, dir, 4)
	target := "202601a-000000"
	sessDir, ok := a.SessionDir()
	if !ok {
		t.Fatal("应有会话目录")
	}
	path := filepath.Join(sessDir, target+".jsonl")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("种子文件应存在: %v", err)
	}
	if err := a.LoadSession(target); err != nil {
		t.Fatal(err)
	}
	out, errb := &syncBuf{}, &syncBuf{}
	r, err := NewREPL(a, "› ", WithStreams(NewStreams(out, errb, modeRich)), WithProfile(plainProf), WithConsole(newFakeTerm()))
	if err != nil {
		t.Fatal(err)
	}
	r.autoArchivePrompt()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("当前（恢复的）会话不应被归档: %v", err)
	}
}
