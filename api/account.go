package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/lipcoder/uplus/server"
)

// accountResponse 是返回给客户端的账号视图，手机号在这里脱敏。
type accountResponse struct {
	MaskedPhone     string                `json:"maskedPhone"`
	SignInEnabled   bool                  `json:"signInEnabled"`
	HomeworkEnabled bool                  `json:"homeworkEnabled"`
	Time            int                   `json:"time"`
	LastTime        *time.Time            `json:"lastTime"`
	SignIn          server.SignInStatus   `json:"signIn"`
	Homework        server.HomeworkStatus `json:"homework"`
}

func accountFromView(view server.PersonView) accountResponse {
	masked := maskedPhone(view.Phone)
	signIn := view.SignIn
	signIn.Status = strings.ReplaceAll(signIn.Status, view.Phone, masked)
	homework := view.Homework
	homework.Status = strings.ReplaceAll(homework.Status, view.Phone, masked)
	return accountResponse{
		MaskedPhone:     masked,
		SignInEnabled:   view.SignInEnabled,
		HomeworkEnabled: view.HomeworkEnabled,
		Time:            view.Time,
		LastTime:        view.LastTime,
		SignIn:          signIn,
		Homework:        homework,
	}
}

// accountHandler 是已经通过 token 鉴权的 handler：accountID 就是当前客户端自己的账号。
type accountHandler func(w http.ResponseWriter, r *http.Request, accountID uint)

// requireAccount 校验 Authorization: Bearer <token>，失败时直接返回 401 JSON。
func (a *API) requireAccount(next accountHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		next(w, r, id)
	}
}

func (a *API) authenticate(w http.ResponseWriter, r *http.Request) (uint, bool) {
	header := r.Header.Get("Authorization")
	token, found := strings.CutPrefix(header, "Bearer ")
	if !found {
		token = ""
	}
	token = strings.TrimSpace(token)
	if token == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="uplus"`)
		fail(w, http.StatusUnauthorized, "请先登录")
		return 0, false
	}
	id, err := a.tokens.Verify(token)
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="uplus", error="invalid_token"`)
		fail(w, http.StatusUnauthorized, "登录已失效，请重新登录")
		return 0, false
	}
	return id, true
}

// getAccount 返回 token 对应的那个账号（客户端自己的唯一账号）。
func (a *API) getAccount(w http.ResponseWriter, r *http.Request, accountID uint) {
	view, ok := a.server.Person(accountID)
	if !ok {
		fail(w, http.StatusNotFound, "账号不存在")
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"account": accountFromView(view)})
}

// sendCaptcha 给手机号发送登录验证码，发送频率由 server 限制。
func (a *API) sendCaptcha(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phone string `json:"phone"`
	}
	if !decode(w, r, &input) {
		return
	}
	phone := strings.TrimSpace(input.Phone)
	if phone == "" {
		fail(w, http.StatusBadRequest, "手机号不能为空")
		return
	}
	if err := a.server.SendCaptcha(r.Context(), phone); err != nil {
		a.logger.Error("发送验证码失败", "phone", maskedPhone(phone), "error", err)
		switch {
		case errors.Is(err, server.ErrCaptchaTooFrequent):
			fail(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, server.ErrInvalidPhone):
			fail(w, http.StatusBadRequest, err.Error())
		default:
			fail(w, http.StatusBadGateway, "验证码发送失败，请稍后重试")
		}
		return
	}
	a.logAction(r, "发送验证码", "phone", maskedPhone(phone))
	jsonResponse(w, http.StatusOK, map[string]string{"message": "验证码已发送"})
}

// loginPassword 用手机号 + 密码登录（或首次注册）账号，并签发会话 token。
func (a *API) loginPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	phone := strings.TrimSpace(input.Phone)
	if phone == "" || input.Password == "" {
		fail(w, http.StatusBadRequest, "手机号和密码不能为空")
		return
	}
	view, err := a.server.AddPerson(r.Context(), phone, input.Password)
	if err != nil {
		a.logger.Error("密码登录失败", "error", err)
		fail(w, http.StatusBadRequest, "认证失败，请检查手机号和密码后重试")
		return
	}
	a.writeLogin(w, r, phone, view)
}

// loginCaptcha 用手机号 + 短信验证码登录（或首次注册）账号，并签发会话 token。
func (a *API) loginCaptcha(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phone   string `json:"phone"`
		Captcha string `json:"captcha"`
	}
	if !decode(w, r, &input) {
		return
	}
	phone := strings.TrimSpace(input.Phone)
	if phone == "" {
		fail(w, http.StatusBadRequest, "手机号不能为空")
		return
	}
	view, err := a.server.AddPersonWithCaptcha(r.Context(), phone, input.Captcha)
	if err != nil {
		a.logger.Error("验证码登录失败", "error", err)
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	a.writeLogin(w, r, phone, view)
}

// writeLogin 给登录成功的账号签发会话 token。token 里只有账号 ID 和过期时间，是无状态的。
func (a *API) writeLogin(w http.ResponseWriter, r *http.Request, phone string, view server.PersonView) {
	token, expiresAt, err := a.tokens.Issue(view.ID)
	if err != nil {
		a.logger.Error("签发会话 token 失败", "error", err)
		fail(w, http.StatusInternalServerError, "登录失败，请稍后重试")
		return
	}
	a.logAction(r, "登录", "accountId", view.ID, "phone", maskedPhone(phone))
	jsonResponse(w, http.StatusOK, map[string]any{
		"token":     token,
		"expiresAt": expiresAt,
		"account":   accountFromView(view),
	})
}

// updateAccount 修改 token 对应账号的开关与签到时间，返回修改后的账号。
func (a *API) updateAccount(w http.ResponseWriter, r *http.Request, accountID uint) {
	var input struct {
		SignInEnabled   *bool `json:"signInEnabled"`
		HomeworkEnabled *bool `json:"homeworkEnabled"`
		Time            *int  `json:"time"`
	}
	if !decode(w, r, &input) {
		return
	}
	if err := a.server.UpdateSettings(r.Context(), accountID, input.SignInEnabled, input.HomeworkEnabled, input.Time); err != nil {
		if errors.Is(err, server.ErrNotFound) {
			fail(w, http.StatusNotFound, "账号不存在")
			return
		}
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	view, ok := a.server.Person(accountID)
	if !ok {
		fail(w, http.StatusNotFound, "账号不存在")
		return
	}

	attrs := []any{"accountId", accountID}
	if input.SignInEnabled != nil {
		attrs = append(attrs, "signInEnabled", *input.SignInEnabled)
	}
	if input.HomeworkEnabled != nil {
		attrs = append(attrs, "homeworkEnabled", *input.HomeworkEnabled)
	}
	if input.Time != nil {
		attrs = append(attrs, "time", *input.Time)
	}
	a.logAction(r, "修改设置", attrs...)
	jsonResponse(w, http.StatusOK, map[string]any{"account": accountFromView(view)})
}

// logout 只是确认退出。会话 token 是无状态的，客户端删掉自己保存的 token 即可；
// 服务端不会删除账号，也不会影响该账号在其它设备上的登录。
func (a *API) logout(w http.ResponseWriter, r *http.Request, accountID uint) {
	a.logAction(r, "退出登录", "accountId", accountID)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "已退出登录"})
}
