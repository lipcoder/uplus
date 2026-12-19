package course

import (
	"context"
	"fmt"
	"net/http"
)

type PersonInfo struct {
	Token    string
	Name     string
	UID      string
	NeedInfo []NeedInfo
}

// PersonService 负责获取个人信息与需要的课程信息
type PersonService struct {
	client   *http.Client
	basicUrl string
}

func NewPersonService(client *http.Client, basicUrl string) *PersonService {
	return &PersonService{client: client, basicUrl: basicUrl}
}

// GetUID 获取用户的 UID
func (s *PersonService) GetUID(ctx context.Context, token string) (string, string, error) {
	if token == "" {
		return "", "", ErrTokenEmpty
	}

	response, err := GetStudentInfo(ctx, s.client, s.basicUrl, token)
	if err != nil {
		return "", "", err
	}

	if response.Data.Identity.UserID == "" {
		return "", "", ErrUserIDEmpty
	}

	return response.Data.Identity.UserID, response.Data.Identity.Username, nil
}

// NeedInfo 是一门课程的基础信息，一个 NeedInfo 对应一个科目
type NeedInfo struct {
	CourseName   string
	CourseID     string
	TeachClassID string
	PeopleInfo   []peopleInfo
}

type peopleInfo struct {
	Name string
	UID  string
}

// GetTIDCIDUID 获取课程的 TeachClassID 和 CourseID，以及课程下的学生 UID 列表
func (s *PersonService) GetTIDCIDUID(ctx context.Context, token string) ([]NeedInfo, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}

	UID, _, err := s.GetUID(ctx, token)
	if err != nil {
		return nil, err
	}

	response, err := GetCourseInfo(ctx, s.client, s.basicUrl, token)
	if err != nil {
		return nil, err
	}

	if len(response.Data) == 0 {
		return nil, fmt.Errorf("%w,%w", ErrCourseIDEmpty, ErrTeachClassIDEmpty)
	}

	needInfos := make([]NeedInfo, 0, len(response.Data))
	for _, course := range response.Data {
		if course.ID == "" {
			return nil, ErrCourseIDEmpty
		}
		info := NeedInfo{CourseName: course.Name, CourseID: course.ID}
		if len(course.TeachClasses) > 0 {
			info.TeachClassID = course.TeachClasses[0].ID
		}
		if info.TeachClassID != "" {
			classmates, err := GetClassmateList(ctx, s.client, s.basicUrl, token, info.CourseID, info.TeachClassID)
			if err != nil {
				return nil, err
			}
			for _, classmate := range classmates.Data.Rows {
				if classmate.User.UserID == "" || classmate.User.UserID == UID {
					continue
				}
				info.PeopleInfo = append(info.PeopleInfo, peopleInfo{
					Name: classmate.User.Name,
					UID:  classmate.User.UserID,
				})
			}
		}
		needInfos = append(needInfos, info)
	}
	return needInfos, nil
}

// GetPersonInfo 获取个人信息，包括 UID、姓名和需要的课程信息
func (s *PersonService) GetPersonInfo(ctx context.Context, token string) (PersonInfo, error) {
	if token == "" {
		return PersonInfo{}, ErrTokenEmpty
	}

	var PersonInfo PersonInfo
	UID, Name, err := s.GetUID(ctx, token)
	if err != nil {
		return PersonInfo, err
	}
	needInfos, err := s.GetTIDCIDUID(ctx, token)
	if err != nil {
		return PersonInfo, err
	}

	PersonInfo.Token = token
	PersonInfo.Name = Name
	PersonInfo.UID = UID
	PersonInfo.NeedInfo = needInfos

	return PersonInfo, nil
}
