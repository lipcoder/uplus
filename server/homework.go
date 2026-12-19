package server

import (
	"context"

	"github.com/lipcoder/uplus/internal/database"
	"github.com/lipcoder/uplus/internal/homework"
)

// runHomework 是单个账号的作业任务。检查课程作业、等待退避和提交作业都由
// homework.HomeworkService.AutoHomework 在内部完成，这里只负责 token 失效时重新认证并重启。
func (s *Server) runHomework(ctx context.Context, id uint) {
	retry := s.homeworkRetry(id)
	for ctx.Err() == nil {
		p, ok := s.store.PersonByID(id)
		if !ok || !p.HomeworkEnabled {
			return
		}

		states := make(chan homework.HomeworkState)
		result := make(chan error, 1)
		go func() {
			defer close(states)
			result <- s.homework.AutoHomeworkWithRetry(ctx, tokenOf(p), s.cfg.AIToken, s.cfg.HomeworkInterval, retry, states)
		}()
		for state := range states {
			s.applyHomeworkState(p.ID, state)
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
				s.failHomework(p.ID, reauthErr)
			} else {
				continue
			}
		} else {
			s.failHomework(p.ID, runErr)
		}
		if !sleep(ctx, s.cfg.HomeworkInterval) {
			return
		}
	}
}

// applyHomeworkState 把 AutoHomework 通过 channel 返回的状态同步到页面。
func (s *Server) applyHomeworkState(id uint, state homework.HomeworkState) {
	if state.Status != "" {
		s.setHomeworkState(id, state.Status, state.Pending)
	}
	if state.Courses == nil {
		return
	}
	courses := make([]CourseHomework, 0, len(state.Courses))
	for _, c := range state.Courses {
		item := CourseHomework{
			Name:          c.Name,
			HasHomework:   c.HasHomework,
			Pending:       c.Pending,
			PendingSubmit: c.PendingSubmit,
			Submitted:     c.Submitted,
			Expired:       c.Expired,
			Error:         c.Error,
			Warning:       c.Warning,
		}
		item.Label = item.label()
		courses = append(courses, item)
	}
	s.setHomeworkCourses(id, courses)
}

// checkHomework 执行一轮作业检查，供一次性调用与测试使用。
func (s *Server) checkHomework(ctx context.Context, p database.Person) {
	state, err := s.homework.CheckHomework(ctx, tokenOf(p), s.cfg.AIToken)
	s.applyHomeworkState(p.ID, state)
	if err != nil && isTokenInvalid(err) {
		if reauthErr := s.reauth(ctx, &p); reauthErr != nil {
			s.failHomework(p.ID, reauthErr)
			return
		}
		state, err = s.homework.CheckHomework(ctx, tokenOf(p), s.cfg.AIToken)
		s.applyHomeworkState(p.ID, state)
	}
	if err != nil {
		s.failHomework(p.ID, err)
	}
}

func (s *Server) failHomework(id uint, err error) {
	s.setHomeworkState(id, "自动作业失败: "+err.Error(), 0)
	s.logger.Error("自动作业失败", "id", id, "error", err)
}

// homeworkRetry 返回账号共用的作业失败退避状态。
func (s *Server) homeworkRetry(accountID uint) *homework.RetryState {
	s.homeworkMu.Lock()
	defer s.homeworkMu.Unlock()
	if s.homeworkRetries == nil {
		s.homeworkRetries = make(map[uint]*homework.RetryState)
	}
	retry := s.homeworkRetries[accountID]
	if retry == nil {
		retry = homework.NewRetryState()
		s.homeworkRetries[accountID] = retry
	}
	return retry
}

// homeworkCooling 报告这个作业是否还在失败退避期内。
func (s *Server) homeworkCooling(accountID uint, publishID string) bool {
	return s.homeworkRetry(accountID).Cooling(publishID)
}

// recordHomeworkFailure 记录失败并设置退避：1、2、4、8、16、30 分钟。
func (s *Server) recordHomeworkFailure(accountID uint, publishID string) {
	s.homeworkRetry(accountID).RecordFailure(publishID)
}

// clearHomeworkFailure 在作业最终成功（或发现已提交）后清除退避记录。
func (s *Server) clearHomeworkFailure(accountID uint, publishID string) {
	s.homeworkRetry(accountID).ClearFailure(publishID)
}
