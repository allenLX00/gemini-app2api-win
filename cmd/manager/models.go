package main

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

func (g *gateway) models(key string) ([]string, error) {
	var v struct{ Data []struct{ ID string } }
	if err := g.request("GET", "/v1/models", nil, key, &v); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, m := range v.Data {
		// Limit menu size and reject control characters, including menu accelerators.
		if validID(m.ID) && !seen[m.ID] {
			seen[m.ID] = true
			ids = append(ids, m.ID)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil, errors.New("模型列表为空")
	}
	if len(ids) > 128 {
		return nil, errors.New("模型列表过大")
	}
	return ids, nil
}

// chooseModel 从网关返回的模型列表（按行分隔，已排序）中决定下拉框当前选中项。
//
// 选择优先级：
//  1. selected 仍存在于列表 → 保持用户当前选择；
//  2. gemini-helium → 上游 v1.19.0 起公开的 FAST 模型，也是上游管理台默认测试模型；
//  3. gemini-hydrogen → 旧版上游（≤ v1.18）公开的 FAST ID，保留以兼容旧网关；
//  4. gemini-auto → 上游 v1.19.0 起的 Free 档默认模型；若列表只剩非 FAST 模型时，
//     它比按字母序取首项更可能在各类账号上可用；
//  5. 列表首项（ids[0]）。
//
// 历史背景：v0.6.2 及之前默认优先 gemini-hydrogen，但上游 v1.19.0 将
// gemini-hydrogen 降级为 gemini-helium 的兼容别名并从 /v1/models 移除，
// 若继续只认旧 ID，默认会按字母序落到 gemini-auto，丢失原先“默认选 FAST 模型”的行为。
func chooseModel(models, selected string) string {
	if models == "" {
		return ""
	}
	ids := strings.Split(models, "\n")
	for _, id := range ids {
		if id == selected {
			return id
		}
	}
	for _, preferred := range []string{"gemini-helium", "gemini-hydrogen", "gemini-auto"} {
		for _, id := range ids {
			if id == preferred {
				return id
			}
		}
	}
	return ids[0]
}

func (g *gateway) testModel(ctx context.Context, key, model string) (string, error) {
	if key == "" || !validID(model) {
		return "", errors.New("缺少有效模型或密钥")
	}
	// Dedicated client; never change a shared client's timeout.
	c := *g.client
	c.Timeout = 90 * time.Second
	probe := *g
	probe.client = &c
	var v struct {
		Choices []struct{ Message struct{ Content string } }
		Error   json.RawMessage
	}
	err := probe.requestContext(ctx, "POST", "/v1/chat/completions", map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": "Reply with a short greeting only."}}, "stream": false}, key, &v)
	if err != nil {
		return "", err
	}
	if len(v.Error) > 0 && string(v.Error) != "null" || len(v.Choices) == 0 || strings.TrimSpace(v.Choices[0].Message.Content) == "" {
		return "", errors.New("未收到有效文本响应")
	}
	// Flatten and bound displayed text, never write prompt or response to disk.
	s := strings.Join(strings.Fields(v.Choices[0].Message.Content), " ")
	s = strings.ReplaceAll(s, "\x00", "")
	r := []rune(s)
	if len(r) > 100 {
		s = string(r[:100]) + "…"
	}
	if s == "" {
		return "", errors.New("未收到有效文本响应")
	}
	return s, nil
}
func apiConfig(key, model string) string {
	return "API Type: OpenAI Compatible\r\nBase URL: " + origin + "/v1\r\nAPI Key: " + key + "\r\nModel: " + model
}
func openCodeAPIConfig(model string) string {
	v := map[string]any{"providers": map[string]any{"gemini-local": map[string]any{"name": "Gemini Local", "package": "@opencode/ai/providers/openai-compatible", "env": []string{"GEMINI_GATEWAY_API_KEY"}, "settings": map[string]any{"baseURL": origin + "/v1"}, "models": map[string]any{model: map[string]string{"name": model}}}}}
	// Use provider credential via /connect instead of embedding secret in JSON.
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}
