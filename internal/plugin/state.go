package plugin

import (
	"sync"

	"github.com/davniy/cpa-chatgpt-upstream/internal/config"
)

type pluginState struct {
	sync.RWMutex
	active    bool
	cfg       config.Settings
	configErr string
}

var state pluginState

func resetState() {
	state.Lock()
	state.active = false
	state.cfg = config.Settings{}
	state.configErr = ""
	state.Unlock()
}

func setInertState() {
	state.Lock()
	state.active = false
	state.cfg = config.Settings{}
	state.configErr = ""
	state.Unlock()
}

func setActiveState(cfg config.Settings) {
	state.Lock()
	state.active = true
	state.cfg = cfg
	state.configErr = ""
	state.Unlock()
}

func setActiveErrorState(message string) {
	state.Lock()
	state.active = true
	state.cfg = config.Settings{}
	state.configErr = message
	state.Unlock()
}

func snapshotState() (bool, config.Settings, string) {
	state.RLock()
	defer state.RUnlock()
	return state.active, state.cfg, state.configErr
}

func applyInstanceConfig(configYAML []byte) {
	enabled, cfg, err := config.Load(configYAML)
	if err != nil {
		setActiveErrorState(err.Error())
		return
	}
	if !enabled {
		setInertState()
		return
	}
	setActiveState(cfg)
}
