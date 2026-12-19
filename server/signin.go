package server

import (
	"context"
	"time"

	"github.com/lipcoder/uplus/internal/sign"
)

// runSignIn 是单个账号的签到任务。检查签到、等待倒计时和提交签到都由
// sign.SignIn.AutoSignIn 在内部完成，这里只负责 token 失效时重新认证并重启。
func (s *Server) runSignIn(ctx context.Context, id uint) {
	for ctx.Err() == nil {
		p, ok := s.store.PersonByID(id)
		if !ok || !p.SignInEnabled {
			return
		}

		states := make(chan sign.SignInState)
		result := make(chan error, 1)
		go func() {
			defer close(states)
			result <- s.sign.AutoSignIn(ctx, tokenOf(p), p.Time, states)
		}()
		for state := range states {
			s.applySignInState(ctx, p.ID, state)
		}
		runErr := <-result
		if ctx.Err() != nil {
			return
		}
		if runErr == nil {
			return
		}
		if isTokenInvalid(runErr) {
			if reauthErr := s.reauth(ctx, &p); reauthErr != nil {
				s.failSignIn(p.ID, reauthErr)
			} else {
				continue
			}
		} else {
			s.failSignIn(p.ID, runErr)
		}
		if !sleep(ctx, s.cfg.PollInterval) {
			return
		}
	}
}

// applySignInState 把 AutoSignIn 通过 channel 返回的状态同步到页面，并在签到成功后记录时间。
func (s *Server) applySignInState(ctx context.Context, id uint, state sign.SignInState) {
	if state.Code != "" {
		s.setSignInCode(id, state.Code, state.Remaining)
	}
	if state.Signed {
		if err := s.store.UpdateLastTime(ctx, id, time.Now()); err != nil {
			s.logger.Error("更新最近签到时间失败", "id", id, "error", err)
		}
		s.setSignInState(id, state.Status, nil, state.SignInID)
		s.logger.Info("课程签到成功", "id", id, "courseSignInId", state.SignInID)
		return
	}
	if state.Status == "" {
		return
	}
	var remaining *int
	if state.Countdown {
		left := state.Remaining
		remaining = &left
	}
	s.setSignInState(id, state.Status, remaining, state.SignInID)
}

func (s *Server) failSignIn(id uint, err error) {
	s.setSignInState(id, err.Error(), nil, "")
	s.logger.Error("签到任务失败", "id", id, "error", err)
}
