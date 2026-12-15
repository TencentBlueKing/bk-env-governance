package extapi

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

func TestNewClientSet_SkipsBCSWhenURLTmplEmpty(t *testing.T) {
	t.Parallel()

	cs, err := NewClientSet(config.ExtAPIConfig{}, zap.NewNop())
	require.NoError(t, err)
	require.NotNil(t, cs)
	require.Nil(t, cs.BCS)
}

func TestNewClientSet_InitializesBCSWhenURLTmplSet(t *testing.T) {
	t.Parallel()

	cs, err := NewClientSet(config.ExtAPIConfig{
		BkAPIGW: config.BkAPIGWConfig{
			URLTmpl:   "http://{{ apiName }}.example.com/{{ stage }}",
			AppCode:   "app",
			AppSecret: "sec",
		},
	}, zap.NewNop())
	require.NoError(t, err)
	require.NotNil(t, cs.BCS)
}

func TestNewClientSet_InitializesDeliveryClients(t *testing.T) {
	t.Parallel()

	cs, err := NewClientSet(config.ExtAPIConfig{
		BkAPIGW: config.BkAPIGWConfig{
			URLTmpl:   "https://{{ apiName }}.example.com/{{ stage }}",
			AppCode:   "test",
			AppSecret: "test",
		},
		TxCMDB: config.TxCMDBConfig{
			BaseURL: "https://cmdb.example.com",
			AppID:   "test",
			AppKey:  "test",
		},
	}, nil)
	require.NoError(t, err)
	require.NotNil(t, cs.BKCC)
	require.NotNil(t, cs.TxCMDB)
	require.NotNil(t, cs.BKSops)
}

func TestNewClientSet_RejectsInvalidURLTmpl(t *testing.T) {
	t.Parallel()

	_, err := NewClientSet(config.ExtAPIConfig{
		BkAPIGW: config.BkAPIGWConfig{URLTmpl: "http://{{ apiName"},
	}, zap.NewNop())
	require.Error(t, err)
}
