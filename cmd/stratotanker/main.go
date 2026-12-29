// Command stratotanker is StratoTanker v2: the window in kiriGO over what is
// installed on this computer and Flathub. For now only the Flatpak
// operations run for real; the others show their commands.
package main

import (
	"log"

	"github.com/egoist/mygo"

	"github.com/Kasull-454/libchiyuki/kde"

	"github.com/Kasull-454/stratotanker-v2/internal/catalog"
	"github.com/Kasull-454/stratotanker-v2/internal/service"
	"github.com/Kasull-454/stratotanker-v2/internal/settings"
	"github.com/Kasull-454/stratotanker-v2/internal/ui"
)

func main() {
	svc := service.New(service.Real(&catalog.Flathub{}), &settings.Store{})
	app := ui.New(svc, &catalog.Images{})
	// the app's group in chiyukiappsrc ([App][stratotanker]) chooses from
	// the first window: born opaque or see-through as it says
	kde.SetAppID(ui.AppID)
	mygo.App.WhenReady(func() { app.NewWindow() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
