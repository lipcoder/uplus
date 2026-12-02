package course

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// qsnType=1,2
type ChoiceAnswer struct {
	Letters []string // ["B"] / ["A","B","D"]
}

// qsnType=3
type JudgeAnswer struct {
	Value bool
}

// qsnType=6
type BlankAnswer struct {
	Blanks []string // 按 @@@ 拆好的每空答案
}

// qsnType=7
type TextAnswer struct {
	Text string
}

// qsnType=7, attachmentType=1
type AttachmentAnswer struct {
	File Attachment
}

const (
	aiAPIURL = "https://api.deepseek.com/chat/completions"
	aiModel  = "deepseek-flash"
)

var (
	ErrAIUnanswerable  = errors.New("ai cannot answer")
	ErrAIInvalidAnswer = errors.New("ai answer format invalid")
)

const aiPrompt = `你是答题助手。只输出一个 JSON 对象，只能有 kind、answers、reason 三个字段，禁止任何其他文字。

kind 只能是 single（单选）、multi（多选）、judge（判断）、blank（填空）、text（简答）、cannot_answer（信息不足）。

answers：
- single：1 个选项字母，如 ["B"]
- multi：≥2 个不重复大写字母，升序，如 ["A","B","D"]
- judge：1 个 "true" 或 "false"
- blank：一空一项，按题干顺序，不得含 @@@ 或空串
- text：1 段完整纯文本，不要 HTML
- cannot_answer：必须是 []

reason：正常作答留空字符串；cannot_answer 时必须说明缺什么信息。`

// 1. 发题
func (c *CourseService) AskAI(
	ctx context.Context,
	AItoken string,
	TitleText string,
	Options []Option,
) (string, error) {
	if AItoken == "" {
		return "", errors.New("AItoken is empty")
	}

	var b strings.Builder
	b.WriteString("题干：\n")
	b.WriteString(htmlToText(TitleText))
	b.WriteString("\n\n选项：\n")
	for _, option := range Options {
		fmt.Fprintf(&b, "%s. %s\n", option.ID, htmlToText(option.Content))
	}

	parts := []any{
		map[string]any{"type": "text", "text": b.String()},
	}
	for _, imageURL := range extractImages(TitleText, Options) {
		parts = append(parts, map[string]any{
			"type":      "image_url",
			"image_url": map[string]any{"url": imageURL},
		})
	}

	payload := map[string]any{
		"model":           aiModel,
		"temperature":     0,
		"stream":          false,
		"response_format": map[string]any{"type": "json_object"},
		"messages": []any{
			map[string]any{"role": "system", "content": aiPrompt},
			map[string]any{"role": "user", "content": parts},
		},
	}

	requestBody, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, aiAPIURL, bytes.NewReader(requestBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+AItoken)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ai api %d: %s", resp.StatusCode, string(body))
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err = json.Unmarshal(body, &completion); err != nil {
		return "", err
	}
	if len(completion.Choices) == 0 {
		return "", fmt.Errorf("%w: empty choices", ErrAIInvalidAnswer)
	}
	return completion.Choices[0].Message.Content, nil
}

