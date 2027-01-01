package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const ficPerso = "travail/perso.json"

// ficPersoSecours : copie identique du registre, relue si celui-ci est illisible.
const ficPersoSecours = "travail/perso-secours.json"

// HistoirePerso : une histoire importee par l'utilisateur, independante de toute
// boite (perso.json n'est pas indexe par MAC). L'audio et l'illustration vivent
// dans la bibliotheque partagee : media-<uuid>.<ext> et media-<uuid>.jpg.
type HistoirePerso struct {
	UUID   string `json:"uuid"`
	Titre  string `json:"titre"`
	Ext    string `json:"ext"`           // "mp3" ou "aac"
	Taille int64  `json:"taille"`        // octets du media stocke
	Cover  bool   `json:"cover"`         // illustration presente
	Ajout  int64  `json:"ajout"`         // horodatage unix
	Duree  int    `json:"duree"`         // secondes, 0 si inconnue (calcule, non persiste)
	Img    string `json:"img,omitempty"` // data URL de l'illustration (calcule, non persiste)
	// Referencee : l'histoire est presente dans l'arbre de travail d'une boite
	// (calcule, non persiste). Quand vrai, la suppression est interdite.
	Referencee bool `json:"referencee"`
	// Dossier : id du dossier de rangement, vide = a ranger (calcule depuis
	// persodossiers.go, non persiste ici).
	Dossier string `json:"dossier,omitempty"`
}

// persoReferencees collecte les uuids d'histoires presentes dans un arbre de
// travail de boite (travail-<mac>.json), pour interdire leur suppression.
func (a *App) persoReferencees() map[string]bool {
	ref := map[string]bool{}
	for _, mac := range store.SousDossiers("travail/boites") {
		data, err := lireTravail(mac)
		if err != nil {
			continue
		}
		var arbre []wNode
		if json.Unmarshal(data, &arbre) != nil {
			continue
		}
		for _, w := range arbre {
			feuillesSous(w, ref)
		}
	}
	return ref
}

// lirePerso lit le registre des histoires. Absent = vide. Illisible = copie de
// secours ; sans copie valide, ERREUR : le prendre pour vide le ferait ecraser
// au prochain import, puis le menage du demarrage effacerait tous les audios.
func (a *App) lirePerso() ([]HistoirePerso, error) {
	l, present, err := decoderPerso(ficPerso)
	if err == nil && present {
		return l, nil
	}
	secours, ok, errSecours := decoderPerso(ficPersoSecours)
	if errSecours == nil && ok {
		log.Printf("histoires perso : registre absent ou illisible (%v), copie de secours utilisee", err)
		return secours, nil
	}
	if err != nil {
		log.Printf("histoires perso : registre illisible, rien n'est modifie (%v)", err)
		return nil, errDetail("err_perso_illisible", err)
	}
	return nil, nil
}

// decoderPerso : contenu d'un registre ; present = false si le fichier manque.
func decoderPerso(fic string) (l []HistoirePerso, present bool, err error) {
	d, err := store.Load(fic)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	if err := json.Unmarshal(d, &l); err != nil {
		return nil, true, err
	}
	return l, true, nil
}

// ecrirePerso enregistre le registre, puis sa copie de secours (identique).
func (a *App) ecrirePerso(l []HistoirePerso) error {
	d, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := store.Save(ficPerso, d); err != nil {
		return err
	}
	if err := store.Save(ficPersoSecours, d); err != nil {
		log.Printf("histoires perso : copie de secours non ecrite (%v)", err)
	}
	return nil
}

// assurerSecoursPerso cree la copie de secours des installations existantes.
func (a *App) assurerSecoursPerso() {
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	if store.Has(ficPersoSecours) {
		return
	}
	if l, present, err := decoderPerso(ficPerso); present && err == nil {
		_ = a.ecrirePerso(l)
	}
}

// imgDataURL renvoie l'illustration d'un uuid en data URL, ou "" si absente.
func imgDataURL(uuid string) string {
	jpg := library.IllustrationJPEG(uuid)
	if len(jpg) == 0 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg)
}

// ListerHistoiresPerso renvoie les histoires importees, illustration incluse.
func (a *App) ListerHistoiresPerso() ([]HistoirePerso, error) {
	l, err := a.lirePerso()
	if err != nil {
		return nil, err
	}
	ref := a.persoReferencees()
	a.muPerso.Lock()
	dos, err := lireDossiers()
	a.muPerso.Unlock()
	if err != nil { // signale par ListerDossiersPerso ; les histoires restent visibles
		dos = &registreDossiers{}
	}
	for i := range l {
		l[i].Dossier = dos.Rangement[l[i].UUID]
		l[i].Img = imgDataURL(l[i].UUID)
		l[i].Duree = library.DureeAudio(l[i].UUID)
		l[i].Referencee = ref[l[i].UUID]
	}
	if l == nil {
		l = []HistoirePerso{}
	}
	return l, nil
}

