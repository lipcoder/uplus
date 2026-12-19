package course

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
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

// DownloadedFile 是一份已经读入内存的实验报告。
// 调用方可以直接把 Data 写给 *http.Response，也可以由 App 写入自己的缓存目录，不需要经过本地临时文件。
type DownloadedFile struct {
	ExperimentID   string
	ExperimentName string
	AttachmentID   string
	FileName       string // 已根据实验名和真实扩展名生成，可直接用于 Content-Disposition
	Ext            string // ".pdf" / ".docx"
	ContentType    string
	Size           int64
	Data           []byte
}

// ContentDisposition 返回可直接写入响应头的值，中文文件名会按 RFC 2231 编码。
func (f *DownloadedFile) ContentDisposition() string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": f.FileName})
}

// ReportLink 是实验报告的短期签名下载地址，不包含文件内容。
// 适用于手机 App 或前端直接下载，避免文件字节经过业务服务器。
type ReportLink struct {
	ExperimentID   string    `json:"experimentId"`
	ExperimentName string    `json:"experimentName"`
	AttachmentID   string    `json:"attachmentId"`
	FileName       string    `json:"fileName"` // 客户端保存时建议使用的文件名
	Ext            string    `json:"ext"`
	URL            string    `json:"url"`
	ExpiresAt      time.Time `json:"expiresAt"` // URL 中 Expires 参数对应的失效时间；解析不到时为零值
}

type reportReference struct {
	experimentID   string
	experimentName string
	attachmentID   string
}

// GetCourseReports 获取一个教学班内所有已提交的实验报告，并把文件内容放在内存中返回。
// 没有提交报告的实验会被跳过；若全部实验都没有提交报告，则返回 ErrExperimentFileEmpty。
func (c *ExperimentService) GetCourseReports(ctx context.Context, token string, teachID string, UID string) ([]*DownloadedFile, error) {
	references, err := c.courseReportReferences(ctx, token, teachID, UID)
	if err != nil {
		return nil, err
	}

	files := make([]*DownloadedFile, 0, len(references))
	for _, reference := range references {
		file, err := c.FetchAttachment(ctx, token, reference.attachmentID)
		if err != nil {
			return nil, fmt.Errorf("下载实验 %q 的报告失败: %w", reference.experimentName, err)
		}
		file.ExperimentID = reference.experimentID
		file.ExperimentName = reference.experimentName
		file.FileName = sanitizeFileName(reference.experimentName) + file.Ext
		files = append(files, file)
	}
	return files, nil
}

// GetCourseReportLinks 获取一个教学班内所有已提交实验报告的短期签名地址，不读取文件内容。
// 客户端应在 ExpiresAt 之前下载；过期后重新调用本方法即可。签名地址本身具有下载权限，请勿公开缓存。
func (c *ExperimentService) GetCourseReportLinks(ctx context.Context, token string, teachID string, UID string) ([]*ReportLink, error) {
	references, err := c.courseReportReferences(ctx, token, teachID, UID)
	if err != nil {
		return nil, err
	}

	links := make([]*ReportLink, 0, len(references))
	for _, reference := range references {
		signedURL, err := c.getSignedURL(ctx, token, reference.attachmentID)
		if err != nil {
			return nil, fmt.Errorf("获取实验 %q 的报告下载地址失败: %w", reference.experimentName, err)
		}
		u, err := url.Parse(signedURL)
		if err != nil {
			return nil, fmt.Errorf("解析实验 %q 的报告下载地址失败: %w", reference.experimentName, err)
		}

		ext := strings.ToLower(path.Ext(u.Path))
		if ext == "" {
			return nil, fmt.Errorf("实验 %q 的报告下载地址缺少扩展名", reference.experimentName)
		}
		links = append(links, &ReportLink{
			ExperimentID:   reference.experimentID,
			ExperimentName: reference.experimentName,
			AttachmentID:   reference.attachmentID,
			FileName:       sanitizeFileName(reference.experimentName) + ext,
			Ext:            ext,
			URL:            signedURL,
			ExpiresAt:      signedURLExpiry(u),
		})
	}
	return links, nil
}

