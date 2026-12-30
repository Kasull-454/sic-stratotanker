package catalog

import (
	"encoding/json"
	"testing"
)

func TestPickSize(t *testing.T) {
	list := json.RawMessage(`[{"width":"1412","height":"879","scale":"1x","src":"orig.png"},
		{"width":"752","height":"468","scale":"1x","src":"752.png"},{"width":"1248","height":"777","scale":"2x","src":"hidpi.png"}]`)
	if got := pickSize(list); got != "orig.png" {
		t.Errorf("list: %q", got)
	}
	old := json.RawMessage(`{"624x351":"624.png","1248x702":"1248.png"}`)
	if got := pickSize(old); got != "1248.png" {
		t.Errorf("map: %q", got)
	}
}
