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
	ErrAIUnanswerable    = errors.New("ai cannot answer")
	ErrAIInvalidAnswer   = errors.New("ai answer format invalid")
	ErrHomeworkSubmitted = errors.New("作业已提交")
)

const aiPrompt = `你是答题助手。只输出一个 JSON 对象，只能有 kind、answers、reason 三个字段，禁止任何其他文字、注释或 Markdown 代码块。

kind 只能是 single（单选）、multi（多选）、judge（判断）、blank（填空）、text（简答）、cannot_answer（信息不足）。

answers 必须是字符串数组：
- single：1 个选项字母，如 ["B"]
- multi：≥2 个不重复大写字母，升序，如 ["A","B","D"]
- judge：1 个 "true" 或 "false"
- blank：一空一项，按题干顺序，不得含 @@@ 或空串
- text：1 段完整纯文本，不要 HTML
- cannot_answer：必须是 []

输出必须能被标准 JSON 解析器直接解析：字符串用双引号，数组元素之间用逗号，禁止把键值对写在数组里。示例：{"kind":"single","answers":["B"],"reason":""}

reason：正常作答留空字符串；cannot_answer 时必须说明缺什么信息。`

// 1. 发题
func (c *CourseService) AskAI(
	ctx context.Context,
	AItoken string,
	TitleText string,
	Options []Option,
) (string, error) {
	return c.askAI(ctx, AItoken, TitleText, Options, nil)
}

// askAI 在基础对话后追加 repair 消息，用于把上一轮的非法输出反馈给模型。
func (c *CourseService) askAI(
	ctx context.Context,
	AItoken string,
	TitleText string,
	Options []Option,
	repair []any,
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

	messages := []any{
		map[string]any{"role": "system", "content": aiPrompt},
		map[string]any{"role": "user", "content": parts},
	}
	messages = append(messages, repair...)

	payload := map[string]any{
		"model":           aiModel,
		"temperature":     0,
		"stream":          false,
		"response_format": map[string]any{"type": "json_object"},
		"messages":        messages,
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

// aiMaxAttempts 是单个题目的最大作答次数（含因输出不合法而重试）。
const aiMaxAttempts = 3

// askAndParse 调用 AI 并解析答案；输出不合法时把错误和上一次输出反馈给模型重试。
func (c *CourseService) askAndParse(ctx context.Context, AItoken, titleText string, options []Option, qsnType int) (any, error) {
	var repair []any
	var lastErr error
	for attempt := 1; attempt <= aiMaxAttempts; attempt++ {
		content, err := c.askAI(ctx, AItoken, titleText, options, repair)
		if err != nil {
			return nil, err
		}
		answer, err := ParseAIAnswer(content, qsnType, options)
		if err == nil {
			return answer, nil
		}
		if errors.Is(err, ErrAIUnanswerable) {
			return nil, err // 信息不足，重试没有意义
		}
		lastErr = err
		repair = []any{
			map[string]any{"role": "assistant", "content": content},
			map[string]any{"role": "user", "content": fmt.Sprintf("上面的输出不合法：%v。请重新作答：只输出一个合法的 JSON 对象（字段 kind、answers、reason），answers 必须是字符串数组；不要 Markdown 代码块，不要任何解释。", err)},
		}
	}
	return nil, lastErr
}

// ParseAIAnswer 解析 AI 输出，按 QsnType 返回对应的答案结构体。
// 兼容代码块、多余字段、answers 为字符串等常见偏差；JSON 本身不合法时返回错误，由调用方重试。
func ParseAIAnswer(content string, QsnType int, Options []Option) (any, error) {
	var parsed struct {
		Kind    string          `json:"kind"`
		Answers json.RawMessage `json:"answers"`
		Reason  string          `json:"reason"`
	}
	if err := json.Unmarshal([]byte(extractJSON(content)), &parsed); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAIInvalidAnswer, err)
	}
	answers, err := decodeAIAnswers(parsed.Answers)
	if err != nil {
		return nil, err
	}

	kind := normalizeAIKind(parsed.Kind)
	if kind == "cannot_answer" {
		return nil, fmt.Errorf("%w: %s", ErrAIUnanswerable, strings.TrimSpace(parsed.Reason))
	}
	allowed := map[int]string{1: "single", 2: "multi", 3: "judge", 6: "blank", 7: "text"}
	want, ok := allowed[QsnType]
	if !ok {
		return nil, fmt.Errorf("%w: 不支持的 qsnType=%d", ErrAIInvalidAnswer, QsnType)
	}
	if kind == "" {
		kind = want // 模型漏填 kind 时按题型推断
	}
	if kind != want {
		return nil, fmt.Errorf("%w: qsnType=%d 期望 %q，实际 %q", ErrAIInvalidAnswer, QsnType, want, parsed.Kind)
	}

	validID := make(map[string]bool, len(Options))
	for _, option := range Options {
		validID[option.ID] = true
	}

	switch kind {
	case "single":
		if len(answers) != 1 {
			return nil, fmt.Errorf("%w: single 需要 1 个答案", ErrAIInvalidAnswer)
		}
		letter := optionLetter(answers[0], validID)
		if letter == "" {
			return nil, fmt.Errorf("%w: 选项 %q 不存在", ErrAIInvalidAnswer, answers[0])
		}
		return ChoiceAnswer{Letters: []string{letter}}, nil

	case "multi":
		letters := make([]string, 0, len(answers))
		seen := make(map[string]bool, len(answers))
		for _, raw := range answers {
			found := optionLetters(raw, validID)
			if len(found) == 0 {
				return nil, fmt.Errorf("%w: 选项 %q 不存在", ErrAIInvalidAnswer, raw)
			}
			for _, letter := range found {
				if seen[letter] {
					return nil, fmt.Errorf("%w: 选项 %q 重复", ErrAIInvalidAnswer, letter)
				}
				seen[letter] = true
				letters = append(letters, letter)
			}
		}
		if len(letters) < 2 {
			return nil, fmt.Errorf("%w: multi 至少 2 个答案", ErrAIInvalidAnswer)
		}
		sort.Strings(letters)
		return ChoiceAnswer{Letters: letters}, nil

	case "judge":
		if len(answers) != 1 {
			return nil, fmt.Errorf("%w: judge 需要 1 个答案", ErrAIInvalidAnswer)
		}
		value, ok := parseJudgeAnswer(answers[0])
		if !ok {
			return nil, fmt.Errorf("%w: judge 只能是 true/false", ErrAIInvalidAnswer)
		}
		return JudgeAnswer{Value: value}, nil

	case "blank":
		if len(answers) == 1 && strings.Contains(answers[0], "@@@") {
			answers = strings.Split(answers[0], "@@@")
		}
		if len(answers) == 0 {
			return nil, fmt.Errorf("%w: blank 答案为空", ErrAIInvalidAnswer)
		}
		blanks := make([]string, 0, len(answers))
		for _, raw := range answers {
			text := strings.TrimSpace(raw)
			if text == "" {
				return nil, fmt.Errorf("%w: blank 含空值", ErrAIInvalidAnswer)
			}
			blanks = append(blanks, text)
		}
		return BlankAnswer{Blanks: blanks}, nil

	case "text":
		parts := make([]string, 0, len(answers))
		for _, raw := range answers {
			if text := strings.TrimSpace(raw); text != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) == 0 {
			return nil, fmt.Errorf("%w: text 需要非空正文", ErrAIInvalidAnswer)
		}
		return TextAnswer{Text: strings.Join(parts, "\n")}, nil
	}
	return nil, fmt.Errorf("%w: 未知 kind %q", ErrAIInvalidAnswer, parsed.Kind)
}

