//go:build android && cgo

package main

import (
	"encoding/json"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/log"

	"github.com/flint-proxy/libmihomo-android/configgen"
	"github.com/flint-proxy/libmihomo-android/configload"
)

func handleValidateConfig(path string) string {
	buf, err := readFile(path)
	if err != nil {
		return err.Error()
	}
	if _, err := config.UnmarshalRawConfig(buf); err != nil {
		return err.Error()
	}
	return ""
}

func handleGetConfig(path string) (*config.RawConfig, error) {
	return configload.ReadRaw(path)
}

// handleGetConfigSummary answers for consumers that only need the mode,
// DNS and tun switches and the names of proxies, groups and providers;
// getConfig sends every proxy with its settings.
func handleGetConfigSummary(path string) (configload.Summary, error) {
	raw, err := configload.ReadRaw(path)
	if err != nil {
		return configload.Summary{}, err
	}
	return configload.Summarize(raw), nil
}

func handleUpdateConfig(bytes []byte) string {
	if !isInit.Load() {
		return "not initialized"
	}
	if currentConfig == nil {
		return "config not loaded"
	}
	var params = &UpdateParams{}
	if err := json.Unmarshal(bytes, params); err != nil {
		return err.Error()
	}
	if err := updateConfig(params); err != nil {
		return err.Error()
	}
	return ""
}

// handleFenceConfig settles an apply whose answer the front end lost: it
// fences at the generation it sends next, and the answer says whether the
// lost one runs. Under runLock the fence waits for an apply that runs.
func handleFenceConfig(data any) (configgen.FenceReply, error) {
	gen, err := configgen.ParseFence(data)
	if err != nil {
		return configgen.FenceReply{}, err
	}
	runLock.Lock()
	defer runLock.Unlock()
	applied, err := configGen.Fence(gen)
	if err != nil {
		return configgen.FenceReply{}, err
	}
	return configgen.FenceReply{Applied: applied}, nil
}

// staleSetup refuses a quickSetup whose config is already stale before it
// initializes anything. applyConfig decides; this only spares the work.
func staleSetup(setupParams string) string {
	var params SetupParams
	if err := UnmarshalJson([]byte(setupParams), &params); err != nil {
		return "" // handleSetupConfig reports it
	}
	if err := configGen.Check(params.Generation); err != nil {
		return err.Error()
	}
	return ""
}

// handleSetupConfig applies config.yaml. With start the core runs once it
// took the config, as after startListener; refused, it is as it was.
func handleSetupConfig(bytes []byte, start bool) string {
	if !isInit.Load() {
		return "not initialized"
	}
	var params = defaultSetupParams()
	if err := UnmarshalJson(bytes, params); err != nil {
		log.Errorln("setupConfig: unmarshal error: %v", err)
		return err.Error()
	}
	if err := applyConfig(params, start); err != nil {
		return err.Error()
	}
	return ""
}