// ParseAIAnswer 严格解析 AI 输出，按 QsnType 返回对应的答案结构体
func ParseAIAnswer(content string, QsnType int, Options []Option) (any, error) {
	var parsed struct {
		Kind    string   `json:"kind"`
		Answers []string `json:"answers"`
		Reason  string   `json:"reason"`
	}

	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAIInvalidAnswer, err)
	}

	allowed := map[int]string{1: "single", 2: "multi", 3: "judge", 6: "blank", 7: "text"}

	if parsed.Kind == "cannot_answer" {
		return nil, fmt.Errorf("%w: %s", ErrAIUnanswerable, parsed.Reason)
	}
	want, ok := allowed[QsnType]
	if !ok || parsed.Kind != want {
		return nil, fmt.Errorf("%w: qsnType=%d 期望 %q，实际 %q", ErrAIInvalidAnswer, QsnType, want, parsed.Kind)
	}

	validID := make(map[string]bool, len(Options))
	for _, option := range Options {
		validID[option.ID] = true
	}

	switch parsed.Kind {
	case "single":
		if len(parsed.Answers) != 1 {
			return nil, fmt.Errorf("%w: single 需要 1 个答案", ErrAIInvalidAnswer)
		}
		letter := strings.ToUpper(strings.TrimSpace(parsed.Answers[0]))
		if !validID[letter] {
			return nil, fmt.Errorf("%w: 选项 %q 不存在", ErrAIInvalidAnswer, letter)
		}
		return ChoiceAnswer{Letters: []string{letter}}, nil

	case "multi":
		if len(parsed.Answers) < 2 {
			return nil, fmt.Errorf("%w: multi 至少 2 个答案", ErrAIInvalidAnswer)
		}
		letters := make([]string, 0, len(parsed.Answers))
		seen := make(map[string]bool, len(parsed.Answers))
		for _, raw := range parsed.Answers {
			letter := strings.ToUpper(strings.TrimSpace(raw))
			if !validID[letter] {
				return nil, fmt.Errorf("%w: 选项 %q 不存在", ErrAIInvalidAnswer, letter)
			}
			if seen[letter] {
				return nil, fmt.Errorf("%w: 选项 %q 重复", ErrAIInvalidAnswer, letter)
			}
			seen[letter] = true
			letters = append(letters, letter)
		}
		sort.Strings(letters)
		return ChoiceAnswer{Letters: letters}, nil

	case "judge":
		if len(parsed.Answers) != 1 {
			return nil, fmt.Errorf("%w: judge 需要 1 个答案", ErrAIInvalidAnswer)
		}
		switch strings.ToLower(strings.TrimSpace(parsed.Answers[0])) {
		case "true":
			return JudgeAnswer{Value: true}, nil
		case "false":
			return JudgeAnswer{Value: false}, nil
		}
		return nil, fmt.Errorf("%w: judge 只能是 true/false", ErrAIInvalidAnswer)

	case "blank":
		if len(parsed.Answers) == 0 {
			return nil, fmt.Errorf("%w: blank 答案为空", ErrAIInvalidAnswer)
		}
		blanks := make([]string, 0, len(parsed.Answers))
		for _, raw := range parsed.Answers {
			text := strings.TrimSpace(raw)
			if text == "" || strings.Contains(text, "@@@") {
				return nil, fmt.Errorf("%w: blank 含空值或 @@@", ErrAIInvalidAnswer)
			}
			blanks = append(blanks, text)
		}
		return BlankAnswer{Blanks: blanks}, nil

	case "text":
		if len(parsed.Answers) != 1 || strings.TrimSpace(parsed.Answers[0]) == "" {
			return nil, fmt.Errorf("%w: text 需要 1 段非空正文", ErrAIInvalidAnswer)
		}
		return TextAnswer{Text: strings.TrimSpace(parsed.Answers[0])}, nil
	}

	return nil, fmt.Errorf("%w: 未知 kind %q", ErrAIInvalidAnswer, parsed.Kind)
}

// 3. 打包 PUT
func (c *CourseService) PutAnswer(
	ctx context.Context,
	token string,
	QuestionID string,
	answer any,
) error {
	var userAnswer string

	switch v := answer.(type) {
	case ChoiceAnswer:
		userAnswer = strings.Join(v.Letters, "")
	case JudgeAnswer:
		if v.Value {
			userAnswer = "true"
		} else {
			userAnswer = "false"
		}
	case BlankAnswer:
		userAnswer = strings.Join(v.Blanks, "@@@")
	case TextAnswer:
		escaped := strings.ReplaceAll(html.EscapeString(v.Text), "\n", "<br>")
		userAnswer = "<p>" + escaped + "</p>"
	default:
		return fmt.Errorf("unsupported answer type %T", answer)
	}

	requestBody, err := json.Marshal(map[string]string{
		"homeworkQuestionId": QuestionID,
		"userAnswer":         userAnswer,
	})
	if err != nil {
		return err
	}

	reqURL, err := url.JoinPath(c.basicUrl, "api", "course", "hwAnswers", "answer")
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, reqURL, bytes.NewReader(requestBody))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json;charset=UTF-8")
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err = json.Unmarshal(body, &result); err != nil {
		return err
	}
	if result.Code != 2000000 {
		return fmt.Errorf("put answer failed: %s", result.Message)
	}
	return nil
}

var (
	imgPattern = regexp.MustCompile(`(?i)<img[^>]+src\s*=\s*["']([^"']+)["']`)
	tagPattern = regexp.MustCompile(`<[^>]*>`)
)

// extractImages 抽题干和选项里的图片
func extractImages(TitleText string, Options []Option) []string {
	var urls []string
	sources := []string{TitleText}
	for _, option := range Options {
		sources = append(sources, option.Content)
	}
	for _, src := range sources {
		for _, match := range imgPattern.FindAllStringSubmatch(src, -1) {
			u := html.UnescapeString(match[1])
			if strings.HasPrefix(u, "http") {
				urls = append(urls, u)
			}
		}
	}
	return urls
}

// htmlToText 去标签、反转义，保留 ______ 与 __(n)__ 占位
func htmlToText(s string) string {
	s = tagPattern.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " "))
}
