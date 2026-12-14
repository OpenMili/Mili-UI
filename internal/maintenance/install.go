package maintenance

import "errors"

var ErrUnmanaged = errors.New("this panel is not a managed Linux installation")

const markerFile = "mili-install.json"

type Installation struct {
	Binary  string `json:"binary"`
	Config  string `json:"config"`
	DataDir string `json:"dataDir"`
	Service string `json:"service"`
}
