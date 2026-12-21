package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/lipcoder/uplus/internal/course"
	"github.com/lipcoder/uplus/internal/database"
	"github.com/lipcoder/uplus/internal/experiment"
)

// ExperimentCourse 是一个账号可进入的课程/教学班组合。
type ExperimentCourse struct {
	CourseID       string `json:"courseId"`
	CourseName     string `json:"courseName"`
	TeachClassID   string `json:"teachClassId"`
	TeachClassName string `json:"teachClassName,omitempty"`
}

// ExperimentClassmate 是教学班中的一位同学。
type ExperimentClassmate struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Code   string `json:"code,omitempty"`
}

// ExperimentOption 是课程中的一个实验。
type ExperimentOption struct {
	TestcaseID string `json:"testcaseId"`
	Name       string `json:"name"`
	Submitted  bool   `json:"submitted"`
}

// withPersonToken 用指定账号的 token 执行 fn；token 失效时重新认证并重试一次。
func (s *Server) withPersonToken(ctx context.Context, id uint, fn func(database.Person, string) error) error {
	person, ok := s.store.PersonByID(id)
	if !ok {
		return ErrNotFound
	}
	err := fn(person, tokenOf(person))
	if err == nil || !isTokenInvalid(err) {
		return err
	}
	if reauthErr := s.reauth(ctx, &person); reauthErr != nil {
		return reauthErr
	}
	return fn(person, tokenOf(person))
}

// ExperimentCourses 列出账号在 U+ 上的课程和教学班。
func (s *Server) ExperimentCourses(ctx context.Context, id uint) ([]ExperimentCourse, error) {
	courses := make([]ExperimentCourse, 0)
	err := s.withPersonToken(ctx, id, func(_ database.Person, token string) error {
		response, err := course.GetCourseInfo(ctx, s.client, s.cfg.CourseBaseURL, token)
		if err != nil {
			return err
		}

		result := make([]ExperimentCourse, 0, len(response.Data))
		for _, c := range response.Data {
			for _, teachClass := range c.TeachClasses {
				if teachClass.ID == "" {
					continue
				}
				result = append(result, ExperimentCourse{
					CourseID:       c.ID,
					CourseName:     c.Name,
					TeachClassID:   teachClass.ID,
					TeachClassName: teachClass.Name,
				})
			}
		}
		courses = result
		return nil
	})
	return courses, err
}

// ExperimentClassmates 列出课程教学班里的全部同学。
func (s *Server) ExperimentClassmates(ctx context.Context, id uint, courseID string, teachClassID string) ([]ExperimentClassmate, error) {
	courseID = strings.TrimSpace(courseID)
	teachClassID = strings.TrimSpace(teachClassID)
	if courseID == "" {
		return nil, fmt.Errorf("courseId 不能为空")
	}
	if teachClassID == "" {
		return nil, fmt.Errorf("teachClassId 不能为空")
	}

	classmates := make([]ExperimentClassmate, 0)
	err := s.withPersonToken(ctx, id, func(_ database.Person, token string) error {
		response, err := course.GetClassmateList(ctx, s.client, s.cfg.CourseBaseURL, token, courseID, teachClassID)
		if err != nil {
			return err
		}
		result := make([]ExperimentClassmate, 0, len(response.Data.Rows))
		for _, row := range response.Data.Rows {
			userID := row.UserID
			if userID == "" {
				userID = row.User.UserID
			}
			result = append(result, ExperimentClassmate{
				UserID: userID,
				Name:   row.User.Name,
				Code:   row.User.Code,
			})
		}
		classmates = result
		return nil
	})
	return classmates, err
}

// Experiments 列出账号所在教学班的实验，并标记账号自己是否已提交报告。
func (s *Server) Experiments(ctx context.Context, id uint, teachClassID string) ([]ExperimentOption, error) {
	teachClassID = strings.TrimSpace(teachClassID)
	if teachClassID == "" {
		return nil, fmt.Errorf("teachClassId 不能为空")
	}

	experiments := make([]ExperimentOption, 0)
	err := s.withPersonToken(ctx, id, func(_ database.Person, token string) error {
		userID, _, err := s.person.GetUID(ctx, token)
		if err != nil {
			return err
		}
		response, err := course.GetExperimentInfo(ctx, s.client, s.cfg.CourseBaseURL, token, teachClassID, userID)
		if err != nil {
			return err
		}
		result := make([]ExperimentOption, 0, len(response.Data.Rows))
		for _, row := range response.Data.Rows {
			testcaseID := row.TestcaseID
			if testcaseID == "" {
				testcaseID = row.Experiment.ID
			}
			if testcaseID == "" {
				continue
			}
			name := row.Experiment.Name
			if name == "" {
				name = testcaseID
			}
			submitted := false
			for _, report := range row.ExperimentReports {
				if report.ReportFileID != "" {
					submitted = true
					break
				}
			}
			result = append(result, ExperimentOption{
				TestcaseID: testcaseID,
				Name:       name,
				Submitted:  submitted,
			})
		}
		experiments = result
		return nil
	})
	return experiments, err
}

// UploadExperimentReport 把一份内存中的实验报告上传并提交到平台。
func (s *Server) UploadExperimentReport(
	ctx context.Context,
	id uint,
	courseID string,
	teachClassID string,
	testcaseID string,
	fileName string,
	data []byte,
) error {
	courseID = strings.TrimSpace(courseID)
	teachClassID = strings.TrimSpace(teachClassID)
	testcaseID = strings.TrimSpace(testcaseID)
	if courseID == "" {
		return fmt.Errorf("courseId 不能为空")
	}
	if teachClassID == "" {
		return fmt.Errorf("teachClassId 不能为空")
	}
	if testcaseID == "" {
		return fmt.Errorf("testcaseId 不能为空")
	}

	return s.withPersonToken(ctx, id, func(_ database.Person, token string) error {
		return course.SubmitExperimentReportData(ctx, s.client, s.cfg.CourseBaseURL, token, courseID, teachClassID, testcaseID, fileName, data)
	})
}

// ExperimentReportDownloadURL 换取某位同学在某次实验中提交的报告临时下载地址。
func (s *Server) ExperimentReportDownloadURL(
	ctx context.Context,
	id uint,
	testcaseID string,
	teachClassID string,
	userID string,
) (string, error) {
	testcaseID = strings.TrimSpace(testcaseID)
	teachClassID = strings.TrimSpace(teachClassID)
	userID = strings.TrimSpace(userID)
	if testcaseID == "" {
		return "", fmt.Errorf("testcaseId 不能为空")
	}
	if teachClassID == "" {
		return "", fmt.Errorf("teachClassId 不能为空")
	}
	if userID == "" {
		return "", fmt.Errorf("userId 不能为空")
	}

	var downloadURL string
	err := s.withPersonToken(ctx, id, func(_ database.Person, token string) error {
		var err error
		downloadURL, err = experiment.DownloadPeopleExperimentFile(ctx, s.client, s.cfg.CourseBaseURL, token, testcaseID, teachClassID, userID)
		return err
	})
	return downloadURL, err
}
