package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Verification is the persisted strict model/thinking verification result.
type Verification struct {
	OK                      bool                   `json:"ok"`
	Runtime                 string                 `json:"runtime"`
	ExpectedProvider        string                 `json:"expected_provider"`
	ExpectedModel           string                 `json:"expected_model"`
	ExpectedThinking        string                 `json:"expected_thinking"`
	ObservedProvider        string                 `json:"observed_provider"`
	ObservedModel           string                 `json:"observed_model"`
	ObservedThinking        string                 `json:"observed_thinking"`
	SessionID               string                 `json:"session_id"`
	SessionFile             string                 `json:"session_file"`
	AssistantMessages       int                    `json:"assistant_messages"`
	ResolvedModelIsFallback bool                   `json:"resolved_model_is_fallback"`
	FallbackConfirmed       bool                   `json:"fallback_confirmed"`
	Checks                  []Check                `json:"checks"`
	Error                   string                 `json:"error"`
	Notes                   []string               `json:"notes"`
	Observations            []AssistantObservation `json:"observations,omitempty"`
}

// VerifyInput bundles everything needed to verify a finished run.
type VerifyInput struct {
	Runtime          string
	ExpectedProvider string
	ExpectedModel    string
	ExpectedThinking string
	SessionID        string
	SessionFile      string
	Parser           *StreamParser
	Stderr           string
}

var fallbackWarningRe = regexp.MustCompile(`(?i)(could not restore model|resolvedModelIsFallback|model\s+fallback|falling back to|模型回退)`)

type sessionLine struct {
	Type          string          `json:"type"`
	ID            string          `json:"id"`
	Provider      string          `json:"provider"`
	ModelID       string          `json:"modelId"`
	ThinkingLevel string          `json:"thinkingLevel"`
	Message       json.RawMessage `json:"message"`
}

type sessionSummary struct {
	Exists          bool
	HeaderID        string
	ModelChanges    [][2]string
	ThinkingChanges []string
	AssistantCount  int
	LastAssistant   AssistantObservation
	ParseErrors     int
}

func readSessionFile(path string) sessionSummary {
	sum := sessionSummary{}
	if path == "" {
		return sum
	}
	f, err := os.Open(path)
	if err != nil {
		return sum
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return sum
	}
	sum.Exists = true
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var sl sessionLine
		if err := json.Unmarshal([]byte(line), &sl); err != nil {
			sum.ParseErrors++
			continue
		}
		switch sl.Type {
		case "session":
			if sl.ID != "" {
				sum.HeaderID = sl.ID
			}
		case "model_change":
			sum.ModelChanges = append(sum.ModelChanges, [2]string{sl.Provider, sl.ModelID})
		case "thinking_level_change":
			if sl.ThinkingLevel != "" {
				sum.ThinkingChanges = append(sum.ThinkingChanges, sl.ThinkingLevel)
			}
		case "message":
			var msg rawMessage
			if err := json.Unmarshal(sl.Message, &msg); err == nil && msg.Role == "assistant" {
				sum.AssistantCount++
				sum.LastAssistant = parseObservation(msg)
			}
		}
	}
	return sum
}

// SplitModel splits "provider/model:id" into provider and model id.
func SplitModel(model string) (string, string) {
	i := strings.Index(model, "/")
	if i <= 0 || i == len(model)-1 {
		return "", model
	}
	return model[:i], model[i+1:]
}

