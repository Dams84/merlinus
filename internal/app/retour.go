package app

// Revenir a une sauvegarde de la boite, depuis l'IHM.
//
// Une sauvegarde est un arbre REELLEMENT en place sur la boite a un moment donne
// (backups/<horodatage>.json) : relu avant chaque publication, puis note apres
// son adoption. S'y ajoute l'arbre de la sauvegarde complete faite a l'ajout de
// la boite ("origine"). Elle ne porte ni audio, ni image.
//
// Y revenir ne touche PAS la boite : on fabrique l'arbre de travail qui l'y
// ramenera, et c'est la synchronisation ordinaire, avec son resume, qui l'envoie.
// Regles :
//   - histoire que la boite n'a plus : ajoutee si son audio est sur le PC
//     (bibliotheque, ou sauvegarde complete), sinon annoncee comme perdue ;
//   - histoire arrivee depuis : marquee a retirer, SAUF si son audio n'existe que
//     sur la boite. La retirer serait definitif : elle est gardee, et annoncee ;
//   - radios, favoris, images et "Mes histoires" : inchanges.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

const (
	// nbSauvegardes : etats gardes par boite.
	nbSauvegardes = 10
	// idOrigine : la sauvegarde complete faite a l'ajout de la boite.
	idOrigine = "origine"

	formatSauvegarde = "20060102-150405"
)

var reIDSauvegarde = regexp.MustCompile(`^\d{8}-\d{6}$`)

// ficAvantRetour : les editions en attente au moment de revenir a une sauvegarde
// (annulation). Solde a la synchronisation suivante.
func ficAvantRetour(mac string) string { return dirTravailBoite(mac) + "/avant-restauration.json" }

type avantRetour struct {
	Date    int64           `json:"date"`
	Travail json.RawMessage `json:"travail"` // null : aucune edition
}

// --- Enregistrement des etats de la boite ---

// contenuEditable : l'arbre sans ce que revenir en arriere ne change pas
// (categories systeme, radios).
func contenuEditable(arbre []*playlist.Node) []*playlist.Node {
	return slices.DeleteFunc(slices.Clone(arbre), func(n *playlist.Node) bool {
		return n == nil || n.Webradio != 0 || playlist.EstCategorieSysteme(n.Title)
	})
}

func memeContenu(a, b []*playlist.Node) bool {
	return string(signatureArbre(contenuEditable(a))) == string(signatureArbre(contenuEditable(b)))
}

// noterEtatBoite enregistre un arbre en place sur la boite, sauf s'il est
// identique a la derniere sauvegarde : repeter le meme etat ferait disparaitre
// les precedents.
func noterEtatBoite(mac string, arbre []*playlist.Node) error {
	ids := idsSauvegardes(mac)
	if len(ids) > 0 {
		if dernier, err := lireSauvegarde(mac, ids[len(ids)-1]); err == nil && memeContenu(dernier, arbre) {
			return nil
		}
	}
	d, err := json.Marshal(arbre)
	if err != nil {
		return err
	}
	quand := time.Now()
	for store.Has(dirBackups(mac) + "/" + quand.Format(formatSauvegarde) + ".json") {
		quand = quand.Add(time.Second)
	}
	if err := store.Save(dirBackups(mac)+"/"+quand.Format(formatSauvegarde)+".json", d); err != nil {
		return err
	}
	store.GarderRecentsDir(dirBackups(mac), nbSauvegardes)
	return nil
}

