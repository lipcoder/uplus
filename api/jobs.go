package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	uploadJobPending   = "pending"
	uploadJobSucceeded = "succeeded"
	uploadJobFailed    = "failed"

	// uploadJobTTL 是上传任务在内存里保留的时间；超时后自动清理。
	uploadJobTTL = 15 * time.Minute
	// uploadJobTimeout 是单个上传任务（上传 + 平台格式转换）的最长执行时间。
	uploadJobTimeout = 5 * time.Minute
)

// uploadJob 是一次“上传并提交实验报告”的后台任务。
// 任务只保存在内存里，不改数据库；服务重启后未完成的任务会丢失，客户端重新上传即可。
type uploadJob struct {
	id        string
	accountID uint
	createdAt time.Time
	status    string
	message   string
	errMsg    string
}

// uploadJobView 是返回给客户端的上传任务状态。
type uploadJobView struct {
	JobID   string `json:"jobId"`
	Status  string `json:"status"` // pending / succeeded / failed
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

type uploadJobs struct {
	mu   sync.Mutex
	jobs map[string]*uploadJob
}

func newUploadJobs() *uploadJobs {
	return &uploadJobs{jobs: make(map[string]*uploadJob)}
}

// create 新建一个 pending 任务，并清理过期的任务。
func (j *uploadJobs) create(accountID uint) (*uploadJob, uploadJobView) {
	j.mu.Lock()
	defer j.mu.Unlock()

	now := time.Now()
	for id, job := range j.jobs {
		if now.Sub(job.createdAt) > uploadJobTTL {
			delete(j.jobs, id)
		}
	}
	job := &uploadJob{
		id:        newJobID(),
		accountID: accountID,
		createdAt: now,
		status:    uploadJobPending,
	}
	j.jobs[job.id] = job
	return job, job.view()
}

// view 返回某个账号自己的任务状态；别人的任务一律当作不存在。
func (j *uploadJobs) view(id string, accountID uint) (uploadJobView, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	job, ok := j.jobs[id]
	if !ok || job.accountID != accountID {
		return uploadJobView{}, false
	}
	return job.view(), true
}

func (j *uploadJobs) finish(id string, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	job, ok := j.jobs[id]
	if !ok {
		return
	}
	if err != nil {
		job.status = uploadJobFailed
		job.errMsg = err.Error()
		return
	}
	job.status = uploadJobSucceeded
	job.message = "实验报告已上传并提交"
}

// view 在持有 uploadJobs.mu 时调用（或针对刚刚创建、尚未交给 goroutine 的任务）。
func (j *uploadJob) view() uploadJobView {
	return uploadJobView{JobID: j.id, Status: j.status, Message: j.message, Error: j.errMsg}
}

// runUpload 在后台执行上传 + 提交。ctx 不跟随 HTTP 请求：客户端断开或代理超时都不会打断上传。
func (a *API) runUpload(job *uploadJob, accountID uint, courseID, teachClassID, testcaseID, fileName string, data []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), uploadJobTimeout)
	defer cancel()

	err := a.server.UploadExperimentReport(ctx, accountID, courseID, teachClassID, testcaseID, fileName, data)
	a.jobs.finish(job.id, err)
	if err != nil {
		a.logger.Error("上传实验报告失败", "accountId", accountID, "testcaseId", testcaseID, "error", err)
		return
	}
	a.logger.Info("上传实验报告成功", "accountId", accountID, "testcaseId", testcaseID)
}

func newJobID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic("无法生成上传任务 ID: " + err.Error())
	}
	return hex.EncodeToString(buf)
}
