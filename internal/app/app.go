package app

import (
	"errors"
)

type Account struct {
	Phone    string
	Password string
	Token    string
}

var (
	ErrTokenInvalid  = errors.New("token 无效") // ErrTokenInvalid 表示 token 过期或无效。
	CourseSignInNill = errors.New("课程暂无签到")   // CourseSignInNill 表示暂无课程签到信息。
)
