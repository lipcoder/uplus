package web

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/lipcoder/uplus/internal/course"
	"github.com/lipcoder/uplus/server"
)

const maxExperimentUploadBody = course.MaxExperimentReportFileSize + (1 << 20)

func accountID(w http.ResponseWriter, r *http.Request) (uint, bool) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil || id == 0 {
		fail(w, http.StatusNotFound, "账号不存在")
		return 0, false
	}
	return uint(id), true
}

func (a *api) experimentError(w http.ResponseWriter, action string, err error) {
	if errors.Is(err, server.ErrNotFound) {
		fail(w, http.StatusNotFound, "账号不存在")
		return
	}
	a.logger.Error(action+"失败", "error", err)
	fail(w, http.StatusBadRequest, err.Error())
}

func (a *api) experimentCourses(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	courses, err := a.server.ExperimentCourses(r.Context(), id)
	if err != nil {
		a.experimentError(w, "读取实验课程", err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"courses": courses})
}

func (a *api) experimentClassmates(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	courseID := strings.TrimSpace(r.URL.Query().Get("courseId"))
	teachClassID := strings.TrimSpace(r.URL.Query().Get("teachClassId"))
	if courseID == "" || teachClassID == "" {
		fail(w, http.StatusBadRequest, "请先选择课程")
		return
	}
	classmates, err := a.server.ExperimentClassmates(r.Context(), id, courseID, teachClassID)
	if err != nil {
		a.experimentError(w, "读取同学列表", err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"classmates": classmates})
}

func (a *api) experiments(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	teachClassID := strings.TrimSpace(r.URL.Query().Get("teachClassId"))
	if teachClassID == "" {
		fail(w, http.StatusBadRequest, "请先选择课程")
		return
	}
	experiments, err := a.server.Experiments(r.Context(), id, teachClassID)
	if err != nil {
		a.experimentError(w, "读取实验列表", err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"experiments": experiments})
}

func (a *api) uploadExperimentReport(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}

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

	if err := a.server.UploadExperimentReport(r.Context(), id, courseID, teachClassID, testcaseID, header.Filename, data); err != nil {
		a.experimentError(w, "上传实验报告", err)
		return
	}
	a.logAction(r, "上传实验报告", "id", id, "testcaseId", testcaseID, "fileName", header.Filename)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "实验报告已上传并提交"})
}

func (a *api) experimentReportDownloadURL(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	testcaseID := strings.TrimSpace(r.URL.Query().Get("testcaseId"))
	teachClassID := strings.TrimSpace(r.URL.Query().Get("teachClassId"))
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	if testcaseID == "" || teachClassID == "" || userID == "" {
		fail(w, http.StatusBadRequest, "请选择实验并填写同学 UID")
		return
	}

	downloadURL, err := a.server.ExperimentReportDownloadURL(r.Context(), id, testcaseID, teachClassID, userID)
	if err != nil {
		a.experimentError(w, "获取实验报告下载链接", err)
		return
	}
	a.logAction(r, "获取实验报告下载链接", "id", id, "testcaseId", testcaseID, "userId", userID)
	jsonResponse(w, http.StatusOK, map[string]string{"url": downloadURL})
}
