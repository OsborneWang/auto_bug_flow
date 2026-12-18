package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseResultBlock(t *testing.T) {
	text := "修复完成，说明如下。\n\n```bugflow-result\n{\"status\":\"ready_for_acceptance\",\"summary\":\"修复了权限过滤\",\"preview_url\":\"http://192.0.2.10:8020\",\"ports\":[8020,8021],\"db_name\":\"bugflow_bug_123\",\"tests\":[\"go test ./... ok\"],\"questions\":[]}\n```\n"
	res, err := ParseResultBlock(text)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ready_for_acceptance" || res.Summary != "修复了权限过滤" || res.PreviewURL != "http://192.0.2.10:8020" || len(res.Ports) != 2 || len(res.Tests) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	// Multiple blocks: last one wins.
	text2 := "```bugflow-result\n{\"status\":\"failed\",\"summary\":\"x\"}\n```\n重试后：\n```bugflow-result\n{\"status\":\"needs_input\",\"summary\":\"需要确认\",\"questions\":[\"用哪个字段?\"]}\n```"
	res2, err := ParseResultBlock(text2)
	if err != nil || res2.Status != "needs_input" || len(res2.Questions) != 1 {
		t.Fatalf("last block not used: %+v %v", res2, err)
	}
	// Invalid status -> error.
	if _, err := ParseResultBlock("```bugflow-result\n{\"status\":\"weird\",\"summary\":\"x\"}\n```"); err == nil {
		t.Error("expected invalid status error")
	}
	// Missing block -> error.
	if _, err := ParseResultBlock("普通文本，没有结果块"); err == nil {
		t.Error("expected missing block error")
	}
	// Loose JSON fallback.
	loose := "结果如下 {\"status\":\"ready_for_acceptance\",\"summary\":\"没有围栏也可解析\",\"ports\":[8040,8041]} 谢谢"
	res3, err := ParseResultBlock(loose)
	if err != nil || res3.Summary != "没有围栏也可解析" {
		t.Fatalf("loose fallback failed: %+v %v", res3, err)
	}
}

func TestStreamParserParsesToolAndAssistantEvents(t *testing.T) {
	var text, toolStart, toolEnd string
	p := NewStreamParser(StreamCallbacks{
		OnTextDelta: func(d string) { text += d },
		OnToolStart: func(a ToolAction) { toolStart = a.Tool + ":" + a.ArgsSummary },
		OnToolEnd:   func(a ToolAction) { toolEnd = a.Tool + ":" + a.ResultSummary },
	})
	lines := []string{
		`{"type":"session","version":3,"id":"sess-1","timestamp":"2026-01-01T00:00:00.000Z","cwd":"/tmp"}`,
		`{"type":"turn_start"}`,
		`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"你好"}}`,
		`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"世界"}}`,
		`{"type":"tool_execution_start","toolCallId":"c1","toolName":"bash","args":{"command":"ls -la"}}`,
		`{"type":"tool_execution_end","toolCallId":"c1","toolName":"bash","result":{"content":[{"type":"text","text":"file1\nfile2"}]},"isError":false,"durationMs":12}`,
		`{"type":"message_end","message":{"role":"assistant","provider":"openai","model":"gpt-4.1-mini","thinkingLevel":"max","stopReason":"stop","content":[{"type":"text","text":"最终答复"}]}}`,
		`{"type":"agent_settled"}`,
	}
	for _, l := range lines {
		p.HandleLine(l)
	}
	if p.SessionID != "sess-1" {
		t.Errorf("session id = %q", p.SessionID)
	}
	if text != "你好世界" {
		t.Errorf("streamed text = %q", text)
	}
	if toolStart != "bash:ls -la" {
		t.Errorf("tool start = %q", toolStart)
	}
	if !strings.Contains(toolEnd, "file1") {
		t.Errorf("tool end = %q", toolEnd)
	}
	if p.FinalText != "最终答复" || len(p.Assistant) != 1 {
		t.Errorf("final = %q assistant=%d", p.FinalText, len(p.Assistant))
	}
	obs := p.Assistant[0]
	if obs.Model != "gpt-4.1-mini" || obs.Provider != "openai" || obs.ThinkingLevel != "max" {
		t.Errorf("observation = %+v", obs)
	}
}

