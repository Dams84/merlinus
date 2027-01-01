package library

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	mp3pcm "github.com/tphakala/go-mp3/pcm"

	"github.com/louis49/merlinus/internal/store"
)

// Import des FLAC : la boite ne les lit pas, ils sont convertis en MP3. Tout se
// fait au fil de l'eau, du fichier source au MP3 : ni le FLAC (souvent plusieurs
// centaines de Mo) ni le son decode ne sont gardes en memoire.

// Debit des MP3 produits (constant) : transparent pour une histoire, et dans ce
// que la boite lit deja (podcasts de 128 a 320 kb/s).
const (
	debitStereo = 192000
	debitMono   = 96000
)

// ErrArret : conversion interrompue a la demande de l'utilisateur.
var ErrArret = errors.New("conversion arretee")

// ErrTropLong : le MP3 produit depasserait le plafond demande.
var ErrTropLong = errors.New("histoire trop longue")

// SuiviConversion est appele regulierement avec l'avancement (0 a 100). Renvoyer
// false arrete la conversion (ErrArret).
type SuiviConversion func(pct int) bool

// convertirFLAC decode le FLAC de f et l'ecrit en MP3 sous le chemin rel du
// store. Rien n'est ecrit sous ce nom si la conversion echoue ou s'arrete.
func convertirFLAC(f *os.File, rel string, maxOctets int64, suivi SuiviConversion) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	flux, err := flac.New(bufio.NewReaderSize(f, 256<<10))
	if err != nil {
		return fmt.Errorf("FLAC illisible : %w", finPrematuree(err))
	}
	info := flux.Info
	if info.NChannels == 0 || info.BitsPerSample < 4 || info.BitsPerSample > 32 {
		return fmt.Errorf("FLAC illisible : %d canaux, %d bits", info.NChannels, info.BitsPerSample)
	}
	cadence := int(info.SampleRate)
	sortie, err := cadenceMP3(cadence)
	if err != nil {
		return err
	}
	canaux, debit := 2, debitStereo
	if info.NChannels == 1 {
		canaux, debit = 1, debitMono
	}
	// Plafond verifie d'avance quand la duree est annoncee, pour ne pas
	// travailler plusieurs minutes avant de refuser ; puis pendant l'ecriture.
	if int64(float64(info.NSamples)/float64(cadence)*float64(debit)/8) > maxOctets {
		return ErrTropLong
	}

	return store.Ecrire(rel, func(w io.WriteSeeker) error {
		borne := &ecrivainBorne{WriteSeeker: w, max: maxOctets}
		enc, err := mp3pcm.NewEncoder(borne, mp3pcm.Config{SampleRate: sortie, Channels: canaux, Bitrate: debit})
		if err != nil {
			return err
		}
		voies := make([]*reechantillonneur, canaux)
		for i := range voies {
			voies[i] = nouveauReechantillonneur(cadence, sortie)
		}
		var (
			lus  uint64
			pcm  []byte
			mixe = make([][]float32, canaux)
		)
		ecrire := func(fin bool) error {
			blocs := make([][]float32, canaux)
			for c, v := range voies {
				blocs[c] = v.traiter(mixe[c], fin)
			}
			pcm = entrelacer(pcm[:0], blocs)
			_, err := enc.Write(pcm)
			return err
		}
		// Le nombre d'echantillons annonce borne la lecture : certains logiciels
		// ajoutent une etiquette ID3v1 apres la derniere trame.
		for info.NSamples == 0 || lus < info.NSamples {
			tr, err := flux.ParseNext()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("FLAC abime : %w", finPrematuree(err))
			}
			if len(tr.Subframes) != int(info.NChannels) || (tr.SampleRate != 0 && tr.SampleRate != info.SampleRate) {
				return errors.New("FLAC abime : format qui change en cours de fichier")
			}
			melanger(mixe, tr, int(info.BitsPerSample))
			lus += uint64(len(mixe[0]))
			if err := ecrire(false); err != nil {
				return err
			}
			if suivi != nil {
				pos, _ := f.Seek(0, io.SeekCurrent)
				pct := int(pos * 100 / max(st.Size(), 1))
				if !suivi(min(pct, 99)) { // 100 % : une fois le MP3 complet
					return ErrArret
				}
			}
		}
		if lus == 0 || lus < info.NSamples {
			return fmt.Errorf("FLAC incomplet : %d echantillons lus sur %d", lus, info.NSamples)
		}
		for c := range mixe {
			mixe[c] = mixe[c][:0]
		}
		if err := ecrire(true); err != nil {
			return err
		}
		return enc.Close()
	})
}

// finPrematuree : une fin de fichier au milieu d'une structure se dit clairement.
func finPrematuree(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("fichier coupe avant la fin")
	}
	return err
}

// ecrivainBorne refuse d'ecrire au-dela de max octets.
type ecrivainBorne struct {
	io.WriteSeeker
	ecrits, max int64
}

func (e *ecrivainBorne) Write(p []byte) (int, error) {
	if e.ecrits += int64(len(p)); e.ecrits > e.max {
		return 0, ErrTropLong
	}
	return e.WriteSeeker.Write(p)
}

