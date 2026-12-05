package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// DefaultTime 是新账号 Time 字段的默认值。
const DefaultTime = 10

// ErrPersonNotFound 表示按 ID 找不到账号。
var ErrPersonNotFound = errors.New("账号不存在")

// Person 对应 persons 表中的一条账号记录。
// Password、Token、RefreshToken、LastTime 允许为空。
type Person struct {
	ID              uint   `gorm:"primaryKey"`
	Phone           string `gorm:"uniqueIndex;not null"`
	Password        *string
	Token           *string
	RefreshToken    *string
	HomeworkEnabled bool `gorm:"not null;default:false"`
	SignInEnabled   bool `gorm:"not null;default:false"`
	LastTime        *time.Time
	Time            int `gorm:"not null;default:10"` // 距离签到结束的时间
}

func (Person) TableName() string { return "persons" }

// Store 持有数据库连接，并在内存中缓存全部账号。
// 所有增删改方法都会同时更新数据库和 Store.Persons。
type Store struct {
	DB      *gorm.DB
	Persons []Person

	mu sync.RWMutex
}

// Open 打开数据库（不存在则创建），初始化表结构并把全部账号加载到 Store.Persons。
func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("数据库路径不能为空")
	}

	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("获取数据库连接失败: %w", err)
	}
	// SQLite 同一时刻只允许一个写入者，限制连接数避免 database is locked。
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	store := &Store{DB: db}
	if err := store.Init(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := store.Load(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if path != ":memory:" {
		if err := os.Chmod(path, 0o600); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("设置数据库文件权限失败: %w", err)
		}
	}
	return store, nil
}

// Init 创建或迁移 persons 表。
func (s *Store) Init(ctx context.Context) error {
	if err := s.DB.WithContext(ctx).AutoMigrate(&Person{}); err != nil {
		return fmt.Errorf("初始化数据库失败: %w", err)
	}
	return nil
}

// Load 从数据库重新加载全部账号，覆盖 Store.Persons。
func (s *Store) Load(ctx context.Context) error {
	var persons []Person
	if err := s.DB.WithContext(ctx).Order("id").Find(&persons).Error; err != nil {
		return fmt.Errorf("读取账号失败: %w", err)
	}
	s.mu.Lock()
	s.Persons = persons
	s.mu.Unlock()
	return nil
}

// All 返回全部账号的副本，可安全地在其他 goroutine 中使用。
func (s *Store) All() []Person {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Person(nil), s.Persons...)
}

// PersonByID 返回指定 ID 的账号副本。
func (s *Store) PersonByID(id uint) (Person, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Persons {
		if p.ID == id {
			return p, true
		}
	}
	return Person{}, false
}

// PersonByPhone 返回指定手机号的账号副本。
func (s *Store) PersonByPhone(phone string) (Person, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Persons {
		if p.Phone == phone {
			return p, true
		}
	}
	return Person{}, false
}

// Close 关闭数据库连接。
func (s *Store) Close() error {
	sqlDB, err := s.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Add 新增账号：password 为 nil 时保存为 NULL；
// HomeworkEnabled、SignInEnabled 默认关闭，Time 默认 DefaultTime。
func (s *Store) Add(ctx context.Context, phone string, password *string) (*Person, error) {
	if phone == "" {
		return nil, errors.New("手机号不能为空")
	}
	person := Person{Phone: phone, Password: password, Time: DefaultTime}
	if err := s.DB.WithContext(ctx).Create(&person).Error; err != nil {
		return nil, fmt.Errorf("新增账号失败: %w", err)
	}
	s.mu.Lock()
	s.Persons = append(s.Persons, person)
	s.mu.Unlock()
	return &person, nil
}

// update 按 ID 更新一列，并同步 Store.Persons。
func (s *Store) update(ctx context.Context, id uint, columns map[string]any, apply func(*Person)) error {
	result := s.DB.WithContext(ctx).Model(&Person{}).Where("id = ?", id).Updates(columns)
	if result.Error != nil {
		return fmt.Errorf("更新账号失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrPersonNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Persons {
		if s.Persons[i].ID == id {
			apply(&s.Persons[i])
			return nil
		}
	}
	return ErrPersonNotFound
}

// UpdatePassword 修改密码；password 为 nil 时置空。
func (s *Store) UpdatePassword(ctx context.Context, id uint, password *string) error {
	return s.update(ctx, id, map[string]any{"password": password}, func(p *Person) { p.Password = password })
}

// UpdateToken 修改 token；token 为 nil 时置空。
func (s *Store) UpdateToken(ctx context.Context, id uint, token *string) error {
	return s.update(ctx, id, map[string]any{"token": token}, func(p *Person) { p.Token = token })
}

// UpdateRefreshToken 修改 refresh token；refreshToken 为 nil 时置空。
func (s *Store) UpdateRefreshToken(ctx context.Context, id uint, refreshToken *string) error {
	return s.update(ctx, id, map[string]any{"refresh_token": refreshToken}, func(p *Person) { p.RefreshToken = refreshToken })
}

// UpdateSignInEnabled 开启或关闭自动签到。
func (s *Store) UpdateSignInEnabled(ctx context.Context, id uint, enabled bool) error {
	return s.update(ctx, id, map[string]any{"sign_in_enabled": enabled}, func(p *Person) { p.SignInEnabled = enabled })
}

// UpdateHomeworkEnabled 开启或关闭自动作业。
func (s *Store) UpdateHomeworkEnabled(ctx context.Context, id uint, enabled bool) error {
	return s.update(ctx, id, map[string]any{"homework_enabled": enabled}, func(p *Person) { p.HomeworkEnabled = enabled })
}

// UpdateLastTime 更新上次签到时间。
func (s *Store) UpdateLastTime(ctx context.Context, id uint, lastTime time.Time) error {
	return s.update(ctx, id, map[string]any{"last_time": lastTime}, func(p *Person) { p.LastTime = &lastTime })
}

// UpdateTime 更新 Time 字段（距离签到结束的时间）。
func (s *Store) UpdateTime(ctx context.Context, id uint, seconds int) error {
	return s.update(ctx, id, map[string]any{"time": seconds}, func(p *Person) { p.Time = seconds })
}

// Delete 删除账号，并从 Store.Persons 中移除。
func (s *Store) Delete(ctx context.Context, id uint) error {
	result := s.DB.WithContext(ctx).Delete(&Person{}, id)
	if result.Error != nil {
		return fmt.Errorf("删除账号失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrPersonNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Persons {
		if s.Persons[i].ID == id {
			s.Persons = append(s.Persons[:i], s.Persons[i+1:]...)
			return nil
		}
	}
	return ErrPersonNotFound
}
