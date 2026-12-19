package server

import (
	"fmt"
	"strings"
)

// label 返回这门课程作业情况的一句话描述，页面直接显示它。
func (c CourseHomework) label() string {
	if c.Error != "" {
		return c.Error
	}

	var text string
	switch {
	case !c.HasHomework:
		text = "无作业"
	case c.Pending > 0 || c.PendingSubmit > 0 || c.Expired > 0 || c.Skipped > 0:
		parts := make([]string, 0, 3)
		if c.Pending > 0 {
			parts = append(parts, fmt.Sprintf("%d 题待答", c.Pending))
		}
		if c.PendingSubmit > 0 {
			parts = append(parts, fmt.Sprintf("%d 份待提交", c.PendingSubmit))
		}
		if c.Expired > 0 {
			parts = append(parts, fmt.Sprintf("%d 份已截止", c.Expired))
		}
		if c.Skipped > 0 {
			parts = append(parts, fmt.Sprintf("%d 个已跳过", c.Skipped))
		}
		text = strings.Join(parts, "、")
	case c.Submitted > 0:
		text = "已提交"
	default:
		text = "有作业"
	}

	if c.Warning != "" {
		text += "；" + c.Warning
	}
	return text
}
