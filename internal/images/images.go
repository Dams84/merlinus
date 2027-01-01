// Package images cherche une illustration pour une histoire d'apres son titre,
// dans les catalogues publics de Deezer (albums et livres audio) et d'iTunes
// (livres, albums, livres audio). Aucune authentification. Seuls des mots de
// recherche partent sur le reseau, jamais le fichier audio.
package images

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/louis49/merlinus/internal/httpx"
)

// Candidat : une image proposee.
type Candidat struct {
	Titre  string `json:"titre"`
	Detail string `json:"detail"` // artiste ou auteur
	Image  string `json:"image"`  // URL distante
	Source string `json:"source"` // "Deezer" ou "iTunes"
	// Sur : tous les mots importants du titre cherche sont la.
	// L'IHM ne preselectionne que ces images.
	Sur bool `json:"sur"`

	note, surplus int
	heros         bool   // contient le premier mot important du titre
	couverture    string // titre de ce que l'image illustre (album, livre)
	dediee        bool   // l'image illustre cette histoire, pas une compilation
}

// maxCandidats : au-dela, le choix devient plus long que la recherche.
const maxCandidats = 12

type Client struct {
	HTTP           *http.Client
	Deezer, ITunes string // racines des API (remplacees dans les tests)
	debitDeezer    debit
	debitITunes    debit
	pauseITunes    time.Duration // attente quand iTunes refuse, avant un seul reessai
}

func New() *Client {
	return &Client{
		HTTP:   &http.Client{Timeout: 20 * time.Second},
		Deezer: "https://api.deezer.com", ITunes: "https://itunes.apple.com",
		// Limites publiees : 50 requetes par 5 s (Deezer), environ 20 par minute
		// (iTunes). On reste un peu en dessous.
		debitDeezer: debit{max: 40, periode: 5 * time.Second},
		debitITunes: debit{max: 15, periode: time.Minute},
		pauseITunes: 15 * time.Second,
	}
}

// debit limite le nombre d'appels par periode glissante. Il laisse passer les
// premiers sans attente : une recherche isolee est immediate.
type debit struct {
	mu      sync.Mutex
	max     int
	periode time.Duration
	passes  []time.Time
}

func (d *debit) attendre() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.max <= 0 {
		return
	}
	if len(d.passes) >= d.max {
		time.Sleep(time.Until(d.passes[0].Add(d.periode)))
		d.passes = d.passes[1:]
	}
	d.passes = append(d.passes, time.Now())
}

// Chercher renvoie les images proposees pour un titre, les meilleures d'abord.
// repli : autre recherche (ex. album du fichier), faite si le titre ne donne
// rien de sur. complet = false (recherche en lot) : s'arrete a la premiere
// source qui donne un resultat sur, et menage iTunes, tres limite en debit.
// Une source en panne n'empeche pas l'autre : incomplet le signale. Erreur si
// toutes ont echoue.
func (c *Client) Chercher(titre, repli string, complet bool) (l []Candidat, incomplet bool, err error) {
	terme := Nettoyer(titre)
	mots := motsImportants(terme)
	if len(mots) == 0 {
		return []Candidat{}, false, nil
	}
	var erreurs []error
	reussites := 0
	essayer := func(f func(string) ([]Candidat, error), q string) {
		r, err := f(q)
		if err != nil {
			erreurs = append(erreurs, err)
			return
		}
		reussites++
		l = append(l, r...)
	}
	itunes := func(media string) func(string) ([]Candidat, error) {
		return func(q string) ([]Candidat, error) { return c.itunes(q, media, !complet) }
	}

	essayer(c.deezer, terme)
	if sur, _ := bilan(l, mots); complet || !sur {
		essayer(itunes("ebook"), terme)
	}
	if complet {
		essayer(itunes("audiobook"), terme)
		essayer(itunes("music"), terme)
	}
	if sur, _ := bilan(l, mots); !sur {
		if r := Nettoyer(repli); r != "" && !strings.EqualFold(r, terme) {
			essayer(c.deezer, r)
		}
	}
	// Toujours rien sur le heros, souvent nomme au debut du titre : ses autres
	// images, a choisir a la main (jamais sures, il y manque le reste du titre).
	if _, heros := bilan(l, mots); !heros && len(mots) > 1 {
		q := mots[0]
		if len(q) < 5 || q == "petit" || q == "petite" {
			q += " " + mots[1]
		}
		essayer(c.deezer, q)
	}
	if reussites == 0 {
		return nil, true, errors.Join(erreurs...)
	}
	for _, e := range erreurs {
		log.Printf("images : source ignoree : %v", e)
	}
	return classer(l, mots), len(erreurs) > 0, nil
}

// bilan : au moins un resultat sur ; au moins un qui parle du heros.
func bilan(l []Candidat, mots []string) (sur, heros bool) {
	for i := range l {
		noter(&l[i], mots)
		sur = sur || l[i].Sur
		heros = heros || l[i].heros
	}
	return sur, heros
}