// ImporterHistoirePerso ouvre un selecteur de fichiers natif (selection
// MULTIPLE), puis importe les fichiers choisis (cf. importerFichiers). Liste
// vide si annulation. titre : celui de la fenetre, dans la langue de l'IHM ;
// dossier : ou ranger les nouvelles histoires, vide = a ranger.
func (a *App) ImporterHistoirePerso(titre, dossier string) (ResultatImport, error) {
	depart := dossierDepart(ficImport)
	finSurveillance := surveillerOuvertureDialogue("import")
	chemins, err := wailsruntime.OpenMultipleFilesDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            titre,
		DefaultDirectory: depart,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "Audio (mp3, m4a, aac, flac)", Pattern: "*.mp3;*.m4a;*.aac;*.mp4;*.flac"},
		},
	})
	finSurveillance()
	if err != nil {
		log.Printf("import : selecteur de fichiers en echec : %v", err)
		return ResultatImport{}, err
	}
	if len(chemins) > 0 {
		memoriserDossier(ficImport, filepath.Dir(chemins[0]))
	}
	return a.importerFichiers(chemins, dossier)
}

// ImporterFichiersDeposes importe les fichiers laches sur la zone "Mes
// histoires" (chemins absolus resolus par Wails). Ce qui n'est pas un audio
// pris en charge est signale comme echec. dossier : cf. ImporterHistoirePerso.
func (a *App) ImporterFichiersDeposes(chemins []string, dossier string) (ResultatImport, error) {
	return a.importerFichiers(chemins, dossier)
}

// ResultatImport : issue d'un import de plusieurs fichiers.
type ResultatImport struct {
	Importes int           `json:"importes"`
	UUIDs    []string      `json:"uuids"` // histoires importees
	Echecs   []EchecImport `json:"echecs"`
	Arrete   bool          `json:"arrete"` // arrete par l'utilisateur avant la fin
}

// EchecImport : fichier non importe et sa raison (eventuellement "ihm:{...}").
type EchecImport struct {
	Nom    string `json:"nom"`
	Erreur string `json:"erreur"`
}

// evtImport : avancement de l'import, emis avant chaque fichier, puis a chaque
// pour cent pendant la conversion d'un FLAC (champ pct).
const evtImport = "perso:progres"

// ArreterImport demande l'arret de l'import en cours : tout de suite pendant une
// conversion, sinon apres le fichier en cours. Les histoires deja importees
// restent. Remis a zero au debut de chaque import.
func (a *App) ArreterImport() { a.arretImport.Store(true) }

// importerFichiers importe les fichiers un par un ; un echec n'arrete pas les
// suivants. Chacun est range des son import : l'IHM l'affiche a sa place sans
// attendre la fin du lot.
func (a *App) importerFichiers(chemins []string, dossier string) (ResultatImport, error) {
	a.muImport.Lock()
	defer a.muImport.Unlock()
	a.arretImport.Store(false)
	r := ResultatImport{UUIDs: []string{}, Echecs: []EchecImport{}}
	// Registre illisible : refuser avant de copier quoi que ce soit.
	if _, err := a.lirePerso(); err != nil {
		return r, err
	}
	for i, c := range chemins {
		if a.arretImport.Load() {
			r.Arrete = true
			break
		}
		nom := filepath.Base(c)
		emettre := func(champs map[string]any) {
			if a.ctx != nil {
				champs["rang"], champs["total"], champs["nom"] = i+1, len(chemins), nom
				wailsruntime.EventsEmit(a.ctx, evtImport, champs)
			}
		}
		emettre(map[string]any{})
		dernier := -1
		u, err := a.importerChemin(c, func(pct int) bool {
			if pct != dernier {
				dernier = pct
				emettre(map[string]any{"pct": pct})
			}
			return !a.arretImport.Load()
		})
		if errors.Is(err, library.ErrArret) {
			r.Arrete = true
			break
		}
		if err != nil {
			log.Printf("import : %s : %v", nom, err)
			r.Echecs = append(r.Echecs, EchecImport{Nom: nom, Erreur: err.Error()})
			continue
		}
		r.Importes++
		r.UUIDs = append(r.UUIDs, u)
		if err := a.rangerNouvelle(u, dossier); err != nil {
			log.Printf("import : %s importe mais non range : %v", nom, err)
			r.Echecs = append(r.Echecs, EchecImport{Nom: nom, Erreur: err.Error()})
		}
	}
	return r, nil
}