// coefsCanaux : part de chaque canal FLAC dans la gauche et la droite, selon le
// nombre de canaux (ordre fixe par le format). Le canal de graves est ignore,
// comme le veut l'usage ; melanger normalise la somme pour ne jamais saturer.
var coefsCanaux = map[int][2][]float32{
	3: {{1, 0, .707}, {0, 1, .707}},                                           // G D C
	4: {{1, 0, .707, 0}, {0, 1, 0, .707}},                                     // G D ArG ArD
	5: {{1, 0, .707, .707, 0}, {0, 1, .707, 0, .707}},                         // G D C ArG ArD
	6: {{1, 0, .707, 0, .707, 0}, {0, 1, .707, 0, 0, .707}},                   // G D C Graves ArG ArD
	7: {{1, 0, .707, 0, .5, .707, 0}, {0, 1, .707, 0, .5, 0, .707}},           // G D C Graves ArC CoG CoD
	8: {{1, 0, .707, 0, .707, 0, .707, 0}, {0, 1, .707, 0, 0, .707, 0, .707}}, // G D C Graves ArG ArD CoG CoD
}

// melanger remplit dst (1 ou 2 canaux, de -1 a 1) avec les echantillons de la
// trame, ramenes a la stereo s'il y a plus de deux canaux.
func melanger(dst [][]float32, tr *frame.Frame, bits int) {
	echelle := float32(1 / math.Ldexp(1, bits-1))
	n := len(tr.Subframes[0].Samples)
	coefs, multi := coefsCanaux[len(tr.Subframes)]
	for c := range dst {
		if cap(dst[c]) < n {
			dst[c] = make([]float32, n)
		}
		dst[c] = dst[c][:n]
		if !multi {
			for i, s := range tr.Subframes[c].Samples {
				dst[c][i] = float32(s) * echelle
			}
			continue
		}
		clear(dst[c])
		var somme float32
		for _, k := range coefs[c] {
			somme += k
		}
		for v, k := range coefs[c] {
			if k == 0 {
				continue
			}
			for i, s := range tr.Subframes[v].Samples {
				dst[c][i] += float32(s) * echelle * k / somme
			}
		}
	}
}

// entrelacer ajoute a dst les canaux en PCM 16 bits petit-boutiste entrelace.
func entrelacer(dst []byte, canaux [][]float32) []byte {
	for i := range canaux[0] {
		for _, c := range canaux {
			v := math.RoundToEven(float64(c[i]) * 32768)
			dst = binary.LittleEndian.AppendUint16(dst, uint16(int16(max(-32768, min(32767, v)))))
		}
	}
	return dst
}

// ---- Etiquettes ----

// tailleMaxTexteFLAC borne le bloc de commentaires garde en memoire (les
// pochettes ont leur propre bloc, limite a 16 Mo par le format).
const tailleMaxTexteFLAC = 1 << 20

// tagsFLAC lit le titre (commentaire TITLE) et la pochette (bloc PICTURE, celle
// de face de preference). Au mieux, comme lireTags : vide si absent ou abime.
func tagsFLAC(r io.ReadSeeker) (titre string, cover []byte) {
	tete := make([]byte, 10)
	if _, err := io.ReadFull(r, tete); err != nil {
		return "", nil
	}
	debut := int64(4)
	if string(tete[:3]) == "ID3" { // etiquette ajoutee devant par certains logiciels
		debut += 10 + int64(tailleSynchsafe(tete[6:10]))
	}
	if _, err := r.Seek(debut, io.SeekStart); err != nil {
		return "", nil
	}
	face := false
	for {
		var h [4]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return titre, cover
		}
		taille := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		typ := h[0] & 0x7F
		if (typ == 4 && taille <= tailleMaxTexteFLAC && titre == "") || (typ == 6 && !face) {
			bloc := make([]byte, taille)
			if _, err := io.ReadFull(r, bloc); err != nil {
				return titre, cover
			}
			if typ == 4 {
				titre = titreVorbis(bloc)
			} else if genre, img := imageFLAC(bloc); len(img) > 0 && (cover == nil || genre == 3) {
				cover, face = img, genre == 3
			}
		} else if _, err := r.Seek(taille, io.SeekCurrent); err != nil {
			return titre, cover
		}
		if h[0]&0x80 != 0 { // dernier bloc
			return titre, cover
		}
	}
}

// champ lit un champ precede de sa longueur sur 4 octets ; ok = false s'il
// depasse du bloc.
func champ(b []byte, ordre binary.ByteOrder) (v, reste []byte, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := uint64(ordre.Uint32(b))
	if n > uint64(len(b)-4) {
		return nil, nil, false
	}
	return b[4 : 4+n], b[4+n:], true
}

// titreVorbis : [logiciel][nombre:4]([NOM=valeur])..., en petit-boutiste.
func titreVorbis(b []byte) string {
	_, b, ok := champ(b, binary.LittleEndian)
	if !ok || len(b) < 4 {
		return ""
	}
	b = b[4:]
	for {
		var c []byte
		if c, b, ok = champ(b, binary.LittleEndian); !ok {
			return ""
		}
		if nom, v, _ := strings.Cut(string(c), "="); strings.EqualFold(nom, "TITLE") && strings.TrimSpace(v) != "" {
			return strings.ToValidUTF8(v, "")
		}
	}
}

// imageFLAC : [genre:4][mime][description][dimensions:16][image], en
// gros-boutiste.
func imageFLAC(b []byte) (genre uint32, img []byte) {
	if len(b) < 4 {
		return 0, nil
	}
	genre = binary.BigEndian.Uint32(b)
	_, b, ok := champ(b[4:], binary.BigEndian)
	if !ok {
		return 0, nil
	}
	if _, b, ok = champ(b, binary.BigEndian); !ok || len(b) < 16 {
		return 0, nil
	}
	img, _, _ = champ(b[16:], binary.BigEndian)
	return genre, img
}
