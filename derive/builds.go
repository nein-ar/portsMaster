package derive

import (
	"encoding/json"
	"time"

	"github.com/nein-ar/portsMaster/core/model"
)

// status is one entry of ci_status.json, times and durations in seconds
type status struct {
	Status            string `json:"status"`
	BuildLog          string `json:"build_log"`
	BuildDuration     int64  `json:"build_duration"`
	BuildStarted      int64  `json:"build_started"`
	Size              int64  `json:"size"`
	BuilderInfo       string `json:"builder_info"`
	InstalledSize     int64  `json:"installed_size"`
	DepsSize          int64  `json:"deps_size"`
	DepsInstalledSize int64  `json:"deps_installed_size"`
}

func builds(data []byte) (map[string][]*model.Build, error) {
	var all map[string]*status
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	out := make(map[string][]*model.Build, len(all))
	for key, s := range all {
		if s == nil {
			continue
		}
		b := &model.Build{
			Status: model.Status(s.Status), Log: s.BuildLog, Builder: s.BuilderInfo,
			Duration: time.Duration(s.BuildDuration) * time.Second,
			Size:     s.Size, InstalledSize: s.InstalledSize,
			DepsSize: s.DepsSize, DepsInstalledSize: s.DepsInstalledSize,
		}
		if s.BuildStarted > 0 {
			b.Started = time.Unix(s.BuildStarted, 0)
		}
		out[key] = []*model.Build{b}
	}
	return out, nil
}