func writeSession(t *testing.T, dir, sid, provider, model, thinking string) string {
	t.Helper()
	path := filepath.Join(dir, "2026-01-01T00-00-00.000Z_"+sid+".jsonl")
	content := `{"type":"session","version":3,"id":"` + sid + `","timestamp":"2026-01-01T00:00:00.000Z","cwd":"/tmp"}` + "\n" +
		`{"type":"model_change","id":"m1","parentId":null,"provider":"` + provider + `","modelId":"` + model + `"}` + "\n" +
		`{"type":"thinking_level_change","id":"t1","parentId":"m1","thinkingLevel":"` + thinking + `"}` + "\n" +
		`{"type":"message","id":"a1","parentId":"t1","message":{"role":"assistant","provider":"` + provider + `","model":"` + model + `","thinkingLevel":"` + thinking + `","stopReason":"stop","content":[{"type":"text","text":"ok"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func sampleParser() *StreamParser {
	p := NewStreamParser(StreamCallbacks{})
	p.HandleLine(`{"type":"message_end","message":{"role":"assistant","provider":"openai","model":"gpt-4.1-mini","thinkingLevel":"max","stopReason":"stop","content":[{"type":"text","text":"ok"}]}}`)
	return p
}

func TestVerifyRunPassesWithMatchingEvidence(t *testing.T) {
	dir := t.TempDir()
	sf := writeSession(t, dir, "sess-ok", "openai", "gpt-4.1-mini", "max")
	v := VerifyRun(VerifyInput{
		Runtime: "pi", ExpectedProvider: "openai", ExpectedModel: "gpt-4.1-mini", ExpectedThinking: "max",
		SessionID: "sess-ok", SessionFile: sf, Parser: sampleParser(), Stderr: "",
	})
	if !v.OK {
		t.Fatalf("expected verification ok, checks=%+v error=%s", v.Checks, v.Error)
	}
	if v.ResolvedModelIsFallback {
		t.Error("fallback should be false")
	}
	if !v.FallbackConfirmed {
		t.Error("fallback should be confirmed")
	}
}

func TestVerifyRunFailClosedCases(t *testing.T) {
	dir := t.TempDir()
	sf := writeSession(t, dir, "sess-1", "openai", "gpt-4.1-mini", "max")
	base := VerifyInput{Runtime: "pi", ExpectedProvider: "openai", ExpectedModel: "gpt-4.1-mini", ExpectedThinking: "max", SessionID: "sess-1", SessionFile: sf, Parser: sampleParser()}

	// 1. Wrong thinking level in events.
	p := NewStreamParser(StreamCallbacks{})
	p.HandleLine(`{"type":"message_end","message":{"role":"assistant","provider":"openai","model":"gpt-4.1-mini","thinkingLevel":"high","stopReason":"stop","content":[{"type":"text","text":"ok"}]}}`)
	in := base
	in.Parser = p
	v := VerifyRun(in)
	if v.OK || !strings.Contains(v.Error, "思考等级") {
		t.Errorf("expected thinking failure, got ok=%v err=%q", v.OK, v.Error)
	}

	// 2. Different model (fallback) in events.
	p2 := NewStreamParser(StreamCallbacks{})
	p2.HandleLine(`{"type":"message_end","message":{"role":"assistant","provider":"openai","model":"cn:other-model","thinkingLevel":"max","stopReason":"stop","content":[{"type":"text","text":"ok"}]}}`)
	in.Parser = p2
	v = VerifyRun(in)
	if v.OK || !strings.Contains(v.Error, "模型") {
		t.Errorf("expected model failure, got ok=%v err=%q", v.OK, v.Error)
	}
	if !v.ResolvedModelIsFallback {
		t.Error("model mismatch should be flagged as fallback")
	}

	// 3. Fallback warning on stderr.
	in.Parser = sampleParser()
	in.Stderr = "Warning: Could not restore model x/y. Using a/b."
	v = VerifyRun(in)
	if v.OK || !strings.Contains(v.Error, "回退") {
		t.Errorf("expected fallback warning failure, got ok=%v err=%q", v.OK, v.Error)
	}

	// 4. Missing session file.
	in = base
	in.SessionFile = filepath.Join(dir, "missing.jsonl")
	v = VerifyRun(in)
	if v.OK || !strings.Contains(v.Error, "会话文件") {
		t.Errorf("expected session failure, got ok=%v err=%q", v.OK, v.Error)
	}

	// 5. Session thinking differs.
	sfBad := writeSession(t, dir, "sess-1", "openai", "gpt-4.1-mini", "low")
	in = base
	in.SessionFile = sfBad
	v = VerifyRun(in)
	if v.OK {
		t.Error("expected session thinking mismatch failure")
	}

	// 6. No assistant response.
	pEmpty := NewStreamParser(StreamCallbacks{})
	in = base
	in.Parser = pEmpty
	v = VerifyRun(in)
	if v.OK || !strings.Contains(v.Error, "assistant") {
		t.Errorf("expected assistant failure, got ok=%v err=%q", v.OK, v.Error)
	}
}

func TestSplitModel(t *testing.T) {
	p, m := SplitModel("openai/gpt-4.1-mini")
	if p != "openai" || m != "gpt-4.1-mini" {
		t.Fatalf("split = %q / %q", p, m)
	}
}

func TestBuildCommandIncludesImageAttachmentsForPi(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake-pi")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := NewService(nil, nil, nil)
	profile := DefaultProfiles()[0]
	profile.Executable = exe
	_, args, _, err := svc.BuildCommand(profile, BuildOptions{
		SessionID: "s1", SessionDir: dir, Prompt: "看图片",
		ImagePaths: []string{"/data/attachments/1/a.png", "/data/attachments/1/b.png"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep < 0 || sep+3 >= len(args) {
		t.Fatalf("unexpected args: %v", args)
	}
	if args[sep+1] != "@/data/attachments/1/a.png" || args[sep+2] != "@/data/attachments/1/b.png" || args[len(args)-1] != "看图片" {
		t.Fatalf("image args not passed correctly: %v", args)
	}
}
