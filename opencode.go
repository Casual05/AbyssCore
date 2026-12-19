package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const goBase = "https://opencode.ai/inference/go"

func cleanModel(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "opencode-go/"))
}
func goCall(client *http.Client, model, key, session string, lines []string, prompts ...string) (string, error) {
	model = cleanModel(model)
	_, prompt := reportPrompt("全船日记")
	if len(prompts) > 0 {
		prompt = prompts[0]
	}
	body, e := json.Marshal(J{"model": model, "messages": []J{{"role": "system", "content": prompt}, {"role": "user", "content": strings.Join(lines, "\n")}}})
	if e != nil {
		return "", e
	}
	r, e := http.NewRequest("POST", goBase+"/openai/v1/chat/completions", bytes.NewReader(body))
	if e != nil {
		return "", e
	}
	r.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "AbyssCore/0.2.0 (Barotrauma server log analysis)")
	r.Header.Set("x-opencode-session", session)
	res, e := client.Do(r)
	if e != nil {
		return "", errors.New("OpenCode Go 网络连接失败，请检查网络和代理")
	}
	defer res.Body.Close()
	var v struct {
		Choices []struct{ Message struct{ Content string } }
		Error   json.RawMessage
		Message string
	}
	e = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&v)
	if res.StatusCode != 200 || len(v.Error) > 0 && string(v.Error) != "null" {
		var msg struct{ Message string }
		json.Unmarshal(v.Error, &msg)
		if msg.Message == "" {
			json.Unmarshal(v.Error, &msg.Message)
		}
		if msg.Message == "" {
			msg.Message = v.Message
		}
		if msg.Message == "" {
			msg.Message = map[int]string{400: "请检查模型 ID 和 Go 订阅权限", 401: "请重新配置密钥", 403: "请核对工作区权限", 429: "请检查额度及调用频率"}[res.StatusCode]
		}
		s := strings.ReplaceAll(msg.Message, strings.TrimSpace(key), "***")
		s = strings.Join(strings.Fields(s), " ")
		if len([]rune(s)) > 320 {
			s = string([]rune(s)[:320])
		}
		return "", fmt.Errorf("HTTP %d · %s · %s", res.StatusCode, model, s)
	}
	if e != nil || len(v.Choices) == 0 || strings.TrimSpace(v.Choices[0].Message.Content) == "" {
		return "", errors.New("模型未返回文本，请检查所选模型是否支持对话")
	}
	return strings.ReplaceAll(v.Choices[0].Message.Content, key, "***"), nil
}
func savedSession() string {
	var id string
	load("analysis-session", &id)
	if id == "" {
		id = "ses_" + token()[:32]
		save("analysis-session", id)
	}
	return id
}
func modelList() ([]string, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	r, _ := http.NewRequest("GET", goBase+"/v1/models", nil)
	r.Header.Set("User-Agent", "AbyssCore/0.2.0")
	res, e := client.Do(r)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	var list struct{ Data []struct{ ID string } }
	if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&list) != nil || len(list.Data) == 0 {
		return nil, errors.New("无法获取模型清单，请手动填写模型 ID")
	}
	out := []string{}
	for _, m := range list.Data {
		if m.ID != "" && !strings.Contains(m.ID, "embed") {
			out = append(out, m.ID)
		}
	}
	return out, nil
}
