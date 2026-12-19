package api

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/lipcoder/uplus/internal/course"
	"github.com/lipcoder/uplus/server"
)

const maxExperimentUploadBody = course.MaxExperimentReportFileSize + (1 << 20)

func (a *API) experimentError(w http.ResponseWriter, action string, err error) {
	if errors.Is(err, server.ErrNotFound) {
		fail(w, http.StatusNotFound, "账号不存在")
		return
	}
	a.logger.Error(action+"失败", "error", err)
	fail(w, http.StatusBadRequest, err.Error())
}

func (a *API) experimentCourses(w http.ResponseWriter, r *http.Request, accountID uint) {
	courses, err := a.server.ExperimentCourses(r.Context(), accountID)
	if err != nil {
		a.experimentError(w, "读取实验课程", err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"courses": courses})
}

func (a *API) experimentClassmates(w http.ResponseWriter, r *http.Request, accountID uint) {
	courseID := strings.TrimSpace(r.URL.Query().Get("courseId"))
	teachClassID := strings.TrimSpace(r.URL.Query().Get("teachClassId"))
	if courseID == "" || teachClassID == "" {
		fail(w, http.StatusBadRequest, "请先选择课程")
		return
	}
	classmates, err := a.server.ExperimentClassmates(r.Context(), accountID, courseID, teachClassID)
	if err != nil {
		a.experimentError(w, "读取同学列表", err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"classmates": classmates})
}

func (a *API) experiments(w http.ResponseWriter, r *http.Request, accountID uint) {
	teachClassID := strings.TrimSpace(r.URL.Query().Get("teachClassId"))
	if teachClassID == "" {
		fail(w, http.StatusBadRequest, "请先选择课程")
		return
	}
	experiments, err := a.server.Experiments(r.Context(), accountID, teachClassID)
	if err != nil {
		a.experimentError(w, "读取实验列表", err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"experiments": experiments})
}

// startExperimentReportUpload 接收实验报告并立即返回 202 + jobId，上传与平台格式转换在后台执行。
// 这样每个 HTTP 请求都很短，不会被 Cloudflare 免费版 100 秒的回源超时（524）打断。
func (a *API) startExperimentReportUpload(w http.ResponseWriter, r *http.Request, accountID uint) {
	r.Body = http.MaxBytesReader(w, r.Body, maxExperimentUploadBody)
	if err := r.ParseMultipartForm(course.MaxExperimentReportFileSize); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(w, http.StatusRequestEntityTooLarge, "上传内容过大，实验报告不能超过20MB")
			return
		}
		fail(w, http.StatusBadRequest, "请使用 multipart/form-data 上传实验报告")
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	courseID := strings.TrimSpace(r.FormValue("courseId"))
	teachClassID := strings.TrimSpace(r.FormValue("teachClassId"))
	testcaseID := strings.TrimSpace(r.FormValue("testcaseId"))
	if courseID == "" || teachClassID == "" || testcaseID == "" {
		fail(w, http.StatusBadRequest, "课程和实验不能为空")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, http.StatusBadRequest, "请选择要上传的实验报告文件")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, course.MaxExperimentReportFileSize+1))
	if err != nil {
		fail(w, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	if len(data) == 0 {
		fail(w, http.StatusBadRequest, "实验报告文件为空")
		return
	}
	if len(data) > course.MaxExperimentReportFileSize {
		fail(w, http.StatusRequestEntityTooLarge, "实验报告文件不能超过20MB")
		return
	}

	fileName := header.Filename
	job, view := a.jobs.create(accountID)
	a.logAction(r, "开始上传实验报告", "accountId", accountID, "jobId", job.id, "testcaseId", testcaseID, "fileName", fileName)
	go a.runUpload(job, accountID, courseID, teachClassID, testcaseID, fileName, data)
	jsonResponse(w, http.StatusAccepted, view)
}

// experimentReportUploadJob 返回当前账号自己的上传任务状态。客户端每秒左右轮询一次即可。
func (a *API) experimentReportUploadJob(w http.ResponseWriter, r *http.Request, accountID uint) {
	jobID := strings.TrimSpace(r.PathValue("jobId"))
	view, ok := a.jobs.view(jobID, accountID)
	if !ok {
		fail(w, http.StatusNotFound, "上传任务不存在或已过期")
		return
	}
	jsonResponse(w, http.StatusOK, view)
}

func (a *API) experimentReportDownloadURL(w http.ResponseWriter, r *http.Request, accountID uint) {
	testcaseID := strings.TrimSpace(r.URL.Query().Get("testcaseId"))
	teachClassID := strings.TrimSpace(r.URL.Query().Get("teachClassId"))
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	if testcaseID == "" || teachClassID == "" || userID == "" {
		fail(w, http.StatusBadRequest, "请选择实验并填写同学 UID")
		return
	}

	downloadURL, err := a.server.ExperimentReportDownloadURL(r.Context(), accountID, testcaseID, teachClassID, userID)
	if err != nil {
		a.experimentError(w, "获取实验报告下载链接", err)
		return
	}
	a.logAction(r, "获取实验报告下载链接", "accountId", accountID, "testcaseId", testcaseID, "userId", userID)
	jsonResponse(w, http.StatusOK, map[string]string{"url": downloadURL})
}
