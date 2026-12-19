package course

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

var (
	ErrExperimentEmpty = errors.New("本课程没有实验")
)

// ExperimentService 负责任务中实验相关的查询与下载
type ExperimentService struct {
	client   *http.Client
	basicUrl string
}

func NewExperimentService(client *http.Client, basicUrl string) *ExperimentService {
	return &ExperimentService{client: client, basicUrl: basicUrl}
}

// GetOtherUIDByGetAllExperimentInfo 收集一个教学班所有实验报告里的学生 UID
func (c *ExperimentService) GetOtherUIDByGetAllExperimentInfo(ctx context.Context, token string, teachClassID string) ([]string, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if teachClassID == "" {
		return nil, ErrTeachClassIDEmpty
	}
	response, err := GetAllExperimentInfo(ctx, c.client, c.basicUrl, token, teachClassID)
	if err != nil {
		return nil, err
	}
	if len(response.Data.Rows) == 0 {
		return nil, ErrExperimentEmpty
	}

	seen := make(map[string]bool)
	UIDs := make([]string, 0)
	for _, row := range response.Data.Rows {
		for _, report := range row.ExperimentReports {
			if report.UserID == "" || seen[report.UserID] {
				continue
			}
			seen[report.UserID] = true
			UIDs = append(UIDs, report.UserID)
		}
	}
	return UIDs, nil
}

type ExperimentFileInfo struct {
	NeedInfo
	ExperimentName       string
	PersonExperimentInfo []PersonExperimentInfo
}

type PersonExperimentInfo struct {
	UserID       string
	ReportFileID string
}

// GetExperimentFile 下载实验报告文件，保存到本地，并根据文件内容判断文件类型（PDF 或 DOCX），然后重命名文件。
func (c *ExperimentService) GetExperimentFile(ctx context.Context, token string, teachID string, UID string) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if teachID == "" {
		return ErrTeachClassIDEmpty
	}
	if UID == "" {
		return ErrUserIDEmpty
	}

	response, err := GetExperimentInfo(ctx, c.client, c.basicUrl, token, teachID, UID)
	if err != nil {
		return err
	}

	if len(response.Data.Rows) == 0 {
		return ErrExperimentEmpty
	}

	for _, row := range response.Data.Rows {
		if len(row.ExperimentReports) == 0 {
			return fmt.Errorf("没有实验报告文件")
		}
		FilePath := fmt.Sprintf("./data/%s_%s", row.Experiment.Name, row.ExperimentReports[0].ReportFileID)
		bytes, err := DownloadExperimentReport(ctx, c.client, c.basicUrl, token, row.ExperimentReports[0].ReportFileID, FilePath)
		if err != nil {
			return err
		}
		if bytes == 0 {
			return fmt.Errorf("文件下载失败")
		}
		FileExt, err := DetectFileExt(FilePath)
		if err != nil {
			return err
		}
		newFilePath := FilePath + FileExt
		if err := os.Rename(FilePath, newFilePath); err != nil {
			return err
		}
	}
	return nil
}

func DetectFileExt(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	head := make([]byte, 1024)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if bytes.Contains(head, []byte("%PDF-")) {
		return ".pdf", nil
	}

	// 非 PDF，读全量判断 docx
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return DetectExt(data) // 这里会走 zip 分支
}

// DetectExt 检测文件类型，返回文件扩展名（.pdf 或 .docx），无法识别时返回错误。
func DetectExt(data []byte) (string, error) {
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	if bytes.Contains(head, []byte("%PDF-")) {
		return ".pdf", nil
	}
	if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		for _, f := range zr.File {
			if f.Name == "word/document.xml" {
				return ".docx", nil
			}
		}
	}
	return "", errors.New("无法识别文件类型")
}
