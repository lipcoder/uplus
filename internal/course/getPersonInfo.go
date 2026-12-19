package course

import "context"

type PersonInfo struct {
	Token    string
	Name     string
	UID      string
	NeedInfo []NeedInfo
}

// GetPersonInfo 获取个人信息，包括 UID、姓名和需要的课程信息
func (c *CourseService) GetPersonInfo(ctx context.Context, token string) (PersonInfo, error) {
	if token == "" {
		return PersonInfo{}, ErrTokenEmpty
	}

	var PersonInfo PersonInfo
	UID, Name, err := c.GetUID(ctx, token)
	if err != nil {
		return PersonInfo, err
	}
	needInfos, err := c.GetTIDCID(ctx, token)
	if err != nil {
		return PersonInfo, err
	}

	PersonInfo.Token = token
	PersonInfo.Name = Name
	PersonInfo.UID = UID
	PersonInfo.NeedInfo = needInfos

	return PersonInfo, nil
}