// classer note, trie et dedoublonne (une image par album, meme si plusieurs de
// ses pistes correspondent).
func classer(l []Candidat, mots []string) []Candidat {
	for i := range l {
		noter(&l[i], mots)
	}
	sort.SliceStable(l, func(i, j int) bool {
		if l[i].Sur != l[j].Sur {
			return l[i].Sur
		}
		if l[i].heros != l[j].heros {
			return l[i].heros
		}
		if l[i].note != l[j].note {
			return l[i].note > l[j].note
		}
		if l[i].dediee != l[j].dediee {
			return l[i].dediee
		}
		return l[i].surplus < l[j].surplus
	})
	out := []Candidat{}
	vues := map[string]bool{}
	for _, x := range l {
		if x.note > 0 && !vues[x.Image] && len(out) < maxCandidats {
			vues[x.Image] = true
			out = append(out, x)
		}
	}
	return out
}

// noter compare un candidat aux mots cherches : note = part des mots trouves
// (en %), surplus = mots du titre candidat qui n'etaient pas demandes.
func noter(x *Candidat, mots []string) {
	la := map[string]bool{}
	for _, m := range formes(x.Titre + " " + x.Detail) {
		la[m] = true
	}
	trouves := 0
	for _, m := range mots {
		if la[m] {
			trouves++
		}
	}
	x.note = trouves * 100 / len(mots)
	x.surplus = max(0, len(motsImportants(x.Titre))-trouves)
	x.heros = la[mots[0]]
	sur := map[string]bool{}
	for _, m := range formes(x.couverture) {
		sur[m] = true
	}
	x.dediee = !slices.ContainsFunc(mots, func(m string) bool { return !sur[m] })
	// Il faut TOUS les mots : a un pres, "P'tit Loup a peur de l'orage" recevrait
	// l'image de "P'tit Loup a peur du noir". Et un seul mot ("Cendrillon")
	// designe trop de choses pour choisir a la place de l'utilisateur.
	x.Sur = len(mots) >= 2 && x.note == 100
	// Deux mots suffisent rarement dans un catalogue de musique ("Mimi Cracra" y
	// est aussi un titre de rap) : l'artiste doit alors porter le nom cherche.
	if x.Sur && len(mots) == 2 && x.Source == "Deezer" {
		x.Sur = false
		for _, m := range formes(x.Detail) {
			x.Sur = x.Sur || m == mots[0] || m == mots[1]
		}
	}
}

// --- Mots ---

var (
	reExtension = regexp.MustCompile(`(?i)\.(mp3|m4a|aac|mp4|flac|wav)$`)
	// "03 - ", "12. ", "1) " ; "01 " sans separateur. Jamais "3 petits cochons",
	// "101 dalmatiens" ni "20 000 lieues".
	reNumero   = regexp.MustCompile(`^\s*(\d{1,3}\s*[-.)–]+\s*|0\d{1,2}\s+)`)
	reCrochets = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)
	reSep      = regexp.MustCompile(`[_·•|/:;,"«»()\[\]…]+|\s[-–—]+\s|\.{2,}`)
)

// Nettoyer tire d'un titre (souvent un nom de fichier) les mots a chercher.
func Nettoyer(titre string) string {
	s := reExtension.ReplaceAllString(strings.TrimSpace(titre), "")
	s = reNumero.ReplaceAllString(s, "")
	if sans := reCrochets.ReplaceAllString(s, " "); strings.TrimSpace(sans) != "" {
		s = sans
	}
	return strings.Join(strings.Fields(reSep.ReplaceAllString(s, " ")), " ")
}

var sansAccent = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ÿ", "y",
	"œ", "oe", "æ", "ae", "’", "'", "‘", "'", "`", "'",
	// Accents en caracteres separes (noms de fichiers venus d'un Mac).
	"\u0300", "", "\u0301", "", "\u0302", "", "\u0308", "", "\u0327", "")

var vides = map[string]bool{
	"le": true, "la": true, "les": true, "de": true, "des": true, "du": true, "un": true, "une": true,
	"et": true, "au": true, "aux": true, "en": true, "a": true, "the": true, "of": true,
	// Mots qui decrivent le fichier, pas l'histoire.
	"va": true, "histoire": true, "histoires": true, "conte": true, "contes": true, "integrale": true,
}

// decouper : suites de lettres, de chiffres et d'apostrophes, sans accents.
func decouper(s string) []string {
	return strings.FieldsFunc(sansAccent.Replace(strings.ToLower(s)), func(r rune) bool {
		return r != '\'' && (r < '0' || r > '9') && (r < 'a' || r > 'z')
	})
}

// forme canonique d'un mot a apostrophe. Une elision disparait ("l'ours" ->
// "ours") ; "t'choupi" et "p'tit" sont un seul mot ("tchoupi", "petit").
func forme(m string) string {
	m = strings.Trim(m, "'")
	if i := strings.IndexByte(m, '\''); i >= 0 {
		switch m[:i] {
		case "l", "d", "j", "n", "s", "c", "m", "qu":
			m = m[i+1:]
		}
		m = strings.ReplaceAll(m, "'", "")
	}
	if m == "ptit" {
		return "petit"
	}
	if m == "ptite" {
		return "petite"
	}
	return m
}

