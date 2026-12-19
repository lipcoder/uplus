package course

import (
	"context"
)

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
