package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestModelTableNamesAndRegistry(t *testing.T) {
	assert.Equal(t, "saas_scene_packs", ScenePack{}.TableName())
	assert.Equal(t, "saas_space_scene_bindings", SpaceSceneBinding{}.TableName())
	assert.Equal(t, "saas_tcaplus_zone_reservations", TcaplusZoneReservation{}.TableName())
	assert.Equal(t, "saas_env_extensions", EnvExtension{}.TableName())

	models := AllModels()
	assert.Len(t, models, 4)
}