// importerChemin importe un fichier audio local (chemin absolu) dans la
// bibliotheque et le registre perso. Dedup par uuid (meme contenu) : met a jour
// l'entree existante en conservant sa date. Un fichier qui ferait paniquer un
// decodeur est refuse, sans arreter l'application. suivi : avancement et arret de
// la conversion d'un FLAC. Renvoie l'uuid de l'histoire.
func (a *App) importerChemin(chemin string, suivi library.SuiviConversion) (uuid string, err error) {
	defer func() {
		if e := recover(); e != nil {
			log.Printf("import : panique sur %s : %v\n%s", filepath.Base(chemin), e, debug.Stack())
			err = errDetail("err_perso_fichier", fmt.Errorf("%v", e))
		}
	}()
	if !extAudioPerso(chemin) {
		return "", errIHM("err_perso_format")
	}
	st, err := os.Stat(chemin)
	if err != nil {
		return "", err
	}
	flac := strings.EqualFold(filepath.Ext(chemin), ".flac")
	plafond := int64(tailleMaxImport)
	if flac {
		plafond = tailleMaxFLAC
	}
	if st.Size() > plafond {
		return "", errIHM("err_perso_trop_gros", "tailleOctets", st.Size(), "maxOctets", plafond)
	}
	var imp library.ImportPerso
	if flac {
		imp, err = library.ImporterFLAC(chemin, tailleMaxImport, suivi)
		switch {
		case errors.Is(err, library.ErrTropLong):
			err = errIHM("err_perso_trop_long")
		case err != nil && !errors.Is(err, library.ErrArret):
			err = errDetail("err_perso_fichier", err)
		}
	} else {
		imp, err = library.ImporterAudioLocal(chemin)
	}
	if err != nil {
		return "", err
	}
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	l, err := a.lirePerso()
	if err != nil {
		return "", err
	}
	h := HistoirePerso{UUID: imp.UUID, Titre: imp.Titre, Ext: imp.Ext, Taille: imp.Taille, Cover: imp.CoverPresente, Ajout: time.Now().Unix()}
	for i := range l {
		if l[i].UUID == imp.UUID {
			h.Ajout = l[i].Ajout
			l[i] = h
			return h.UUID, a.ecrirePerso(l)
		}
	}
	return h.UUID, a.ecrirePerso(append(l, h))
}

// tailleMaxImport : meme plafond que les audios telecharges (library). Le
// fichier est lu en entier en memoire.
const tailleMaxImport = 200 << 20

// tailleMaxFLAC : un FLAC est converti au fil de l'eau, jamais lu en entier en
// memoire ; c'est le MP3 produit qui doit tenir sous tailleMaxImport.
const tailleMaxFLAC = 4 << 30

// extAudioPerso indique si le chemin a une extension audio supportee.
func extAudioPerso(chemin string) bool {
	switch strings.ToLower(filepath.Ext(chemin)) {
	case ".mp3", ".m4a", ".aac", ".mp4", ".flac":
		return true
	}
	return false
}

// RenommerHistoirePerso change le titre d'une histoire perso. Titre vide ignore.
func (a *App) RenommerHistoirePerso(uuid, titre string) error {
	titre = strings.TrimSpace(titre)
	if uuidMediaValide(uuid) != nil || titre == "" {
		return nil
	}
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	l, err := a.lirePerso()
	if err != nil {
		return err
	}
	for i := range l {
		if l[i].UUID == uuid {
			l[i].Titre = titre
			return a.ecrirePerso(l)
		}
	}
	return nil
}

// SupprimerHistoirePerso retire une histoire du registre et de la bibliotheque.
func (a *App) SupprimerHistoirePerso(uuid string) error {
	if err := uuidMediaValide(uuid); err != nil {
		return err
	}
	// Garde-fou : une histoire encore dans l'arbre d'une boite ne peut pas etre
	// supprimee (sinon media manquant a la publication). L'IHM grise deja le
	// bouton ; ceci couvre les autres appels.
	if a.persoReferencees()[uuid] {
		return errIHM("err_perso_referencee")
	}
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	l, err := a.lirePerso()
	if err != nil {
		return err
	}
	// Medias d'abord : si un fichier resiste (verrou Windows durable), l'histoire
	// reste au registre et l'utilisateur peut reessayer, sans fichier fantome.
	if err := library.SupprimerMedia(uuid); err != nil {
		return errDetail("err_perso_suppression", err)
	}
	out := make([]HistoirePerso, 0, len(l))
	for _, h := range l {
		if h.UUID != uuid {
			out = append(out, h)
		}
	}
	if err := a.ecrirePerso(out); err != nil {
		return err
	}
	if err := modifierDossiersVerrouille(func(r *registreDossiers) error { delete(r.Rangement, uuid); return nil }); err != nil {
		log.Printf("dossiers perso : rangement de %s non retire (%v)", uuid, err)
	}
	return nil
}

// DefinirIllustrationPerso remplace l'illustration d'une histoire par l'image
// fournie en data URL (issue du picker ou d'un import).
func (a *App) DefinirIllustrationPerso(uuid, dataURL string) error {
	if err := uuidMediaValide(uuid); err != nil {
		return err
	}
	raw, err := library.DecoderDataURL(dataURL)
	if err != nil {
		return err
	}
	if err := library.DefinirIllustration(uuid, raw); err != nil {
		return err
	}
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	l, err := a.lirePerso()
	if err != nil {
		return err
	}
	for i := range l {
		if l[i].UUID == uuid {
			l[i].Cover = true
			return a.ecrirePerso(l)
		}
	}
	return nil
}
