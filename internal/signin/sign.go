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

	var reqUrl string
	var err error
	if CodeDistance == "200" {
		reqUrl, err = url.JoinPath(s.basicUrl, "api", "course", "clock_in", "study?signInId="+url.PathEscape(CourseSignInID))
	} else {
		reqUrl, err = url.JoinPath(s.basicUrl, "api", "course", "clock_in", "study?signInId="+url.PathEscape(CourseSignInID)+"&codeDistance="+url.PathEscape(CodeDistance))
	}
	if err != nil {
		return false, fmt.Errorf("%w: %w", app.ErrBuildRequest, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqUrl, nil)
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
