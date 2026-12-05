package panel

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
	ldaputil "github.com/mhsanaei/3x-ui/v3/internal/util/ldap"
	"github.com/mhsanaei/3x-ui/v3/internal/util/totp"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

var (
	ErrNeedTwoFactor      = errors.New("need two factor")
	ErrInvalidTwoFactor   = errors.New("invalid 2fa code")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// UserService provides business logic for user management and authentication.
// It handles user creation, login, password management, and 2FA operations.
type UserService struct {
	settingService service.SettingService
}

// GetFirstUser retrieves the first user from the database.
// This is typically used for initial setup or when there's only one admin user.
func (s *UserService) GetFirstUser() (*model.User, error) {
	db := database.GetDB()

	user := &model.User{}
	err := db.Model(model.User{}).
		First(user).
		Error
	if err != nil {
		return nil, err
	}
	return user, nil
}

// HasDefaultCredential reports that nobody has chosen the login yet: a database
// holds no user before the first start, and an older one may still hold admin/admin.
func (s *UserService) HasDefaultCredential() (bool, error) {
	user, err := s.GetFirstUser()
	if database.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return user.Username == "admin" && crypto.CheckPasswordHash(user.Password, "admin"), nil
}

func (s *UserService) CheckUser(username string, password string, twoFactorCode string) (*model.User, error) {
	db := database.GetDB()

	user := &model.User{}

	err := db.Model(model.User{}).
		Where("username = ?", username).
		First(user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidCredentials
	} else if err != nil {
		logger.Warning("check user err:", err)
		return nil, err
	}

	if !crypto.CheckPasswordHash(user.Password, password) {
		ldapEnabled, _ := s.settingService.GetLdapEnable()
		if !ldapEnabled {
			return nil, ErrInvalidCredentials
		}

		host, _ := s.settingService.GetLdapHost()
		port, _ := s.settingService.GetLdapPort()
		useTLS, _ := s.settingService.GetLdapUseTLS()
		skipVerify, _ := s.settingService.GetLdapInsecureSkipVerify()
		bindDN, _ := s.settingService.GetLdapBindDN()
		ldapPass, _ := s.settingService.GetLdapPassword()
		baseDN, _ := s.settingService.GetLdapBaseDN()
		userFilter, _ := s.settingService.GetLdapUserFilter()
		userAttr, _ := s.settingService.GetLdapUserAttr()

		cfg := ldaputil.Config{
			Host:               host,
			Port:               port,
			UseTLS:             useTLS,
			InsecureSkipVerify: skipVerify,
			BindDN:             bindDN,
			Password:           ldapPass,
			BaseDN:             baseDN,
			UserFilter:         userFilter,
			UserAttr:           userAttr,
		}
		ok, err := ldaputil.AuthenticateUser(cfg, username, password)
		if err != nil || !ok {
			return nil, ErrInvalidCredentials
		}
	}

	if user.Status != "" && user.Status != model.AdminStatusActive {
		return nil, ErrInvalidCredentials
	}

	if user.TwoFactorEnable {
		token := strings.TrimSpace(user.TwoFactorToken)
		code := strings.TrimSpace(twoFactorCode)
		if token == "" {
			return nil, ErrInvalidTwoFactor
		}
		if code == "" {
			return nil, ErrNeedTwoFactor
		}
		if !totp.VerifyWithSkew(token, code, time.Now()) {
			return nil, ErrInvalidTwoFactor
		}
	}

	return user, nil
}

func (s *UserService) BumpLoginEpoch() error {
	db := database.GetDB()
	return db.Model(model.User{}).
		Where("1 = 1").
		Update("login_epoch", gorm.Expr("login_epoch + 1")).
		Error
}

func (s *UserService) BumpLoginEpochForUser(id int) error {
	db := database.GetDB()
	return db.Model(model.User{}).
		Where("id = ?", id).
		Update("login_epoch", gorm.Expr("login_epoch + 1")).
		Error
}

func (s *UserService) VerifyUserTwoFactorCode(user *model.User, code string) error {
	if user == nil || !user.TwoFactorEnable {
		return nil
	}
	token := strings.TrimSpace(user.TwoFactorToken)
	if token == "" || !totp.VerifyWithSkew(token, strings.TrimSpace(code), time.Now()) {
		return common.NewError("invalid two factor code")
	}
	return nil
}

func (s *UserService) EnableTwoFactor(userID int, token, code string) error {
	token = strings.TrimSpace(token)
	code = strings.TrimSpace(code)
	if token == "" || !totp.VerifyWithSkew(token, code, time.Now()) {
		return ErrInvalidTwoFactor
	}
	db := database.GetDB()
	return db.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"two_factor_enable": true,
		"two_factor_token":  token,
		"login_epoch":       gorm.Expr("login_epoch + 1"),
	}).Error
}

