package app

import (
	"context"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Fermeture de la fenetre pendant une ecriture sur la boite (synchronisation,
// restauration, Wi-Fi, horaires) : elle est retenue et l'IHM demande
// confirmation, dans la langue de l'utilisateur.

// evtFermeture : l'utilisateur a voulu fermer pendant une ecriture.
const evtFermeture = "app:fermeture"

// avantFermeture (OnBeforeClose) : vrai = ne pas fermer.
func (a *App) avantFermeture(context.Context) bool {
	if !a.ecriture.Load() || a.quitterQuandMeme.Load() {
		return false
	}
	a.emit(evtFermeture)
	return true
}

// Quitter ferme l'application meme si une ecriture est en cours (confirme).
func (a *App) Quitter() {
	a.quitterQuandMeme.Store(true)
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// secondeInstance ramene la fenetre existante au premier plan : deux Merlinus
// ouverts ecriraient les memes fichiers, chacun effacant le travail de l'autre.
func (a *App) secondeInstance() {
	if a.ctx != nil {
		wailsruntime.WindowUnminimise(a.ctx)
		wailsruntime.Show(a.ctx)
	}
}
