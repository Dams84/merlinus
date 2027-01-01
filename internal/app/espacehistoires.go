package app

import (
	"encoding/json"

	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// HistoireSurBoite : place prise par une histoire presente sur la boite.
type HistoireSurBoite struct {
	UUID   string `json:"uuid"`
	Octets int64  `json:"octets"` // audio et image ; 0 si l'inventaire ne la connait pas
	SurPC  bool   `json:"surPC"`  // son audio est aussi sur ce PC : elle pourra etre remise
}

// HistoiresSurBoite liste les histoires de la boite mac (arbre et inventaire en
// cache, sans reseau), pour choisir lesquelles retirer. Les categories systeme
// et les stations radio n'y sont pas : elles ne prennent pas de place.
func (a *App) HistoiresSurBoite(mac string) ([]HistoireSurBoite, error) {
	brut, err := store.Load(ficArbre(mac))
	if err != nil {
		return nil, errDetail("err_espace_histoires", err)
	}
	var arbre []*playlist.Node
	if err := json.Unmarshal(brut, &arbre); err != nil {
		return nil, errDetail("err_espace_histoires", err)
	}
	tailles := taillesParUUID(mac)
	histoires := playlist.Histoires(arbre)
	out := []HistoireSurBoite{}
	lister(arbre, func(n, _ *playlist.Node) {
		if histoires[n.UUID] {
			out = append(out, HistoireSurBoite{UUID: n.UUID, Octets: tailles[n.UUID], SurPC: audioSurPC(mac, n.UUID)})
		}
	})
	return out, nil
}