func (s *UserService) DisableTwoFactor(userID int, code string) error {
	db := database.GetDB()
	user := &model.User{}
	if err := db.Where("id = ?", userID).First(user).Error; err != nil {
		return err
	}
	if !user.TwoFactorEnable {
		return nil
	}
	if err := s.VerifyUserTwoFactorCode(user, code); err != nil {
		return ErrInvalidTwoFactor
	}
	return db.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"two_factor_enable": false,
		"two_factor_token":  "",
		"login_epoch":       gorm.Expr("login_epoch + 1"),
	}).Error
}

func (s *UserService) ResetTwoFactor(userID int) error {
	db := database.GetDB()
	return db.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"two_factor_enable": false,
		"two_factor_token":  "",
		"login_epoch":       gorm.Expr("login_epoch + 1"),
	}).Error
}

func (s *UserService) UpdateUser(id int, username string, password string) error {
	if len(username) > MaxUsernameLength {
		return fmt.Errorf("username can not be longer than %d bytes", MaxUsernameLength)
	}
	db := database.GetDB()
	hashedPassword, err := crypto.HashPasswordAsBcrypt(password)
	if err != nil {
		return err
	}

	return db.Model(model.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"username":    username,
			"password":    hashedPassword,
			"login_epoch": gorm.Expr("login_epoch + 1"),
		}).
		Error
}

func (s *UserService) UpdateFirstUser(username string, password string) error {
	if username == "" {
		return errors.New("username can not be empty")
	} else if len(username) > MaxUsernameLength {
		return fmt.Errorf("username can not be longer than %d bytes", MaxUsernameLength)
	} else if password == "" {
		return errors.New("password can not be empty")
	}
	hashedPassword, er := crypto.HashPasswordAsBcrypt(password)

	if er != nil {
		return er
	}

	db := database.GetDB()
	user := &model.User{}
	err := db.Model(model.User{}).First(user).Error
	if database.IsNotFound(err) {
		user.Username = username
		user.Password = hashedPassword
		if err := ensureUserOwnerRoleWhenUnset(user); err != nil {
			return err
		}
		return db.Model(model.User{}).Create(user).Error
	} else if err != nil {
		return err
	}
	user.Username = username
	user.Password = hashedPassword
	user.LoginEpoch++
	if err := ensureUserOwnerRoleWhenUnset(user); err != nil {
		return err
	}
	return db.Save(user).Error
}

func ensureUserOwnerRoleWhenUnset(user *model.User) error {
	if user == nil || user.RoleId > 0 {
		return nil
	}
	var role model.AdminRole
	if err := database.GetDB().Where("slug = ?", model.AdminRoleSlugOwner).First(&role).Error; err != nil {
		return err
	}
	user.RoleId = role.Id
	if strings.TrimSpace(user.Status) == "" {
		user.Status = model.AdminStatusActive
	}
	return nil
}

// MaxUsernameLength bounds a panel username: the login route refuses longer names before
// logging or recording them, so no stored name may exceed it.
const MaxUsernameLength = 256