func formes(s string) []string {
	var out []string
	for _, m := range decouper(s) {
		if f := forme(m); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// motsImportants : sans les mots vides (sauf s'il n'y a qu'eux), sans doublon.
func motsImportants(s string) []string {
	if out := motsSans(s, vides); len(out) > 0 {
		return out
	}
	return motsSans(s, nil)
}

func motsSans(s string, vides map[string]bool) []string {
	var out []string
	vus := map[string]bool{}
	for _, m := range formes(s) {
		if !vides[m] && !vus[m] {
			vus[m] = true
			out = append(out, m)
		}
	}
	return out
}

// --- Sources ---

// errDebit : la source refuse parce qu'elle est trop sollicitee.
var errDebit = errors.New("trop de recherches, la source demande d'attendre")

var delais = []time.Duration{500 * time.Millisecond, 2 * time.Second}

func (c *Client) get(u string, out any) error {
	body, status, err := httpx.Get(c.HTTP, u, httpx.Options{UA: "Merlinus/0.1", Plafond: 8 << 20, Delais: delais, Sans429: true})
	if err != nil {
		return err
	}
	if status == http.StatusTooManyRequests || status == http.StatusForbidden { // iTunes repond 403
		return errDebit
	}
	if status != http.StatusOK {
		return fmt.Errorf("HTTP %d", status)
	}
	return json.Unmarshal(body, out)
}

func (c *Client) deezer(terme string) ([]Candidat, error) {
	c.debitDeezer.attendre()
	var d struct {
		Data []struct {
			Titre    string `json:"title"`
			Explicit bool   `json:"explicit_lyrics"`
			Artiste  struct {
				Nom string `json:"name"`
			} `json:"artist"`
			Album struct {
				Titre string `json:"title"`
				Image string `json:"cover_big"`
				MD5   string `json:"md5_image"`
			} `json:"album"`
		} `json:"data"`
		// Deezer signale ses erreurs (debit depasse...) avec un statut HTTP 200.
		Erreur *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	u := c.Deezer + "/search?" + url.Values{"q": {terme}, "limit": {"40"}}.Encode()
	if err := c.get(u, &d); err != nil {
		return nil, fmt.Errorf("Deezer : %w", err)
	}
	if d.Erreur != nil {
		return nil, fmt.Errorf("Deezer : %s", d.Erreur.Message)
	}
	out := []Candidat{}
	for _, r := range d.Data {
		// md5 vide : album sans pochette, Deezer servirait une image grise.
		if r.Explicit || r.Album.MD5 == "" || r.Album.Image == "" {
			continue
		}
		titre := r.Titre
		if !strings.EqualFold(r.Album.Titre, r.Titre) {
			titre += " · " + r.Album.Titre
		}
		out = append(out, Candidat{Titre: titre, Detail: r.Artiste.Nom, Image: r.Album.Image, Source: "Deezer", couverture: r.Album.Titre})
	}
	return out, nil
}

// reTailleITunes : taille dans l'URL d'une image du CDN d'Apple, ajustable.
var reTailleITunes = regexp.MustCompile(`/\d+x\d+bb\.`)

// itunes cherche dans un type de contenu (ebook, music, audiobook). patient :
// apres un refus pour exces de debit, attend puis reessaie une fois.
func (c *Client) itunes(terme, media string, patient bool) ([]Candidat, error) {
	var d struct {
		Results []struct {
			Piste   string `json:"trackName"`
			Album   string `json:"collectionName"`
			Artiste string `json:"artistName"`
			Image   string `json:"artworkUrl100"`
			Piste18 string `json:"trackExplicitness"`
			Album18 string `json:"collectionExplicitness"`
		} `json:"results"`
	}
	q := url.Values{"term": {terme}, "media": {media}, "country": {"FR"}, "lang": {"fr_fr"}, "limit": {"25"}}
	c.debitITunes.attendre()
	err := c.get(c.ITunes+"/search?"+q.Encode(), &d)
	if patient && errors.Is(err, errDebit) {
		time.Sleep(c.pauseITunes)
		err = c.get(c.ITunes+"/search?"+q.Encode(), &d)
	}
	if err != nil {
		return nil, fmt.Errorf("iTunes : %w", err)
	}
	out := []Candidat{}
	for _, r := range d.Results {
		if r.Image == "" || r.Piste18 == "explicit" || r.Album18 == "explicit" {
			continue
		}
		titre := r.Piste
		if titre == "" {
			titre = r.Album
		} else if r.Album != "" && !strings.EqualFold(r.Album, r.Piste) {
			titre += " · " + r.Album
		}
		couverture := r.Album
		if couverture == "" {
			couverture = r.Piste
		}
		out = append(out, Candidat{Titre: titre, Detail: r.Artiste, couverture: couverture, Image: reTailleITunes.ReplaceAllString(r.Image, "/600x600bb."), Source: "iTunes"})
	}
	return out, nil
}
