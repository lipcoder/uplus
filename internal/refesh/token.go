package refresh

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

type RefreshService struct {
	client   *http.Client
	basicUrl string
}

func NewCheckService(client *http.Client, basicUrl string) *RefreshService {
	return &RefreshService{
		client:   client,
		basicUrl: basicUrl,
	}
}

func (cs *RefreshService) RefreshToken(ctx context.Context, token string) (string, string, bool, error) {
	if token == "" {
		return "", "", false, nil
	}
	reqUrl, err := url.JoinPath(cs.basicUrl, "check")
	if err != nil {
		return "", "", false, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		reqUrl,
		nil,
	)
	if err != nil {
		return "", "", false, err
	}

	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "okhttp/4.12.0")
	req.Header.Set("X-Access-Token", token)

	resp, err := cs.client.Do(req)
	if err != nil {
		return "", "", false, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", false, err
	}

	var refeashResponse struct {
		data struct {
			Identity struct {
				Token struct {
					AccessToken  string `json:"accessToken"`
					RefreshToken string `json:"refreshToken"`
				} `json:"token"`
			} `json:"identity"`
		}
		Success bool `json:"success"`
	}

	if err := json.Unmarshal(respBody, &refeashResponse); err != nil {
		return "", "", false, err
	}

	if !refeashResponse.Success || refeashResponse.data.Identity.Token.AccessToken == "" || refeashResponse.data.Identity.Token.RefreshToken == "" {
		return "", "", false, nil
	}

	return refeashResponse.data.Identity.Token.AccessToken, refeashResponse.data.Identity.Token.RefreshToken, true, nil
}
