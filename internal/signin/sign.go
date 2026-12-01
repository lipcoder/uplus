package signin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/lipcoder/uplus/internal/app"
)

type SignIn struct {
	client   *http.Client
	basicUrl string
}

func NewSignInService(client *http.Client, basicUrl string) *SignIn {
	return &SignIn{client: client, basicUrl: basicUrl}
}

func (s *SignIn) SignIn(ctx context.Context, Token string, CourseSignInID string, CodeDistance string) (bool, error) {
	if Token == "" {
		return false, app.ErrTokenNill
	}

	if CourseSignInID == "" {
		return false, app.CourseSignInNill
	}

	// 查询参数走 RawQuery，避免 "?" 被 url.JoinPath 转义成 "%3F" 进入路径。
	reqUrl, err := url.Parse(s.basicUrl)
	if err != nil {
		return false, fmt.Errorf("%w: %w", app.ErrBuildRequest, err)
	}
	reqUrl = reqUrl.JoinPath("api", "course", "clock_in", "study")
	query := reqUrl.Query()
	query.Set("signInId", CourseSignInID)
	if CodeDistance != "" && CodeDistance != "200" {
		query.Set("codeDistance", CodeDistance)
	}
	reqUrl.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqUrl.String(), nil)
	if err != nil {
		return false, fmt.Errorf("%w: %w", app.ErrBuildRequest, err)
	}

	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("X-Access-Token", Token)
	req.Header.Set("Cookie", "SESSION="+Token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("%w: %w", app.ErrHTTPRequest, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, fmt.Errorf("%w: %w", app.ErrHTTPRequest, err)
	}
	if err := app.CheckJSONResponse(resp, body); err != nil {
		return false, err
	}

	type SignInResponse struct {
		Code    int  `json:"code"`
		Data    bool `json:"data"`
		Success bool `json:"success"`
		Status  int  `json:"status"`
	}

	var signInResponse SignInResponse
	if err := json.Unmarshal(body, &signInResponse); err != nil {
		return false, fmt.Errorf("%w: %w", app.ErrJSONParse, err)
	}

	return signInResponse.Data, nil
}
