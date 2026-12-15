package main

import (
	"context"
	"time"

	microserver "go-micro.dev/v5/server"
	"go.uber.org/zap"
	"gorm.io/gorm"

	usertokenpb "github.com/Tencent/bk-env-governance/api/proto/usertoken"
	"github.com/Tencent/bk-env-governance/internal/usertoken"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/extapi/authapi"
	usertokenstore "github.com/Tencent/bk-env-governance/pkg/store/usertoken"
)

const (
	userTokenObserveConcurrency = 8
	userTokenObserveTimeout     = 15 * time.Second
)

// userToken 托管用户令牌的组件；user_token.enabled 为假时 manager 与 observer 为 nil。
type userToken struct {
	cfg      config.UserTokenConfig
	manager  *usertoken.Manager
	observer *usertoken.Observer
	logger   *zap.Logger
}

func newUserToken(
	cfg *config.EnvironmentServerConfig, db *gorm.DB, enc crypto.EncryptionService, logger *zap.Logger,
) (*userToken, error) {
	ut := &userToken{cfg: cfg.UserToken, logger: logger}
	if !cfg.UserToken.Enabled {
		return ut, nil
	}
	api, err := authapi.New(authapi.Config{
		URL:       cfg.UserToken.AuthAPIURL,
		AppCode:   cfg.ExtAPI.BkAPIGW.AppCode,
		AppSecret: cfg.ExtAPI.BkAPIGW.AppSecret,
		EnvName:   cfg.UserToken.EnvName,
	})
	if err != nil {
		return nil, err
	}
	ut.manager = usertoken.NewManager(usertokenstore.NewMySQLStore(db), api, enc, usertoken.Config{
		Lease:              cfg.UserToken.Lease,
		RefreshBefore:      cfg.UserToken.RefreshBefore,
		IdleTTL:            cfg.UserToken.IdleTTL,
		MaxRefreshFailures: cfg.UserToken.MaxRefreshFailures,
	}, logger)
	ut.observer = usertoken.NewObserver(usertoken.ObserverConfig{
		Enabled:       true,
		Throttle:      cfg.UserToken.ObserveThrottle,
		MaxConcurrent: userTokenObserveConcurrency,
		Timeout:       userTokenObserveTimeout,
	}, ut.manager.Observe, logger)
	return ut, nil
}

// serverOptions 登录观察拦截器，须排在 AuthWrapper 之后。
func (ut *userToken) serverOptions() []microserver.Option {
	if ut.observer == nil {
		return nil
	}
	return []microserver.Option{microserver.WrapHandler(ut.observer.Wrapper())}
}

// register 注册内部 UserTokenService（不进 gateway）。
func (ut *userToken) register(srv microserver.Server) error {
	var source usertoken.TokenSource
	if ut.manager != nil {
		source = ut.manager
	}
	return usertokenpb.RegisterUserTokenServiceHandler(srv,
		usertoken.NewHandler(source, ut.cfg.Enabled, ut.logger))
}

// startRefresher 开启后台续期，返回停止函数。
func (ut *userToken) startRefresher() (stop func()) {
	if ut.manager == nil || !ut.cfg.RefreshEnabled {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		usertoken.RunRefresher(ctx, ut.manager, ut.cfg.RefreshInterval)
	}()
	return func() {
		cancel()
		<-done
	}
}