var codeFencePattern = regexp.MustCompile("(?is)^\\s*```[a-zA-Z]*\\s*(.*?)\\s*```\\s*$")

// extractJSON 截取模型输出里最外层的 JSON 对象，兼容 ```json 代码块和前后解释。
func extractJSON(content string) string {
	s := strings.TrimSpace(strings.TrimPrefix(content, "\ufeff"))
	if m := codeFencePattern.FindStringSubmatch(s); len(m) == 2 {
		s = strings.TrimSpace(m[1])
	}
	if start := strings.Index(s, "{"); start >= 0 {
		if end := strings.LastIndex(s, "}"); end > start {
			return s[start : end+1]
		}
	}
	return s
}

// decodeAIAnswers 兼容 answers 为字符串或字符串数组两种写法。
func decodeAIAnswers(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		return many, nil
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, nil
	}
	return nil, fmt.Errorf("%w: answers 必须是字符串或字符串数组", ErrAIInvalidAnswer)
}

// normalizeAIKind 兼容模型常见的 kind 写法。
func normalizeAIKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "single", "single_choice", "singlechoice", "choice", "单选":
		return "single"
	case "multi", "multiple", "multiple_choice", "multichoice", "多选":
		return "multi"
	case "judge", "judgement", "judgment", "true_false", "truefalse", "判断":
		return "judge"
	case "blank", "fill", "fill_blank", "fillblank", "填空":
		return "blank"
	case "text", "short_answer", "shortanswer", "essay", "简答":
		return "text"
	case "cannot_answer", "cannotanswer", "unanswerable", "无法作答":
		return "cannot_answer"
	default:
		return strings.ToLower(strings.TrimSpace(kind))
	}
}

// optionLetter 取答案里第一个合法的选项字母，兼容 "B"、"B."、"B、xxx" 这类写法。
func optionLetter(raw string, valid map[string]bool) string {
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if valid[string(r)] {
			return string(r)
		}
	}
	return ""
}

// optionLetters 取 "A,B" / "AB" / "A、B" 里的全部选项字母；含解释文字时返回 nil。
func optionLetters(raw string, valid map[string]bool) []string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case ',', '，', '、', ' ', '/', '|', ';':
			return -1
		}
		return r
	}, strings.ToUpper(strings.TrimSpace(raw)))
	if cleaned == "" {
		return nil
	}
	letters := make([]string, 0, len(cleaned))
	for _, r := range cleaned {
		letter := string(r)
		if !valid[letter] {
			return nil
		}
		letters = append(letters, letter)
	}
	return letters
}

// parseJudgeAnswer 兼容 true/false 以及常见中文写法。
func parseJudgeAnswer(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "t", "yes", "y", "1", "正确", "对", "是":
		return true, true
	case "false", "f", "no", "n", "0", "错误", "错", "否", "不对":
		return false, true
	}
	return false, false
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
		if strings.Contains(result.Message, "已提交") || strings.Contains(result.Message, "撤回") {
			return fmt.Errorf("%w: %s", ErrHomeworkSubmitted, result.Message)
		}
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