// VerifyRun performs fail-closed verification of actual model and thinking
// level from the runtime event stream and persisted session JSONL.
func VerifyRun(in VerifyInput) Verification {
	v := Verification{
		Runtime:           in.Runtime,
		ExpectedProvider:  in.ExpectedProvider,
		ExpectedModel:     in.ExpectedModel,
		ExpectedThinking:  in.ExpectedThinking,
		SessionID:         in.SessionID,
		SessionFile:       in.SessionFile,
		Checks:            []Check{},
		Notes:             []string{},
		FallbackConfirmed: true,
	}
	add := func(name string, ok bool, detail string) bool {
		v.Checks = append(v.Checks, Check{Name: name, OK: ok, Detail: detail})
		if !ok && v.Error == "" {
			v.Error = detail
		}
		return ok
	}
	if in.Parser == nil {
		add("events", false, "缺少运行时事件解析结果")
		v.OK = false
		return v
	}
	v.Observations = in.Parser.Assistant
	v.AssistantMessages = len(in.Parser.Assistant)

	// 1. Fallback detection from explicit fields and stderr diagnostics.
	fallbackByStderr := fallbackWarningRe.MatchString(in.Stderr)
	fallbackDetected := in.Parser.FallbackDetected || fallbackByStderr
	v.ResolvedModelIsFallback = fallbackDetected
	if fallbackDetected {
		v.FallbackConfirmed = false
		add("fallback", false, "检测到模型回退：模型回退（resolvedModelIsFallback/回退告警）")
	} else {
		add("fallback", true, "未检测到模型回退（无 resolvedModelIsFallback=true，无回退告警）")
	}

	// 2. Assistant messages observed in this run's stdout stream.
	if len(in.Parser.Assistant) == 0 {
		add("assistant_messages", false, "事件流中没有可核验的 assistant 响应，无法确认实际模型与思考等级")
	} else {
		add("assistant_messages", true, fmt.Sprintf("事件流中收到 %d 条 assistant 响应", len(in.Parser.Assistant)))
	}
	var observedProvider, observedModel, observedThinking string
	modelOK := true
	thinkingOK := true
	stopOK := true
	for i, a := range in.Parser.Assistant {
		if i == len(in.Parser.Assistant)-1 {
			observedProvider, observedModel, observedThinking = a.Provider, a.Model, a.ThinkingLevel
		}
		if a.StopReason == "error" || a.StopReason == "aborted" {
			stopOK = false
			msg := a.ErrorMessage
			if msg == "" {
				msg = "stopReason=" + a.StopReason
			}
			add("assistant_stop", false, "模型响应异常终止: "+msg)
		}
		if a.Provider != in.ExpectedProvider || a.Model != in.ExpectedModel {
			modelOK = false
		}
		if a.ThinkingLevel != in.ExpectedThinking {
			thinkingOK = false
		}
	}
	v.ObservedProvider = observedProvider
	v.ObservedModel = observedModel
	v.ObservedThinking = observedThinking
	if len(in.Parser.Assistant) > 0 {
		if modelOK {
			add("model_match", true, fmt.Sprintf("实际模型一致: %s/%s", observedProvider, observedModel))
		} else {
			add("model_match", false, fmt.Sprintf("实际模型与期望不一致（可能的模型回退）: 期望 %s/%s，实际 %s/%s",
				in.ExpectedProvider, in.ExpectedModel, observedProvider, observedModel))
			v.ResolvedModelIsFallback = true
			v.FallbackConfirmed = false
		}
		if thinkingOK {
			add("thinking_match", true, "实际思考等级一致: "+observedThinking)
		} else {
			add("thinking_match", false, fmt.Sprintf("无法确认思考等级为期望值 %s（实际为 %q）", in.ExpectedThinking, observedThinking))
		}
		if stopOK {
			add("assistant_stop", true, "assistant 响应正常结束")
		}
	}

	// 3. Persisted session file.
	sum := readSessionFile(in.SessionFile)
	if !sum.Exists {
		add("session_file", false, "无法确认会话文件：未找到非空的 session JSONL 文件")
	} else {
		add("session_file", true, "session JSONL 已落盘: "+in.SessionFile)
		if sum.HeaderID != in.SessionID && in.SessionID != "" {
			add("session_id", false, fmt.Sprintf("会话文件 ID 不一致: 期望 %s，实际 %s", in.SessionID, sum.HeaderID))
		} else {
			add("session_id", true, "会话文件 ID 与运行会话一致")
		}
		if len(sum.ModelChanges) == 0 {
			add("session_model", false, "会话文件缺少 model_change 记录，无法确认模型")
		} else {
			last := sum.ModelChanges[len(sum.ModelChanges)-1]
			if last[0] == in.ExpectedProvider && last[1] == in.ExpectedModel {
				add("session_model", true, fmt.Sprintf("会话记录模型一致: %s/%s", last[0], last[1]))
			} else {
				add("session_model", false, fmt.Sprintf("会话记录模型不一致（模型回退）: 期望 %s/%s，会话为 %s/%s",
					in.ExpectedProvider, in.ExpectedModel, last[0], last[1]))
				v.ResolvedModelIsFallback = true
				v.FallbackConfirmed = false
			}
		}
		if len(sum.ThinkingChanges) == 0 {
			add("session_thinking", false, "会话文件缺少 thinking_level_change 记录，无法确认思考等级")
		} else {
			last := sum.ThinkingChanges[len(sum.ThinkingChanges)-1]
			if last == in.ExpectedThinking {
				add("session_thinking", true, "会话记录思考等级一致: "+last)
			} else {
				add("session_thinking", false, fmt.Sprintf("会话记录思考等级不一致: 期望 %s，会话为 %s", in.ExpectedThinking, last))
			}
		}
		if sum.AssistantCount == 0 {
			add("session_assistant", false, "会话文件中没有 assistant 消息，无法确认实际响应模型")
		} else {
			la := sum.LastAssistant
			if la.Provider == in.ExpectedProvider && la.Model == in.ExpectedModel {
				add("session_assistant", true, "会话文件最后一条 assistant 消息模型一致")
			} else {
				add("session_assistant", false, fmt.Sprintf("会话文件最后一条 assistant 模型不一致: 期望 %s/%s，实际 %s/%s",
					in.ExpectedProvider, in.ExpectedModel, la.Provider, la.Model))
				v.ResolvedModelIsFallback = true
				v.FallbackConfirmed = false
			}
		}
	}

	if !in.Parser.FallbackDetected && !fallbackByStderr && v.ResolvedModelIsFallback {
		v.ResolvedModelIsFallback = true
	}
	if !v.ResolvedModelIsFallback {
		v.Notes = append(v.Notes, "该版本运行时的等价字段确认：resolvedModelIsFallback=false（未出现回退告警，且会话 model_change 与 assistant 消息的 provider/model 精确匹配期望值）。")
	}
	if in.Runtime == "omp" {
		v.Notes = append(v.Notes, "OMP 适配器使用同一套严格核验：若事件/会话缺少模型或思考等级信息则直接判定失败。")
	}
	v.OK = true
	for _, c := range v.Checks {
		if !c.OK {
			v.OK = false
			break
		}
	}
	if !v.OK && v.Error == "" {
		v.Error = "模型/思考等级核验失败"
	}
	return v
}