// FetchAttachment 换取签名地址并把一份附件读入内存。
// 文件格式优先取签名 URL 对象路径的后缀；只有路径里没有扩展名时才读取内容做魔数检测。
func (c *ExperimentService) FetchAttachment(ctx context.Context, token string, attachmentID string) (*DownloadedFile, error) {
	signedURL, err := c.getSignedURL(ctx, token, attachmentID)
	if err != nil {
		return nil, err
	}

	u, err := url.Parse(signedURL)
	if err != nil {
		return nil, fmt.Errorf("解析下载地址失败: %w", err)
	}
	ext := strings.ToLower(path.Ext(u.Path))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signedURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载实验报告失败: status=%d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, ErrExperimentFileEmpty
	}

	if ext == "" {
		ext, err = DetectExt(data)
		if err != nil {
			return nil, fmt.Errorf("识别实验报告格式失败: %w", err)
		}
	}

	return &DownloadedFile{
		AttachmentID: attachmentID,
		FileName:     sanitizeFileName(attachmentID) + ext,
		Ext:          ext,
		ContentType:  contentTypeByExt(ext),
		Size:         int64(len(data)),
		Data:         data,
	}, nil
}

// getSignedURL 调用 U+ 的换签名接口。返回的地址有有效期，且 U+ 会用
// response-content-type 强制覆盖响应头，因此 Content-Type 不能用来判断格式。
func (c *ExperimentService) getSignedURL(ctx context.Context, token string, attachmentID string) (string, error) {
	if token == "" {
		return "", ErrTokenEmpty
	}
	if attachmentID == "" {
		return "", ErrFileIDEmpty
	}

	reqURL, err := url.JoinPath(c.basicUrl, "api", "attachment", "attachments", attachmentID, "download", "new")
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("accept", "application/json")
	req.Header.Set("x-access-token", token)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("换签名地址失败: status=%d", resp.StatusCode)
	}

	var result ExperimentReportResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("解析换签名地址响应失败: %w", err)
	}
	if result.Code != 2000000 || result.Data == "" {
		return "", fmt.Errorf("换签名地址失败: code=%d, message=%s", result.Code, result.Message)
	}
	return result.Data, nil
}

func (c *ExperimentService) courseReportReferences(ctx context.Context, token string, teachID string, UID string) ([]reportReference, error) {
	response, err := GetExperimentInfo(ctx, c.client, c.basicUrl, token, teachID, UID)
	if err != nil {
		return nil, err
	}
	if len(response.Data.Rows) == 0 {
		return nil, ErrExperimentEmpty
	}

	references := make([]reportReference, 0, len(response.Data.Rows))
	for _, row := range response.Data.Rows {
		if len(row.ExperimentReports) == 0 {
			continue
		}
		reference := reportReference{
			experimentID:   row.Experiment.ID,
			experimentName: row.Experiment.Name,
			attachmentID:   row.ExperimentReports[0].ReportFileID,
		}
		references = append(references, reference)
	}
	if len(references) == 0 {
		return nil, ErrExperimentFileEmpty
	}
	return references, nil
}

func contentTypeByExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".pdf":
		return "application/pdf"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	default:
		return "application/octet-stream"
	}
}

func signedURLExpiry(u *url.URL) time.Time {
	seconds, err := strconv.ParseInt(u.Query().Get("Expires"), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

// sanitizeFileName 清理跨平台下载时非法的文件名，只返回文件名主体，不包含扩展名。
func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f:
			return '_'
		case strings.ContainsRune(`<>:"/\|?*`, r):
			return '_'
		default:
			return r
		}
	}, name)
	name = strings.TrimRight(name, " .")
	if name == "" {
		name = "实验报告"
	}

	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if isWindowsReservedName(strings.ToUpper(strings.TrimSpace(base))) {
		name = "_" + name
	}
	return name
}

func isWindowsReservedName(name string) bool {
	switch name {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(name) == 4 && (strings.HasPrefix(name, "COM") || strings.HasPrefix(name, "LPT")) {
		return name[3] >= '1' && name[3] <= '9'
	}
	return false
}

// DetectExt 检测文件内容类型，返回扩展名（.pdf 或 .docx），无法识别时返回错误。
// 它只作为签名 URL 路径无法提供扩展名时的兜底，不应作为常规路径。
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