// idsSauvegardes : horodatages des etats enregistres, du plus ancien au plus recent.
func idsSauvegardes(mac string) []string {
	var ids []string
	for _, n := range store.ListerDir(dirBackups(mac)) {
		if id, ok := strings.CutSuffix(n, ".json"); ok && reIDSauvegarde.MatchString(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func lireSauvegarde(mac, id string) ([]*playlist.Node, error) {
	fic := dirSauvegarde(mac) + "/arbre.json"
	if id != idOrigine {
		if !reIDSauvegarde.MatchString(id) {
			return nil, errIHM("err_retour_absente")
		}
		fic = dirBackups(mac) + "/" + id + ".json"
	}
	return lireArbre(fic)
}

func lireArbre(fic string) ([]*playlist.Node, error) {
	d, err := store.Load(fic)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errIHM("err_retour_absente")
	}
	var arbre []*playlist.Node
	if err == nil {
		err = json.Unmarshal(d, &arbre)
	}
	if err != nil {
		return nil, errDetail("err_retour_illisible", err)
	}
	return arbre, nil
}

// --- Liste et apercu ---

// SauvegardeBoite : un etat auquel revenir.
type SauvegardeBoite struct {
	ID        string `json:"id"`
	Date      int64  `json:"date"` // Unix, 0 si inconnue
	Origine   bool   `json:"origine"`
	Actuelle  bool   `json:"actuelle"` // deja le contenu de la boite
	Histoires int    `json:"histoires"`
	Ajouts    int    `json:"ajouts"`   // histoires a remettre
	Retraits  int    `json:"retraits"` // histoires a retirer
}

// ListerSauvegardes renvoie les etats auxquels revenir, du plus recent au plus
// ancien. Un fichier illisible est ignore (journalise).
func (a *App) ListerSauvegardes(mac string) ([]SauvegardeBoite, error) {
	reel, err := lireArbre(ficArbre(mac))
	if err != nil {
		return nil, err
	}
	out := []SauvegardeBoite{}
	ajouter := func(id string, date int64) {
		arbre, err := lireSauvegarde(mac, id)
		if err != nil {
			log.Printf("sauvegardes %s : %s ignoree (%v)", mac, id, err)
			return
		}
		s := SauvegardeBoite{ID: id, Date: date, Origine: id == idOrigine, Actuelle: memeContenu(arbre, reel)}
		lister(contenuEditable(arbre), func(n, _ *playlist.Node) {
			if n.Children == nil {
				s.Histoires++
			}
		})
		p := preparerRetour(mac, arbre, reel)
		s.Ajouts, s.Retraits = p.ajouts, p.retraits
		out = append(out, s)
	}
	ids := idsSauvegardes(mac)
	slices.Reverse(ids)
	for _, id := range ids {
		var date int64
		if t, err := time.ParseInLocation(formatSauvegarde, id, time.Local); err == nil {
			date = t.Unix()
		}
		ajouter(id, date)
	}
	if e := a.EtatSauvegarde(mac); e.Disponible && store.Has(dirSauvegarde(mac)+"/arbre.json") {
		ajouter(idOrigine, e.Date)
	}
	return out, nil
}

// SansImage : dossier ou histoire a remettre dont aucune image n'est sur le PC.
type SansImage struct {
	UUID  string `json:"uuid"`
	Titre string `json:"titre"`
}

// ApercuRetour : ce que revenir a une sauvegarde changera.
type ApercuRetour struct {
	ResumeSync
	Perdues   []HistoireResume `json:"perdues"`   // dans la sauvegarde, mais leur audio n'est plus nulle part
	Gardees   []HistoireResume `json:"gardees"`   // arrivees depuis, audio sur la boite seulement : on n'y touche pas
	SansImage []SansImage      `json:"sansImage"` // image a generer par l'IHM
	Editions  bool             `json:"editions"`  // des modifications en attente seront mises de cote
}

// ApercevoirRetour decrit ce que RevenirSauvegarde preparerait. N'ecrit rien.
func (a *App) ApercevoirRetour(mac, id string) (ApercuRetour, error) {
	var ap ApercuRetour
	arbre, err := lireSauvegarde(mac, id)
	if err != nil {
		return ap, err
	}
	reel, err := lireArbre(ficArbre(mac))
	if err != nil {
		return ap, err
	}
	p := preparerRetour(mac, arbre, reel)
	d, err := json.Marshal(p.travail)
	if err != nil {
		return ap, errDetail("err_preparation_editions", err)
	}
	if ap.ResumeSync, err = resumer(mac, d); err != nil {
		return ap, err
	}
	// Audios encore dans la sauvegarde complete : pas encore en bibliotheque.
	ap.Ajouts, ap.OctetsAjout = []HistoireResume{}, 0
	sur := playlist.UUIDs(reel)
	var visiter func(ns []wNode, parent string)
	visiter = func(ns []wNode, parent string) {
		for _, w := range ns {
			if w.Child != nil {
				visiter(*w.Child, titreTravail(w))
			} else if w.New && !sur[w.UUID] {
				o := tailleAudioPC(mac, w.UUID)
				ap.Ajouts = append(ap.Ajouts, HistoireResume{Titre: titreTravail(w), Parent: parent, Octets: o})
				ap.OctetsAjout += o
			}
		}
	}
	visiter(p.travail, "")
	ap.Perdues, ap.Gardees, ap.SansImage = p.perdues, p.gardees, p.sansImage
	ap.Editions = a.EditionsEnAttente(mac) && store.Has(ficTravail(mac))
	return ap, nil
}

// --- Preparation (sans ecriture) ---

type retour struct {
	travail          []wNode
	perdues, gardees []HistoireResume
	sansImage        []SansImage
	aCopier          []string // uuid dont des medias ne sont que dans la sauvegarde complete
	ajouts, retraits int
}

// fichierOrigine : media d'un uuid dans la sauvegarde complete, "" si absent.
func fichierOrigine(mac, uuid string, exts ...string) string {
	for _, ext := range exts {
		if f := dirSauvegarde(mac) + "/" + uuid + "." + ext; store.Has(f) {
			return f
		}
	}
	return ""
}

func audioSurPC(mac, uuid string) bool {
	return library.ExtensionAudio(uuid) != "" || fichierOrigine(mac, uuid, "mp3", "aac") != ""
}

func tailleAudioPC(mac, uuid string) int64 {
	if library.ExtensionAudio(uuid) != "" {
		return tailleMediaLib(uuid)
	}
	var n int64
	for _, f := range []string{fichierOrigine(mac, uuid, "mp3", "aac"), fichierOrigine(mac, uuid, "jpg")} {
		if s, err := store.Size(f); f != "" && err == nil {
			n += s
		}
	}
	return n
}

// preparerRetour fabrique l'arbre de travail menant de reel (la boite) a cible.
func preparerRetour(mac string, cible, reel []*playlist.Node) retour {
	r := retour{perdues: []HistoireResume{}, gardees: []HistoireResume{}, sansImage: []SansImage{}}
	surBoite := map[string]*playlist.Node{}
	playlist.Parcourir(reel, func(n, _ *playlist.Node) { surBoite[n.UUID] = n })
	vus := map[string]bool{} // une histoire rangee deux fois ne compte qu'une fois

	// neuf : noeud que la boite n'a plus. Son image est la derniere vue sur la
	// boite, sinon celle de la bibliotheque, sinon celle de la sauvegarde complete.
	neuf := func(w *wNode) {
		w.New = true
		enBib := store.Has(library.CheminIllustration(w.UUID))
		switch {
		case store.Has(cheminAffichage(mac, w.UUID)):
			w.Img = sourcesBoite(mac).image(w.UUID)
		case !enBib && fichierOrigine(mac, w.UUID, "jpg") == "":
			r.sansImage = append(r.sansImage, SansImage{UUID: w.UUID, Titre: w.Title})
		}
		if !enBib || (w.Child == nil && library.ExtensionAudio(w.UUID) == "") {
			r.aCopier = append(r.aCopier, w.UUID)
		}
	}
	var convertir func(ns []*playlist.Node, parent string) []wNode
	convertir = func(ns []*playlist.Node, parent string) []wNode {
		out := []wNode{}
		for _, n := range ns {
			if n == nil || n.Webradio != 0 {
				continue
			}
			w := wNode{UUID: n.UUID, Title: n.Title, AddTime: n.AddTimeUnix, LimitTime: n.LimitTime, Favorite: n.Favorite}
			b := surBoite[n.UUID]
			if b != nil {
				// Titre de la boite, et l'ancien comme un renommage : l'IHM montre ainsi
				// le changement. Les sauvegardes portent le titre raccourci pour la boite.
				if w.Title = b.Title; playlist.TitreBoite(b.Title) != playlist.TitreBoite(n.Title) {
					titre := n.Title
					w.Titre = &titre
				}
			}
			if n.Children != nil {
				enfants := convertir(n.Children, n.Title)
				if b == nil && len(enfants) == 0 && len(n.Children) > 0 {
					continue // plus rien a y mettre
				}
				w.Child = &enfants
			} else if b == nil {
				if !audioSurPC(mac, n.UUID) {
					if !vus[n.UUID] {
						r.perdues = append(r.perdues, HistoireResume{Titre: n.Title, Parent: parent})
					}
					vus[n.UUID] = true
					continue
				}
				if !vus[n.UUID] {
					r.ajouts++
				}
			}
			if b == nil && !vus[n.UUID] {
				neuf(&w)
			} else if b == nil {
				w.New = true
			}
			vus[n.UUID] = true
			out = append(out, w)
		}
		return out
	}
	base := convertir(contenuEditable(cible), "")

	// Ce que la boite a de plus, a sa place (meme insertion que la fusion).
	dansCible := map[string]bool{}
	var indexer func(ns []wNode)
	indexer = func(ns []wNode) {
		for _, w := range ns {
			dansCible[w.UUID] = true
			if w.Child != nil {
				indexer(*w.Child)
			}
		}
	}
	indexer(base)
	f := fusion{nouveautes: map[string]bool{}}
	arbre := f.inserer(base, reel)
	tailles := taillesParUUID(mac)
	traitees := map[string]bool{}

	var marquer func(ns []wNode, parent string, parentEnTrop bool) []wNode
	marquer = func(ns []wNode, parent string, parentEnTrop bool) []wNode {
		out := []wNode{}
		for _, w := range ns {
			enTrop := !dansCible[w.UUID]
			switch {
			case w.Webradio != 0: // radios : laissees telles quelles
			case w.Child != nil:
				enfants := marquer(*w.Child, w.Title, enTrop)
				if enTrop && !slices.ContainsFunc(enfants, func(e wNode) bool { return !e.Rem }) {
					w.Rem = true // le retrait du dossier emporte son contenu
					for i := range enfants {
						enfants[i].Rem = false
					}
				}
				w.Child = &enfants
			case !enTrop && parentEnTrop:
				continue // la sauvegarde la range ailleurs
			case enTrop:
				w.Rem = audioSurPC(mac, w.UUID)
				if !traitees[w.UUID] {
					traitees[w.UUID] = true
					if w.Rem {
						r.retraits++
					} else {
						r.gardees = append(r.gardees, HistoireResume{Titre: w.Title, Parent: parent, Octets: tailles[w.UUID]})
					}
				}
			}
			out = append(out, w)
		}
		return out
	}
	r.travail = marquer(arbre, "", false)
	return r
}

// --- Ecriture (sur le PC seulement) ---

// RevenirSauvegarde remplace les editions en attente par celles qui rameneront la
// boite a la sauvegarde id. La boite n'est pas touchee : il reste a synchroniser.
// images : illustration (data URL) des noeuds de ApercuRetour.SansImage.
func (a *App) RevenirSauvegarde(mac, id string, images map[string]string) error {
	if a.ecriture.Load() {
		return errIHM("err_occupee")
	}
	arbre, err := lireSauvegarde(mac, id)
	if err != nil {
		return err
	}
	reel, err := lireArbre(ficArbre(mac))
	if err != nil {
		return err
	}
	p := preparerRetour(mac, arbre, reel)
	var illustrer func(ns []wNode)
	illustrer = func(ns []wNode) {
		for i := range ns {
			if img := images[ns[i].UUID]; img != "" && ns[i].New && ns[i].Img == "" {
				ns[i].Img = img
			}
			if ns[i].Child != nil {
				illustrer(*ns[i].Child)
			}
		}
	}
	illustrer(p.travail)
	d, err := json.Marshal(p.travail)
	if err != nil {
		return errDetail("err_preparation_editions", err)
	}
	// Filets d'abord : l'etat connu de la boite, puis les editions en attente.
	if err := noterEtatBoite(mac, reel); err != nil {
		return errDetail("err_retour_ecriture", err)
	}
	if err := mettreEditionsDeCote(mac); err != nil {
		return err
	}
	for _, u := range p.aCopier {
		if err := copierDepuisOrigine(mac, u); err != nil {
			return errDetail("err_retour_ecriture", err)
		}
	}
	if err := a.EnregistrerArbreTravail(mac, string(d)); err != nil {
		return errDetail("err_retour_ecriture", err)
	}
	log.Printf("sauvegarde %s : retour a %s prepare (%d a remettre, %d a retirer, %d perdue(s), %d gardee(s))",
		mac, id, p.ajouts, p.retraits, len(p.perdues), len(p.gardees))
	return nil
}

// mettreEditionsDeCote note les editions en attente pour l'annulation. Deux
// retours de suite sans synchroniser : on garde celles d'avant le premier.
func mettreEditionsDeCote(mac string) error {
	if store.Has(ficTravail(mac)) {
		if d, err := lireJSONValide(ficAvantRetour(mac)); err == nil && d != nil {
			return nil
		}
	}
	travail, err := lireTravail(mac)
	if err != nil {
		return err
	}
	d, err := json.Marshal(avantRetour{Date: time.Now().Unix(), Travail: travail})
	if err == nil {
		err = store.Save(ficAvantRetour(mac), d)
	}
	if err != nil {
		return errDetail("err_retour_ecriture", err)
	}
	return nil
}

// copierDepuisOrigine met en bibliotheque les medias d'un uuid qui ne sont que
// dans la sauvegarde complete : la synchronisation ne lit que la bibliotheque.
func copierDepuisOrigine(mac, uuid string) error {
	copier := func(de, vers string) error {
		d, err := store.Load(de)
		if err != nil {
			return err
		}
		return store.Save(vers, d)
	}
	if library.ExtensionAudio(uuid) == "" {
		for _, ext := range []string{"mp3", "aac"} {
			if f := fichierOrigine(mac, uuid, ext); f != "" {
				if err := copier(f, library.CheminAudio(uuid, ext)); err != nil {
					return fmt.Errorf("audio de %s : %w", uuid, err)
				}
				break
			}
		}
	}
	if f := fichierOrigine(mac, uuid, "jpg"); f != "" && !store.Has(library.CheminIllustration(uuid)) {
		if err := copier(f, library.CheminIllustration(uuid)); err != nil {
			return fmt.Errorf("illustration de %s : %w", uuid, err)
		}
	}
	return nil
}

// RetourEnAttente : un retour a une sauvegarde est prepare, pas synchronise.
func (a *App) RetourEnAttente(mac string) bool {
	return store.Has(ficAvantRetour(mac)) && store.Has(ficTravail(mac))
}

// AnnulerRetour remet les editions en attente avant RevenirSauvegarde.
func (a *App) AnnulerRetour(mac string) error {
	if a.ecriture.Load() {
		return errIHM("err_occupee")
	}
	d, err := lireJSONValide(ficAvantRetour(mac))
	if err != nil {
		return errDetail("err_retour_illisible", err)
	}
	if d == nil {
		return errIHM("err_retour_absente")
	}
	var av avantRetour
	if err := json.Unmarshal(d, &av); err != nil {
		return errDetail("err_retour_illisible", err)
	}
	if len(av.Travail) == 0 || string(av.Travail) == "null" {
		err = supprimerTravail(mac)
	} else {
		err = a.EnregistrerArbreTravail(mac, string(av.Travail))
	}
	if err == nil {
		err = store.Remove(ficAvantRetour(mac))
	}
	if err != nil {
		return errDetail("err_retour_ecriture", err)
	}
	log.Printf("sauvegarde %s : retour annule", mac)
	return nil
}
