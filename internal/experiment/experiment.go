package experiment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/lipcoder/uplus/internal/course"
)

var (
	ErrExperimentEmpty     = errors.New("本课程没有实验")
	ErrExperimentFileEmpty = errors.New("实验报告文件为空")
)

// ExperimentService 负责任务中实验相关的查询与下载
type ExperimentService struct {
	client   *http.Client
	basicUrl string
}

func NewExperimentService(client *http.Client, basicUrl string) *ExperimentService {
	return &ExperimentService{client: client, basicUrl: basicUrl}
}

// DownloadPeopleExperimentFile 获取某个学生在一次实验中提交的报告原件的临时下载链接。
func DownloadPeopleExperimentFile(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	testcaseID string,
	teachClassID string,
	userID string,
) (string, error) {
	if token == "" {
		return "", course.ErrTokenEmpty
	}
	if testcaseID == "" {
		return "", fmt.Errorf("testcaseId 为空")
	}
	if teachClassID == "" {
		return "", course.ErrTeachClassIDEmpty
	}
	if userID == "" {
		return "", course.ErrUserIDEmpty
	}

	response, err := course.GetExperimentInfo(ctx, client, basicUrl, token, teachClassID, userID)
	if err != nil {
		return "", err
	}
	if len(response.Data.Rows) == 0 {
		return "", ErrExperimentEmpty
	}

	reportFileID := ""
	for _, row := range response.Data.Rows {
		if row.TestcaseID != testcaseID && row.Experiment.ID != testcaseID {
			continue
		}
		if len(row.ExperimentReports) == 0 || row.ExperimentReports[0].ReportFileID == "" {
			return "", fmt.Errorf("实验 %s 还没有提交报告", testcaseID)
		}
		reportFileID = row.ExperimentReports[0].ReportFileID
		break
	}
	if reportFileID == "" {
		return "", fmt.Errorf("未找到实验 %s", testcaseID)
	}

	return getAttachmentDownloadURL(ctx, client, basicUrl, token, reportFileID)
}

// getAttachmentDownloadURL 把 U+ 的报告文件 ID 换成一个已签名的 OBS 地址。
// 返回的地址可以直接交给浏览器或 App 下载；有效期约 50 分钟，过期后重新获取即可。
func getAttachmentDownloadURL(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	reportFileID string,
) (string, error) {
	reqURL, err := url.JoinPath(basicUrl, "api", "attachment", "attachments", reportFileID, "download", "new")
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("获取实验报告下载链接失败: status=%d", resp.StatusCode)
	}

	var result course.ExperimentReportResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("解析实验报告下载链接失败: %w", err)
	}
	if result.Code != 2000000 || result.Data == "" {
		return "", fmt.Errorf("获取实验报告下载链接失败: code=%d, message=%s", result.Code, result.Message)
	}
	return result.Data, nil
}
