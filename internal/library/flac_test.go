package library

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
	mp3pcm "github.com/tphakala/go-mp3/pcm"

	"github.com/louis49/merlinus/internal/store"
)

// flacTest fabrique un FLAC : un son pur par canal (frequences en Hz).
func flacTest(t *testing.T, cadence, bits int, secondes float64, freqs []float64, blocs ...*meta.Block) []byte {
	t.Helper()
	n := int(float64(cadence) * secondes)
	info := &meta.StreamInfo{BlockSizeMin: 4096, BlockSizeMax: 4096, SampleRate: uint32(cadence), NChannels: uint8(len(freqs)), BitsPerSample: uint8(bits), NSamples: uint64(n)}
	var b tamponSeek
	enc, err := flac.NewEncoder(&b, info, blocs...)
	if err != nil {
		t.Fatal(err)
	}
	for d := 0; d < n; d += 4096 {
		taille := min(4096, n-d)
		tr := &frame.Frame{Header: frame.Header{BlockSize: uint16(taille), SampleRate: uint32(cadence), Channels: frame.Channels(len(freqs) - 1), BitsPerSample: uint8(bits)}}
		for _, f := range freqs {
			s := make([]int32, taille)
			for i := range s {
				s[i] = int32(0.5 * math.Ldexp(1, bits-1) * math.Sin(2*math.Pi*f*float64(d+i)/float64(cadence)))
			}
			tr.Subframes = append(tr.Subframes, &frame.Subframe{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, Samples: s, NSamples: taille})
		}
		if err := enc.WriteFrame(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return b.b
}

type tamponSeek struct {
	b []byte
	p int
}

func (t *tamponSeek) Write(p []byte) (int, error) {
	if m := t.p + len(p); m > len(t.b) {
		t.b = append(t.b, make([]byte, m-len(t.b))...)
	}
	t.p += copy(t.b[t.p:], p)
	return len(p), nil
}

func (t *tamponSeek) Seek(o int64, de int) (int64, error) {
	switch de {
	case io.SeekStart:
		t.p = int(o)
	case io.SeekCurrent:
		t.p += int(o)
	case io.SeekEnd:
		t.p = len(t.b) + int(o)
	}
	return int64(t.p), nil
}

func ecrireFichier(t *testing.T, nom string, d []byte) string {
	t.Helper()
	c := filepath.Join(t.TempDir(), nom)
	if err := os.WriteFile(c, d, 0o600); err != nil {
		t.Fatal(err)
	}
	return c
}

// amplitude d'un son pur de frequence f dans s (correlation).
func amplitude(s []float64, f float64, cadence int) float64 {
	var re, im float64
	for i, v := range s {
		p := 2 * math.Pi * f * float64(i) / float64(cadence)
		re += v * math.Cos(p)
		im += v * math.Sin(p)
	}
	return 2 * math.Hypot(re, im) / float64(len(s))
}

// decoderMP3 : canaux decodes d'un MP3 de la bibliotheque, sans les bords.
func decoderMP3(t *testing.T, uuid string) ([][]float64, mp3pcm.Info) {
	t.Helper()
	d, err := store.Load(CheminAudio(uuid, "mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if formatAudio(d) != "mp3" {
		t.Fatal("le fichier produit n'est pas reconnu comme MP3")
	}
	pcm, info, err := mp3pcm.DecodeInterleaved(bytes.NewReader(d))
	if err != nil {
		t.Fatal(err)
	}
	out := make([][]float64, info.Channels)
	for i := 0; i+1 < len(pcm); i += 2 {
		c := i / 2 % info.Channels
		out[c] = append(out[c], float64(int16(binary.LittleEndian.Uint16(pcm[i:])))/32768)
	}
	return out, info
}

func TestImporterFLACConvertit(t *testing.T) {
	cas := []struct {
		nom                       string
		cadence, bits, sortie, nb int
		freqs                     []float64
		attendu                   [2]map[float64]float64 // amplitude par frequence, par canal
	}{
		{"stereo 44,1 kHz 16 bits", 44100, 16, 44100, 2, []float64{440, 1000}, [2]map[float64]float64{{440: .5, 1000: 0}, {1000: .5, 440: 0}}},
		{"mono 48 kHz 24 bits", 48000, 24, 48000, 1, []float64{440}, [2]map[float64]float64{{440: .5}}},
		{"stereo 96 kHz 24 bits", 96000, 24, 48000, 2, []float64{440, 1000}, [2]map[float64]float64{{440: .5, 1000: 0}, {1000: .5, 440: 0}}},
		// 30 kHz, inaudible, se replierait a 14,1 kHz sans filtre.
		{"ultrasons 88,2 kHz", 88200, 24, 44100, 2, []float64{440, 30000}, [2]map[float64]float64{{440: .5}, {14100: 0}}},
		{"mono 22,05 kHz", 22050, 16, 44100, 1, []float64{440}, [2]map[float64]float64{{440: .5}}},
		{"5.1 ramene en stereo", 48000, 16, 48000, 2, []float64{300, 500, 700, 60, 1100, 1300},
			[2]map[float64]float64{{300: .207, 700: .146, 1100: .146, 500: 0, 60: 0}, {500: .207, 700: .146, 1300: .146, 300: 0, 60: 0}}},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			src := flacTest(t, c.cadence, c.bits, 2, c.freqs)
			chemin := ecrireFichier(t, "Berceuse.flac", src)
			var pcts []int
			imp, err := ImporterFLAC(chemin, 200<<20, func(p int) bool { pcts = append(pcts, p); return true })
			if err != nil {
				t.Fatal(err)
			}
			if imp.Ext != "mp3" || imp.Titre != "Berceuse" || imp.CoverPresente || imp.Taille == 0 {
				t.Errorf("import : %+v", imp)
			}
			voies, info := decoderMP3(t, imp.UUID)
			if info.SampleRate != c.sortie || info.Channels != c.nb {
				t.Fatalf("MP3 a %d Hz, %d canaux", info.SampleRate, info.Channels)
			}
			if n := len(voies[0]); math.Abs(float64(n-2*c.sortie)) > 1 {
				t.Errorf("duree : %d echantillons, attendu %d", n, 2*c.sortie)
			}
			if d := DureeAudio(imp.UUID); d != 2 {
				t.Errorf("DureeAudio = %d", d)
			}
			for v, att := range c.attendu[:c.nb] {
				milieu := voies[v][c.sortie/2 : c.sortie*3/2]
				for f, a := range att {
					if got := amplitude(milieu, f, c.sortie); math.Abs(got-a) > 0.01 {
						t.Errorf("canal %d, %v Hz : amplitude %.3f, attendu %.3f", v, f, got, a)
					}
				}
			}
			if len(pcts) == 0 || pcts[len(pcts)-1] > 99 {
				t.Errorf("avancement : %v", pcts)
			}
			if apres, _ := os.ReadFile(chemin); !bytes.Equal(apres, src) {
				t.Error("fichier d'origine modifie")
			}
		})
	}
}

// Le resultat du changement de cadence ne depend pas de la taille des blocs.
func TestReechantillonneurParBlocs(t *testing.T) {
	src := make([]float32, 5000)
	for i := range src {
		src[i] = float32(math.Sin(float64(i) / 9))
	}
	passer := func(pas int) []float32 {
		r := nouveauReechantillonneur(96000, 44100)
		var out []float32
		for d := 0; d < len(src); d += pas {
			out = append(out, r.traiter(src[d:min(d+pas, len(src))], false)...)
		}
		return append(out, r.traiter(nil, true)...)
	}
	a, b := passer(len(src)), passer(7)
	if len(a) != (5000*44100+95999)/96000 || len(a) != len(b) {
		t.Fatalf("longueurs %d et %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("echantillon %d : %v puis %v", i, a[i], b[i])
		}
	}
}

func TestCadenceMP3(t *testing.T) {
	for e, s := range map[int]int{32000: 32000, 44100: 44100, 48000: 48000, 88200: 44100, 176400: 44100, 96000: 48000, 192000: 48000, 384000: 48000, 8000: 48000, 11025: 44100, 16000: 48000, 37800: 48000, 47999: 0, 4000: 0, 655350: 0} {
		if got, err := cadenceMP3(e); got != s || (err != nil) != (s == 0) {
			t.Errorf("%d Hz : %d, %v ; attendu %d", e, got, err, s)
		}
	}
}

func TestImporterFLACTitreEtPochette(t *testing.T) {
	// Length : non nulle, sinon l'encodeur ecrit un bloc vide ; recalculee ensuite.
	titre := &meta.Block{Header: meta.Header{Type: meta.TypeVorbisComment, Length: 1}, Body: &meta.VorbisComment{Vendor: "essai", Tags: [][2]string{{"ARTIST", "X"}, {"title", "L'été du hérisson"}}}}
	picture := func(genre uint32, d []byte) *meta.Block {
		return &meta.Block{Header: meta.Header{Type: meta.TypePicture, Length: 1}, Body: &meta.Picture{Type: genre, MIME: "image/png", Desc: "é", Data: d}}
	}
	src := flacTest(t, 44100, 16, .2, []float64{440}, titre, picture(4, []byte("dos")), picture(3, pngTest(t)))
	for nom, d := range map[string][]byte{
		"simple":                src,
		"etiquette ID3 avant":   append(append([]byte("ID3\x04\x00\x00\x00\x00\x01\x00"), make([]byte, 128)...), src...),
		"etiquette ID3v1 apres": append(append(bytes.Clone(src), "TAG"...), make([]byte, 125)...),
	} {
		t.Run(nom, func(t *testing.T) {
			imp, err := ImporterFLAC(ecrireFichier(t, "x.FLAC", d), 200<<20, nil)
			if err != nil {
				t.Fatal(err)
			}
			if imp.Titre != "L'été du hérisson" || !imp.CoverPresente || len(IllustrationJPEG(imp.UUID)) == 0 {
				t.Errorf("import : %+v", imp)
			}
		})
	}
}

func TestTagsFLACAbimes(t *testing.T) {
	bloc := func(typ byte, d ...byte) []byte {
		return append([]byte{'f', 'L', 'a', 'C', typ | 0x80, 0, 0, byte(len(d))}, d...)
	}
	for nom, d := range map[string][]byte{
		"vide": {}, "signature seule": []byte("fLaC"),
		"longueur folle (texte)": bloc(4, 0xFF, 0xFF, 0xFF, 0xFF, 1, 2),
		"longueur folle (image)": bloc(6, 0, 0, 0, 3, 0xFF, 0xFF, 0xFF, 0xFF),
		"texte sans titre":       bloc(4, 0, 0, 0, 0, 9, 0, 0, 0),
		"bloc coupe":             {'f', 'L', 'a', 'C', 0x86, 0xFF, 0xFF, 0xFF, 0},
	} {
		if titre, img := tagsFLAC(bytes.NewReader(d)); titre != "" || img != nil {
			t.Errorf("%s : %q, %d octets d'image", nom, titre, len(img))
		}
	}
}

// Echec ou arret : rien ne reste dans la bibliotheque, pas meme un temporaire.
func TestImporterFLACEchecsSansReste(t *testing.T) {
	src := flacTest(t, 44100, 16, 3, []float64{440, 1000})
	abime := bytes.Clone(src)
	abime[len(abime)/2] ^= 0xFF
	coupe := src[:len(src)*2/3]
	cas := []struct {
		nom    string
		d      []byte
		max    int64
		suivi  SuiviConversion
		erreur error
		texte  string
	}{
		{"abime", abime, 200 << 20, nil, nil, "abime"},
		{"coupe", coupe, 200 << 20, nil, nil, "coupe"},
		{"pas un FLAC", bytes.Repeat([]byte("<html>"), 500), 200 << 20, nil, nil, "illisible"},
		{"vide", nil, 200 << 20, nil, nil, "illisible"},
		{"trop long", src, 1000, nil, ErrTropLong, ""},
		{"arret", src, 200 << 20, func(p int) bool { return p < 50 }, ErrArret, ""},
	}
	avant := strings.Join(store.ListerDir(DirBibliotheque), " ")
	for _, c := range cas {
		_, err := ImporterFLAC(ecrireFichier(t, "x.flac", c.d), c.max, c.suivi)
		if err == nil || (c.erreur != nil && !errors.Is(err, c.erreur)) || !strings.Contains(err.Error(), c.texte) {
			t.Errorf("%s : erreur %v", c.nom, err)
		}
	}
	if apres := strings.Join(store.ListerDir(DirBibliotheque), " "); apres != avant {
		t.Errorf("bibliotheque : %q, avant %q", apres, avant)
	}
}

// Reimporter le meme FLAC ne le reconvertit pas.
func TestImporterFLACDejaLa(t *testing.T) {
	chemin := ecrireFichier(t, "x.flac", flacTest(t, 32000, 16, 1, []float64{440}))
	a, err := ImporterFLAC(chemin, 200<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ImporterFLAC(chemin, 200<<20, func(int) bool { t.Error("reconverti"); return true })
	if err != nil || a != b {
		t.Errorf("%+v puis %+v, %v", a, b, err)
	}
}

func pngTest(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
