// IHM principale de Merlinus : barre du haut (logo + onglets + sélecteur
// multi-boîte variante C) et quatre vues (Accueil, Catalogue, Mes histoires,
// Boîte).
//
// Les donnees viennent des bindings Go (registre des boites, arbre de travail,
// catalogue iTunes / Radio France, histoires perso) ; le front ne persiste rien
// de metier (localStorage : la langue seulement, cf. i18n.js). Tout le texte
// passe par l'i18n (fr/en/debug).

import './ihm.css';
import iconeUrl from './assets/merlinus.svg';
import { t, plur, lang } from './i18n.js';
import { barreStockage, esc, escAttr, imgCat, icone, PAL, msgErreur, urlImageBoite, renouvelerImagesBoite } from './composants.js';
import { fmtOctets, fmtDuree } from './format.js';
import { creerVueArbre } from './arbreboite.js';
import { creerDecouverte } from './decouverte.js';
import { gererFenetre, confirmer, annoncer } from './fenetre.js';
import { ouvrirResume } from './resume-sync.js';
import { ouvrirSauvegardes } from './sauvegardes.js';
import { ouvrirLiberation } from './liberer-espace.js';
import { histoiresPresentes, marquerRetraits } from './retraits.js';
import { ouvrirMenu } from './menu.js';
import { TOUTES, A_RANGER, FILTRES, TRIS, ordonner, dansDossier, selectionner } from './bibliotheque.js';

import { EtatBoite, CatalogueInitial, RechercheCatalogue, EpisodesSerie, Internet, ArbreBoite, ArbreTravail, EnregistrerArbreTravail, HistoiresSurBoite, Boites, NommerBoite, DemarrerVeille, PublierEditions, RetablirAjouts, ListerSauvegardes, ApercevoirRetour, RevenirSauvegarde, AnnulerRetour, RetourEnAttente, ResumerSynchro, ArreterSynchro, DefinirWifi, DefinirHoraires, LireHoraires, LireFavoris, LireEcoutes, RegleHeure, DernieresEcoutes, EjecterBoite, EtatSauvegarde, RestaurerBoite, RetirerBoite, SupprimerBoite, TelechargerEpisode, TelechargerImageSerie, EtatsBoite, EditionsEnAttente, EstimationStockage, LireStockage, TaillesArbre, EnregistrerSuivi, NouveautesAccueil, ImporterHistoirePerso, ImporterFichiersDeposes, ListerHistoiresPerso, SupprimerHistoirePerso, DefinirIllustrationPerso, RenommerHistoirePerso, ListerDossiersPerso, CreerDossierPerso, RenommerDossierPerso, SupprimerDossierPerso, RangerHistoiresPerso, EffacementsEnAttente, Quitter, VerifierMiseAJour, JournaliserIHM } from '../wailsjs/go/app/App';
import { allegerArbre } from './reduire-image.js';
import { EventsOn, OnFileDrop, BrowserOpenURL } from '../wailsjs/runtime/runtime';
import { creerListeVirtuelle } from './vliste.js';
import { creerLecteur, fmtTemps } from './lecteur.js';
import { ouvrirEditeurIllustration } from './editeur-illustration.js';
import { ouvrirChercheImages } from './chercher-images.js';
import { reduireImage } from './reduire-image.js';
import { genererIllustration, ICONE_DEFAUT, COULEUR_DEFAUT } from './illustration-cat.js';
import { ArreterImport } from '../wailsjs/go/app/App'; // import d'un FLAC (conversion)

// Taille de lot pour l'ajout d'une serie : nombre d'episodes telecharges en
// parallele a la fois (les insertions dans l'arbre restent serielles).
const LOT_TELECHARGEMENT = 10;

// hashGrad : hash stable d'une chaine -> index de dégradé (couleur par MAC).
function hashGrad(s) { let h = 0; s = String(s || ''); for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0; return h; }

// Capacite nominale (Mo) d'une boite Merlin, utilisee comme repli d'affichage de
// la jauge tant que le stockage reel n'a pas ete lu (avant la 1re connexion).
const CAPACITE_MO_DEFAUT = 3908;

// construireBoite : projette une boîte du registre Go (clé MAC) en modèle d'IHM.
// Le nom, le SSID et le rapport viennent du registre ; connected/batt sont
// volatils (recalculés par la sonde). Le contenu réel est l'arbre (vueArbre) ;
// home reste un jeu de démonstration pour la vue Accueil.
// jaugeStockage : Mo occupes / capacite, depuis les octets annonces par la boite
// (repli sur la capacite nominale tant que rien n'a ete lu).
function jaugeStockage(total, libre) {
  return { totalMo: total ? Math.round(total / 1048576) : CAPACITE_MO_DEFAUT, usedMo: total ? Math.round((total - libre) / 1048576) : 0 };
}
function construireBoite(m) {
  m = m || {};
  const { totalMo, usedMo } = jaugeStockage(m.stockage_total || 0, m.stockage_libre || 0);
  const cle = m.mac || m.ssid || '';
  return {
    id: cle, mac: cle, ssid: m.ssid || '-', wifiMaison: m.wifi_maison || '', name: m.nom || t('ihm_boite_nom_defaut'), fw: m.firmware || '-',
    batt: null, connected: false,
    onSpk: (m.rapport && m.rapport.histoires) || 0, add: 0, rem: 0, mod: 0,
    usedMo, totalMo, addMo: 0, remMo: 0, derniereSync: m.derniere_sync || 0, accueil: [],
    grad: GRADS[hashGrad(cle) % GRADS.length],
  };
}

function grad(a, b) { return 'linear-gradient(140deg,' + a + ',' + b + ')'; }
const GRADS = PAL.slice(0, 4).map(([a, b]) => grad(a, b)); // 4 premieres paires de la palette commune

function srcLabel(s) { return s === 'itunes' ? 'iTunes' : 'Radio France'; } // marques : non traduites

// Bandeau de nouvelle version (bas de fenetre). Verification GitHub au
// montage, puis toutes les 30 min tant qu'aucune reponse n'est obtenue (hors
// ligne, Wi-Fi de la boite). "Masquer" vaut pour cette version seulement : le
// bandeau revient a la suivante.
const CLE_MAJ_MASQUEE = 'merlinus.majMasquee';
function surveillerMiseAJour(q) {
  const barre = q('#majBar');
  let essai = null;
  async function verifier() {
    let r;
    try { r = await VerifierMiseAJour(); } catch (_) { return; }
    if (!r.verifiee) { essai = essai || setInterval(verifier, 30 * 60 * 1000); return; }
    if (essai) { clearInterval(essai); essai = null; }
    let masquee = '';
    try { masquee = localStorage.getItem(CLE_MAJ_MASQUEE) || ''; } catch (_) { /* indispo */ }
    if (!r.disponible || masquee === r.derniere) return;
    q('#majTxt').innerHTML = t('ihm_maj_texte', { derniere: '<b>' + esc(r.derniere) + '</b>', courante: esc(r.courante) });
    q('#majVoir').onclick = () => BrowserOpenURL(r.url);
    q('#majFermer').onclick = () => {
      try { localStorage.setItem(CLE_MAJ_MASQUEE, r.derniere); } catch (_) { /* masque pour la session */ }
      barre.hidden = true;
      barre.closest('.ihm-root').classList.remove('avec-maj');
    };
    barre.hidden = false;
    barre.closest('.ihm-root').classList.add('avec-maj');
  }
  verifier();
}

// journaliser : remonte une erreur de l'interface dans le journal de l'app
// (merlinus.log) et la console. Un appel Go rejete arrive en objet Error dont
// la pile WebKit ne dit rien ("B@wails://...") : le message d'abord, la pile
// ensuite (utile pour une exception JavaScript). Ne leve jamais.
function journaliser(contexte, e) {
  try {
    console.error(contexte, e);
    let msg = String((e && e.message) || e);
    if (e && e.stack && e.stack !== msg) msg += ' | ' + e.stack;
    JournaliserIHM(contexte, msg).catch(() => { /* journal indisponible */ });
  } catch (_) { /* jamais bloquant */ }
}

// detailErreurCatalogue : explication d'une erreur du catalogue prevue par le
// Go (ex. refus de Radio France), echappee ; vide pour les autres erreurs.
function detailErreurCatalogue(e) {
  const s = String((e && e.message) || e);
  return s.includes('ihm:{') ? esc(msgErreur(e)) : '';
}

// Squelette HTML de l'IHM (chrome via i18n ; données de démo littérales).
function shell() {
  return `
  <div class="ihm-root">
    <div class="topbar">
      <div class="brand">
        <span class="glyph"><img src="${iconeUrl}" alt=""></span>
        <span>Merlinus<small>${t('ihm_brand_sub')}</small></span>
      </div>
      <div class="tabs" role="tablist" aria-label="${t('ihm_sections')}">
        <button class="tab" role="tab" aria-selected="true" data-view="accueil">${t('ihm_tab_accueil')}</button>
        <button class="tab" role="tab" aria-selected="false" data-view="catalogue">${t('ihm_tab_catalogue')}</button>
        <button class="tab" role="tab" aria-selected="false" data-view="histoires">${t('ihm_tab_histoires')}</button>
        <button class="tab" role="tab" aria-selected="false" data-view="boite">${t('ihm_tab_boite')}</button>
      </div>
      <div id="boxControl"></div>
    </div>
    <main>
      <section class="view active" id="accueil" role="tabpanel">
        <h1 class="page-title" id="accueilTitre">${t('ihm_accueil_titre', { name: '' })}</h1>
        <div class="summary-pill" id="homeSummary"></div>
        <div id="homeContent"></div>
        <section class="ecoutes" id="homeEcoutes" aria-labelledby="ecoutesTitre" hidden></section>
      </section>
      <section class="view" id="catalogue" role="tabpanel">
        <h1 class="page-title">${t('ihm_cat_titre')}</h1>
        <p class="lead">${t('ihm_cat_lead')}</p>
        <div class="catbar">
          <div class="seg" id="srcSeg" role="group" aria-label="${t('ihm_cat_source')}">
            <button data-src="itunes" aria-pressed="true"><span class="src-dot" style="background:var(--c-hist)"></span>iTunes</button>
            <button data-src="radiofrance" aria-pressed="false"><span class="src-dot" style="background:var(--c-doc)"></span>Radio France</button>
          </div>
          <div class="search">
            <svg class="mag" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><circle cx="10.5" cy="10.5" r="6.5"/><path d="M15.5 15.5 20 20"/></svg>
            <input id="searchInput" type="search" placeholder="${t('ihm_cat_search_ph')}" aria-label="${t('ihm_cat_search_ph')}">
            <button class="search-clear" id="searchClear" hidden aria-label="${t('ihm_cat_search_clear')}">${icone('x')}</button></div>
        </div>
        <div id="catList"><p class="count-note" id="catCount"></p><div class="grid catalog" id="catGrid"></div></div>
        <div id="catDetail" class="detail" hidden></div>
      </section>
      <section class="view" id="histoires" role="tabpanel">
        <div class="perso-page">
          <aside class="perso-dossiers" id="persoDossiers" aria-label="${t('ihm_perso_dossiers')}"></aside>
          <div class="perso-corps">
            <div class="perso-barre">
              <div class="search">
                ${icone('search', 'mag')}
                <input id="persoCherche" type="search" placeholder="${t('ihm_perso_cherche')}" aria-label="${t('ihm_perso_cherche')}">
                <button class="search-clear" id="persoChercheVide" type="button" hidden aria-label="${t('ihm_cat_search_clear')}">${icone('x')}</button></div>
              <label class="perso-tri">${icone('arrow-up-down')}<select id="persoTri" aria-label="${t('ihm_perso_tri')}">
                <option value="recent">${t('ihm_perso_tri_recent')}</option>
                <option value="titre">${t('ihm_perso_tri_titre')}</option>
                <option value="duree">${t('ihm_perso_tri_duree')}</option></select></label>
              <div class="seg" id="persoVue" role="group" aria-label="${t('ihm_perso_vue')}">
                <button type="button" data-vue="cartes">${icone('layout-grid')}${t('ihm_perso_vue_cartes')}</button>
                <button type="button" data-vue="liste">${icone('list')}${t('ihm_perso_vue_liste')}</button></div>
              <button class="perso-import" id="importBtn" type="button" title="${t('ihm_perso_import_sub')}">${icone('plus')}${t('ihm_perso_importer')}</button>
            </div>
            <div class="sync-msg err" id="persoMsg" role="alert" hidden></div>
            <div class="sync-msg" id="persoProg" hidden><span id="persoProgTxt" role="status"></span><button class="opt-btn" id="persoStop" type="button" hidden>${t('ihm_sync_arreter')}</button></div>
            <button class="perso-depot" id="persoDepot" type="button" hidden>${icone('upload')}<span>${t('ihm_perso_depot')}</span></button>
            <div class="perso-tete"><h1 id="persoTitre"></h1><span class="perso-nb" id="persoNb" aria-live="polite"></span>
              <button class="ep-del" id="persoDosMenu" type="button" aria-label="${t('ihm_dossier_actions')}" title="${t('ihm_dossier_actions')}" hidden>${icone('ellipsis-vertical')}</button></div>
            <div class="perso-filtres" id="persoFiltres" role="group" aria-label="${t('ihm_perso_filtrer')}"></div>
            <div id="persoWrap"></div>
            <div class="perso-voile" aria-hidden="true"><span id="persoVoile"></span></div>
            <div class="perso-sel" id="persoSel" role="region" aria-label="${t('ihm_perso_sel_region')}" hidden></div>
          </div>
        </div>
      </section>
      <section class="view" id="boite" role="tabpanel">
        <h1 class="page-title" id="boitePageTitre">${t('ihm_boite_titre', { name: '' })}</h1>
        <p class="lead">${t('ihm_boite_lead')}</p>
        <div class="box-grid">
          <div><div class="panel">
            <h2>${t('ihm_boite_panel1_titre')}</h2>
            <p class="sub">${t('ihm_boite_panel1_sub')}</p>
            <div class="gauge-wrap">
              <div class="gauge-top"><span class="big"><span id="gUsed">0</span><small> / <span id="gTotal">0</span> Mo</small></span>
                <span class="pct" id="gPct">0 %</span></div>
              <div id="gBar"></div>
              <div class="gauge-cap" id="gCap"></div>
            </div>
            <button class="opt-btn lib-ouvrir" id="libererBtn" type="button">${icone('hard-drive')}${t('ihm_liberer_bouton')}</button>
            <div class="counters">
              <div class="counter"><div class="v" id="cOn">0</div><div class="k">${t('ihm_boite_c_on')}</div></div>
              <div class="counter add"><div class="v" id="cAdd">0</div><div class="k">${t('ihm_boite_c_add')}</div></div>
              <div class="counter rem"><div class="v" id="cRem">0</div><div class="k">${t('ihm_boite_c_rem')}</div></div>
              <div class="counter mod"><div class="v" id="cMod">0</div><div class="k">${t('ihm_boite_c_mod')}</div></div>
            </div>
            <button class="sync-btn" id="syncBtn">${t('ihm_boite_sync')}</button>
            <div class="sync-prog" id="syncProg" hidden>
              <div class="sync-prog-top"><span id="syncProgLabel"></span><span id="syncProgPct"></span></div>
              <div class="sync-prog-bar"><i id="syncProgFill"></i></div>
              <div class="sync-prog-info"><span id="syncProgDetail"></span><span id="syncProgEta"></span></div>
              <button class="opt-btn" id="syncStop" type="button">${t('ihm_sync_arreter')}</button>
            </div>
            <div class="sync-msg" id="syncDeja" role="status" hidden></div>
            <div class="sync-msg" id="syncMsg" hidden></div>
            <div class="sauv-attente" id="sauvAttente" role="status" hidden><span>${t('ihm_sauv_attente')}</span>
              <button class="opt-btn" id="sauvAnnuler" type="button">${t('ihm_sauv_annuler')}</button></div>
            <div class="hint"><h4>${t('ihm_boite_hint_titre')}</h4>
              <ol><li>${t('ihm_boite_hint_1')}</li><li>${t('ihm_boite_hint_2')}</li>
                <li>${t('ihm_boite_hint_3')}</li><li>${t('ihm_boite_hint_4')}</li></ol></div>
            <div class="box-options">
              <button class="opt-btn" id="retablirBtn" type="button" aria-describedby="retablirAide">${t('ihm_boite_retablir')}</button>
              <p class="opt-aide" id="retablirAide">${t('ihm_boite_retablir_aide')}</p>
              <button class="opt-btn" id="sauvBtn" type="button" aria-describedby="sauvAide">${t('ihm_sauv_bouton')}</button>
              <p class="opt-aide" id="sauvAide">${t('ihm_sauv_bouton_aide')}</p>
              <button class="opt-btn" id="optHoraires" type="button">${t('ihm_boite_opt_horaires')}</button>
            </div>
          </div>
          <div class="panel panel-radio">
            <h2>${t('ihm_radio_titre')}</h2>
            <p class="sub" id="radioSub"></p>
            <div class="box-options">
              <button class="opt-btn" id="optWifi" type="button">${t('ihm_boite_opt_wifi')}</button>
              <button class="opt-btn" id="radiosBtn" type="button" hidden></button>
            </div>
          </div>
          <div class="panel panel-sensible">
            <h2>${t('ihm_boite_retirer_titre')}</h2>
            <p class="sub" id="retirerSub"></p>
            <button class="danger-btn" id="restaurerBtn" type="button" hidden>${t('ihm_boite_restaurer')}</button>
            <div class="sync-msg" id="restaurerMsg" hidden></div>
          </div></div>
          <div class="panel">
            <div class="cat-head"><h2>${t('ihm_boite_panel2_titre')}</h2></div>
            <p class="sub">${t('ihm_boite_panel2_sub')}</p>
            <div id="boxCats"></div>
          </div>
        </div>
      </section>
    </main>
    <div class="maj-bar" id="majBar" role="status" hidden>
      <span class="maj-ico">${icone('sparkles')}</span>
      <span class="maj-txt" id="majTxt"></span>
      <button class="maj-voir" id="majVoir">${icone('download')}${t('ihm_maj_voir')}</button>
      <button class="maj-fermer" id="majFermer" aria-label="${t('ihm_maj_masquer')}" title="${t('ihm_maj_masquer')}">${icone('x')}</button>
    </div>
    <div class="modal-back" id="modal" hidden>
      <div class="onb" role="dialog" aria-modal="true"><div class="inner" id="onbInner"></div></div>
    </div>
    <div class="modal-back" id="horModal" hidden>
      <div class="onb" role="dialog" aria-modal="true" aria-labelledby="horTitre">
        <div class="inner">
          <h3 id="horTitre">${t('ihm_hor_titre')}</h3>
          <p class="sub">${t('ihm_hor_sub')}</p>
          <div id="horBody"></div>
          <label class="hor-toggle"><input type="checkbox" id="horNePasCouper">
            <span><b>${t('ihm_hor_nepascouper')}</b><small>${t('ihm_hor_nepascouper_aide')}</small></span></label>
          <div class="sync-msg" id="horMsg" hidden></div>
          <div class="wifi-actions">
            <button class="opt-btn" id="horCancel" type="button">${t('ihm_hor_annuler')}</button>
            <button class="sync-btn" id="horSave" type="button">${t('ihm_hor_enregistrer')}</button>
          </div>
        </div>
      </div>
    </div>
    <div class="modal-back" id="retraitModal" hidden>
      <div class="onb" role="dialog" aria-modal="true" aria-labelledby="retraitTitre">
        <div class="inner">
          <h3 id="retraitTitre"></h3>
          <p class="sub" id="retraitTexte"></p>
          <label class="wifi-f" id="retraitConsigne">
            <input type="text" id="retraitSaisie" autocomplete="off" spellcheck="false" autocapitalize="characters"></label>
          <div class="sync-prog" id="retraitProg" hidden>
            <div class="sync-prog-top"><span id="retraitProgLabel"></span><span id="retraitProgPct"></span></div>
            <div class="sync-prog-bar"><i id="retraitProgFill"></i></div>
            <div class="sync-prog-info"><span id="retraitProgDetail"></span><span id="retraitProgEta"></span></div>
          </div>
          <div class="sync-msg" id="retraitMsg" hidden></div>
          <div class="wifi-actions" id="retraitActions">
            <button class="opt-btn" id="retraitAnnuler" type="button">${t('ihm_wifi_annuler')}</button>
            <button class="danger-btn" id="retraitValider" type="button" disabled></button>
          </div>
          <div class="wifi-actions" id="retraitFin" hidden>
            <button class="sync-btn" id="retraitFermer" type="button">${t('ihm_retrait_fermer')}</button>
          </div>
        </div>
      </div>
    </div>
    <div class="modal-back" id="wifiModal" hidden>
      <div class="onb" role="dialog" aria-modal="true" aria-labelledby="wifiTitre">
        <div class="inner">
          <h3 id="wifiTitre">${t('ihm_wifi_titre')}</h3>
          <p class="sub">${t('ihm_wifi_sub')}</p>
          <label class="wifi-f">${t('ihm_wifi_ssid')}
            <input type="text" id="wifiSsid" maxlength="32" autocomplete="off" spellcheck="false"></label>
          <label class="wifi-f">${t('ihm_wifi_pwd')}
            <input type="password" id="wifiPwd" maxlength="63" autocomplete="off"></label>
          <div class="sync-msg" id="wifiMsg" hidden></div>
          <div class="wifi-actions">
            <button class="opt-btn" id="wifiCancel" type="button">${t('ihm_wifi_annuler')}</button>
            <button class="sync-btn" id="wifiSave" type="button">${t('ihm_wifi_enregistrer')}</button>
          </div>
        </div>
      </div>
    </div>
  </div>`;
}

// Monte l'IHM dans l'élément app et câble toute l'interactivité (client-side).
export async function monterIHM(app) {
  let boites;
  try { boites = (await Boites()).map(construireBoite); } catch (_) { boites = []; }
  if (!boites.length) boites = [construireBoite({ nom: t('ihm_nom_exemple') })];
  let active = 0;

  app.innerHTML = shell();
  const q = (sel) => app.querySelector(sel);
  surveillerMiseAJour(q);
  const racine = q('.ihm-root');
  const annonce = (txt, type) => annoncer(racine, txt, type);

  const boxCtl = q('#boxControl');
  function box() { return boites[active]; }
  function pct(b) { return b.totalMo ? Math.round((b.usedMo / b.totalMo) * 100) : 0; }
  function initial(b) { return (b.name || b.ssid.slice(-2)).charAt(0).toUpperCase(); }
  function avatar(b, cls) { return '<span class="avatar ' + (cls || '') + '" style="background:' + b.grad + '">' + initial(b) + '</span>'; }
  let editing = false; // édition du nom de la boîte active (dans la popup)

  // Différentiel de stockage : ajouts en taille RÉELLE (médias en bibliothèque) ;
  // retraits estimés (~6 Mo/épisode : les tailles réelles sont sur la boîte).
  function deltas(b) { return { addMo: b.addMo || 0, remMo: b.remMo || 0 }; }
  // Usage futur (après synchro) et dépassement de capacité.
  function futurMo(b) { return (b.usedMo || 0) + (b.addMo || 0) - (b.remMo || 0); }
  // Options de barre en variation NETTE (ajouts − retraits) : un seul bloc, vert
  // si l'usage augmente (croissance après l'occupé), rouge s'il diminue (part
  // liberee, en fin de remplissage courant).
  function barOptsNet(b) {
    const d = deltas(b);
    const net = d.addMo - d.remMo;
    return { usedMo: b.usedMo || 0, totalMo: b.totalMo || 1, addMo: net > 0 ? net : 0, remMo: net < 0 ? -net : 0 };
  }
  function depasse(b) { return b && b.totalMo > 0 && futurMo(b) > b.totalMo; }
  // Rafraîchit la taille réelle des ajouts (asynchrone) puis re-rend les blocs
  // stockage. Fire-and-forget : ne bloque pas l'IHM.
  function rafraichirEspaceAjouts() {
    const b = box(); if (!b || !b.mac) return;
    EstimationStockage(b.mac).then((e) => {
      b.addMo = (e && e.ajoutMo) || 0;
      b.remMo = (e && e.retraitMo) || 0;
      b.deja = e && e.histoiresEnvoyees ? { n: e.histoiresEnvoyees, total: e.histoiresAjout, reste: e.octetsReste } : null;
      renderContext(); renderBoxControl(); majEtatBoutons();
    }).catch(() => {});
  }
  let espaceTimer = null;
  function planifierEspaceAjouts() { clearTimeout(espaceTimer); espaceTimer = setTimeout(() => { rafraichirEspaceAjouts(); rafraichirAccueil(); majPanneauRetrait(); }, 150); }

  // rafraichirAccueil : enregistre les series suivies (identite catalogue depuis
  // le travail), puis interroge le backend pour les nouveautes (cache 24 h).
  async function rafraichirAccueil() {
    const b = box(); if (!b || !b.mac) return;
    try {
      const a = await chargerTravailBoite(b.mac);
      for (const cat of (a || [])) {
        if (!Array.isArray(cat.child)) continue;
        for (const sn of cat.child) {
          if (Array.isArray(sn.child) && sn._src && sn._srcId) {
            // Sequentiel (await) : une seule ecriture de suivis-<mac>.json a la
            // fois (le backend serialise aussi via muSuivis, ceinture-bretelles).
            try { await EnregistrerSuivi(b.mac, sn.uuid, sn._src, sn._srcId, sn._srcImg || '', sn._titre || sn.title || ''); } catch (_) {}
          }
        }
      }
      rafraichirEcoutes(); // local (historique cumule) : n'attend pas le reseau
      const list = await NouveautesAccueil(b.mac);
      b.accueil = (list || []).map((s) => ({ uuid: s.uuid, title: s.title, src: s.src, srcId: s.srcId, img: s.img, nbNew: s.nbNouv }));
      renderContext();
    } catch (_) { /* accueil best-effort */ }
  }

  // ---- Dernieres ecoutes (accueil) ----
  // Historique cumule cote Go (releve a chaque connexion de la boite). Les
  // heures de la boite sont son heure MURALE encodee "comme UTC" : on les
  // formate donc en UTC, jamais dans le fuseau du Mac (sinon decalage de 2 h).
  const NB_ECOUTES = 10;
  const locale = () => (lang === 'en' ? 'en-GB' : 'fr-FR');
  const jourBoite = (s) => new Date(s * 1000).toISOString().slice(0, 10);
  const capitale = (s) => s.charAt(0).toUpperCase() + s.slice(1);
  function libelleJour(s) {
    try { return capitale(new Date(s * 1000).toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' })); } catch (_) { return jourBoite(s); }
  }
  function heureBoite(s) {
    try { return new Date(s * 1000).toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit', timeZone: 'UTC' }); } catch (_) { return ''; }
  }
  // Date REELLE du releve (horloge du Mac) : fuseau local.
  function dateReleve(s) {
    try { return new Date(s * 1000).toLocaleString(locale(), { weekday: 'long', day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' }); } catch (_) { return ''; }
  }
  async function rafraichirEcoutes() {
    const b = box(); const host = q('#homeEcoutes');
    if (!host) return;
    if (!b || !b.mac) { host.hidden = true; return; }
    let d = null;
    try { d = await DernieresEcoutes(b.mac, NB_ECOUTES); } catch (_) { /* best-effort */ }
    if (b !== box()) return; // la boite active a change pendant l'appel
    const ecoutes = (d && d.ecoutes) || [];
    host.hidden = false;
    let h = '<div class="ec-tete"><div><h2 id="ecoutesTitre">' + t('ihm_ecoutes_titre') + '</h2>'
      + '<p>' + (d && d.releve ? t('ihm_ecoutes_releve', { d: esc(dateReleve(d.releve)) }) : t('ihm_ecoutes_jamais')) + '</p></div>';
    if (ecoutes.length) {
      const min = ecoutes.reduce((s, e) => s + (e.minutes || 0), 0);
      h += '<span class="ec-resume">' + plur(ecoutes.length, 'ihm_ecoutes_resume_un', 'ihm_ecoutes_resume_n', { m: min }) + '</span>';
    }
    h += '</div>';
    if (!ecoutes.length) {
      host.innerHTML = h + (d && d.releve ? '<div class="ec-vide">' + t('ihm_ecoutes_vide') + '</div>' : '');
      return;
    }
    h += '<div class="ec-liste">';
    let jour = '';
    for (const e of ecoutes) {
      const j = jourBoite(e.debut);
      if (j !== jour) {
        if (jour) h += '</ol>';
        jour = j;
        h += '<div class="ec-jour">' + esc(libelleJour(e.debut)) + '</div><ol>';
      }
      const dureeMin = e.duree_s ? Math.max(1, Math.round(e.duree_s / 60)) : 0;
      // La boite compte les minutes ecoutees (bitmap), sans la derniere minute
      // entamee : une ecoute qui arrive a moins d'une minute de la fin est complete.
      const entier = e.duree_s > 0 && e.minutes * 60 >= e.duree_s - 60;
      const pct = !e.duree_s ? 0 : entier ? 100 : Math.min(100, Math.round(100 * e.minutes * 60 / e.duree_s));
      const ecoute = e.minutes ? plur(e.minutes, 'ihm_ecoutes_min_un', 'ihm_ecoutes_min_n') : t('ihm_ecoutes_moins1');
      h += '<li class="ec-ligne">'
        + '<img src="' + escAttr(urlImageBoite(b.mac, e.uuid)) + '" alt="" loading="lazy" onerror="this.style.visibility=\'hidden\'">'
        + '<div class="ec-txt"><b>' + esc(e.titre || '-') + '</b><span>' + esc(e.serie || '') + '</span></div>'
        + '<div class="ec-prog"><div class="ec-chiffres"><span>' + ecoute + '</span>'
        + (dureeMin ? '<span>' + t('ihm_ecoutes_sur', { n: dureeMin }) + '</span>' : '') + '</div>'
        + (dureeMin ? '<div class="ec-barre" role="img" aria-label="' + escAttr(t('ihm_ecoutes_aria', { m: e.minutes, d: dureeMin })) + '"><i class="' + (entier ? 'fini' : '') + '" style="width:' + pct + '%"></i></div>' : '')
        + '</div>'
        + '<div class="ec-fin">' + (entier ? '<span class="ec-entier">' + t('ihm_ecoutes_entier') + '</span>' : '')
        + '<span class="ec-heure">' + esc(heureBoite(e.debut)) + '</span></div></li>';
    }
    host.innerHTML = h + '</ol></div>';
  }
  // Remise a l'heure (horloge de l'ordinateur) une fois par connexion. Echec
  // journalise cote Go, sans message : on ne reessaie que si la connexion etait
  // occupee ou la boite injoignable.
  async function reglerHeureBoite(b) {
    for (let essai = 0; essai < 4; essai++) {
      try { if (await RegleHeure(b.mac)) return; } catch (_) { /* reessaie */ }
      await new Promise((r) => setTimeout(r, 1500));
    }
  }
  // Releve de l'historique a la connexion de la boite (connexion partagee avec
  // la sonde : quelques nouvelles tentatives si elle est occupee).
  async function chargerEcoutesBoite(b) {
    for (let essai = 0; essai < 4; essai++) {
      try { if (await LireEcoutes(b.mac)) { if (b === box()) rafraichirEcoutes(); return; } } catch (_) { /* reessaie */ }
      await new Promise((r) => setTimeout(r, 1500));
    }
  }

  // ouvrirDepuisAccueil : depuis une carte d'accueil, bascule sur le catalogue,
  // met a jour le picker source, et ouvre directement le detail de la serie.
  async function ouvrirDepuisAccueil(s) {
    if (!s) return;
    // Identite catalogue connue : bascule + ouverture directe du detail.
    if (s.src && s.srcId) {
      curSrc = s.src;
      q('#srcSeg').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', x.getAttribute('data-src') === curSrc));
      catInit = true; // evite un rechargement de la liste qui masquerait le detail
      show('catalogue');
      const p = { id: s.srcId, uuid: s.uuid, title: s.title, artist: '', src: s.src,
        image: s.img || urlImageBoite(box().mac, s.uuid) };
      await ouvrirSerie(p);
      return;
    }
    // Sans identite (serie ancienne) : repli sur une recherche par titre.
    gotoSeries({ src: s.src || curSrc, t: s.title });
  }
  // Métriques du bloc haut : nb d'histoires · à ajouter · à retirer.
  function metrics(b) {
    return '<span class="m-h">' + plur(b.onSpk || 0, 'ihm_metric_hist_un', 'ihm_metric_hist_n') + '</span>'
      + '<span class="sep">·</span><span class="add">' + b.add + '</span>'
      + '<span class="sep">·</span><span class="rem">' + b.rem + '</span>'
      + (b.mod ? '<span class="sep">·</span><span class="mod" title="' + escAttr(plur(b.mod, 'ihm_home_mod_un', 'ihm_home_mod_n')) + '">' + b.mod + '</span>' : '');
  }
  function statutLibelle(b) {
    if (b.connected) return t('ihm_ctrl_connected');
    if (b.occupee) return t('ihm_ctrl_busy');
    return t('ihm_ctrl_disconnected');
  }
  function statutDot(b) {
    const cls = b.connected ? 'on' : (b.occupee ? 'busy' : 'off');
    return '<span class="statusdot ' + cls + '" title="' + statutLibelle(b) + '"></span>';
  }
  // Badge de niveau de charge (affiché seulement si la boîte est connectée).
  function batterieBadge(niveau) {
    const cls = niveau <= 20 ? 'low' : 'ok';
    const w = Math.max(8, Math.min(100, niveau));
    return '<span class="ctl-charge"><span class="batt ' + cls + '"><i style="width:' + w + '%"></i></span>' + niveau + '%</span>';
  }

  // formatDepuis : date relative de la derniere synchro ("il y a 3 j", "jamais").
  function formatDepuis(ts) {
    if (!ts) return t('ihm_sync_jamais');
    const sec = Math.floor(Date.now() / 1000) - ts;
    if (sec < 60) return t('ihm_sync_instant');
    const j = Math.floor(sec / 86400); if (j >= 1) return t('ihm_sync_ilya_j', { n: j });
    const h = Math.floor(sec / 3600); if (h >= 1) return t('ihm_sync_ilya_h', { n: h });
    return t('ihm_sync_ilya_m', { n: Math.max(1, Math.floor(sec / 60)) });
  }

  function boxrows(includeActive) {
    return boites.map((b, i) => {
      if (!includeActive && i === active) return '';
      return '<button class="boxrow' + (i === active ? ' active' : '') + '" data-box="' + b.id + '">'
        + '<span class="ava-wrap">' + avatar(b, '') + statutDot(b) + '</span>'
        + '<span class="info"><b>' + esc(b.name) + '</b><small>' + t('ihm_ctrl_row_sub', { ssid: esc(b.ssid), n: b.onSpk })
          + '</small><small class="boxrow-sync">' + t('ihm_ctrl_row_sync', { d: formatDepuis(b.derniereSync) }) + '</small></span>'
        + (i === active ? '<span class="check">✓</span>' : '') + '</button>';
    }).join('');
  }

  function renderBoxControl(keepOpen) {
    const b = box();
    const barOpts = barOptsNet(b);
    const others = boxrows(false) || '<div class="none">' + t('ihm_ctrl_none') + '</div>';

    // Carte active : entête en mode lecture (nom + statut + crayon) ou édition (champ).
    const head = editing
      ? '<div class="ac-edit-row"><input id="acNameInput" value="' + escAttr(b.name) + '" maxlength="24" autocomplete="off" spellcheck="false">'
        + '<button class="ac-btn" data-save aria-label="' + t('ihm_ctrl_save') + '">✓</button>'
        + '<button class="ac-btn ghost" data-cancel aria-label="' + t('ihm_cancel') + '">✕</button></div>'
      : '<div class="top"><span class="ava-wrap">' + avatar(b, 'lg') + statutDot(b) + '</span>'
        + '<span class="info"><b>' + esc(b.name) + '</b><small class="ac-status ' + (b.connected ? 'on' : (b.occupee ? 'busy' : 'off')) + '">'
        + statutLibelle(b) + '</small></span>'
        + '<button class="ac-edit" data-edit title="' + t('ihm_ctrl_rename') + '" aria-label="' + t('ihm_ctrl_rename') + '">✎</button></div>'
        // Derniere synchro (deplacee ici depuis le resume de l'accueil).
        + '<div class="cap ac-sync">' + (b.derniereSync ? t('ihm_ctrl_sync', { d: formatDepuis(b.derniereSync) }) : t('ihm_ctrl_sync_jamais')) + '</div>';

    const charge = (b.connected && b.batt != null) ? batterieBadge(b.batt) : '';
    boxCtl.innerHTML = '<button class="ctl-c" data-pop="c" aria-haspopup="true">'
      + '<span class="ava-wrap">' + avatar(b, 'lg') + statutDot(b) + '</span>'
      + '<span class="txt"><b class="ctl-name">' + esc(b.name) + '</b>'
        + '<span class="ctl-metrics">' + metrics(b)
          + (depasse(b) ? '<span class="ctl-alerte" title="' + escAttr(t('ihm_boite_depasse', { n: futurMo(b) - b.totalMo })) + '">' + icone('triangle-alert') + '</span>' : '')
          + '</span>'
        + barreStockage(Object.assign({ classe: 'mini' }, barOpts)) + '</span>'
      + charge
      + '</button>'
      // Ejecter : bouton FRERE (pas dans le bouton du bloc : HTML invalide).
      // Visible seulement boite connectee ; desactive pendant une synchro.
      + (b.connected
        ? '<button class="ctl-eject" data-eject type="button" title="' + escAttr(t('ihm_ejecter')) + '" aria-label="' + escAttr(t('ihm_ejecter')) + '"'
          + (syncEnCours || b.occupee ? ' disabled' : '') + '>' + icone('eject') + '</button>'
        : '')
      + '<div class="pop" hidden data-popfor="c">'
        + '<div class="activecard">' + head + '</div>'
        + '<div class="phead">' + t('ihm_ctrl_autres') + '</div>' + others
        + '<button class="addbox" data-add>' + t('ihm_ctrl_addbox') + '</button>'
      + '</div>';
    bindControl();
    if (keepOpen) { const pop = boxCtl.querySelector('.pop[data-popfor="c"]'); if (pop) pop.removeAttribute('hidden'); }
    if (editing) { const inp = boxCtl.querySelector('#acNameInput'); if (inp) { inp.focus(); inp.select(); } }
  }

  // ejecterBoite : fin de session propre (op9). La sonde tient parfois la
  // connexion un instant : quelques tentatives avant d'abandonner.
  async function ejecterBoite(bouton) {
    const b = box();
    if (!b || !b.connected || syncEnCours) return;
    bouton.disabled = true;
    let err = 'occupee';
    for (let essai = 0; essai < 4 && err === 'occupee'; essai++) {
      try { await EjecterBoite(b.mac); err = ''; }
      catch (e) { err = String((e && e.message) || e); if (err === 'occupee') await new Promise((r) => setTimeout(r, 700)); }
    }
    if (!err) {
      // Le passage du statut a "deconnectee" suffit comme retour.
      b.connected = false; b.batt = null;
      renderBoxControl(); renderContext(); majEtatBoutons();
    } else {
      bouton.disabled = false;
      bouton.title = t('ihm_ejecte_echec'); // explication au survol, sans message flottant
    }
  }

  function sauverNom() {
    const inp = boxCtl.querySelector('#acNameInput'); if (!inp) return;
    const v = inp.value.trim(); if (v) { box().name = v; try { NommerBoite(box().mac, v); } catch (_) {} }
    editing = false; renderBoxControl(true); renderContext();
  }
  function closePops() { boxCtl.querySelectorAll('.pop').forEach((p) => p.setAttribute('hidden', '')); }
  function bindControl() {
    boxCtl.querySelectorAll('[data-pop]').forEach((tg) => tg.addEventListener('click', (e) => {
      e.stopPropagation();
      const pop = boxCtl.querySelector('.pop[data-popfor="' + tg.getAttribute('data-pop') + '"]');
      const open = pop.hasAttribute('hidden'); closePops();
      if (open) pop.removeAttribute('hidden');
    }));
    boxCtl.querySelectorAll('.pop').forEach((p) => p.addEventListener('click', (e) => e.stopPropagation()));
    boxCtl.querySelectorAll('[data-box]').forEach((b) => b.addEventListener('click', () => switchBox(b.getAttribute('data-box'))));
    boxCtl.querySelectorAll('[data-add]').forEach((b) => b.addEventListener('click', () => { closePops(); openModal(); }));
    boxCtl.querySelectorAll('[data-eject]').forEach((el) => el.addEventListener('click', (e) => { e.stopPropagation(); ejecterBoite(el); }));
    boxCtl.querySelectorAll('[data-edit]').forEach((b) => b.addEventListener('click', (e) => { e.stopPropagation(); editing = true; renderBoxControl(true); }));
    boxCtl.querySelectorAll('[data-save]').forEach((b) => b.addEventListener('click', (e) => { e.stopPropagation(); sauverNom(); }));
    boxCtl.querySelectorAll('[data-cancel]').forEach((b) => b.addEventListener('click', (e) => { e.stopPropagation(); editing = false; renderBoxControl(true); }));
    const inp = boxCtl.querySelector('#acNameInput');
    if (inp) inp.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') sauverNom();
      else if (e.key === 'Escape') { editing = false; renderBoxControl(true); }
    });
  }
  document.addEventListener('click', (e) => { if (!e.target.closest('#boxControl')) closePops(); });

  function switchBox(id) {
    const i = boites.findIndex((b) => b.id === id);
    if (i >= 0) active = i;
    editing = false;
    closePops(); renderBoxControl(); renderContext(); rafraichirEspaceAjouts(); rafraichirAccueil(); majPanneauRetrait();
    // Recharge l'arbre de la nouvelle boîte, meme onglet Boite masque : les
    // compteurs du bloc haut-droite (histoires, a ajouter / retirer) en viennent.
    chargerArbre(true);
  }

  // Panneau Radio : Wi-Fi domestique + radios. Le bouton des radios n'apparait
  // que si la boite a un Wi-Fi domestique (sta_wifi.json : lu a l'association ou
  // pose via "Definir le Wi-Fi") : sans Internet, la boite ne les joue pas.
  // "Ajouter" si l'arbre n'a pas de radios, sinon "Restaurer" (remplace la
  // branche par toutes les radios disponibles).
  function aWifi(b) { return !!(b && b.wifiMaison); }
  function majPanneauRadio() {
    const b = box(); const btn = q('#radiosBtn'), sub = q('#radioSub');
    if (!btn || !sub) return;
    const wifi = aWifi(b);
    const radios = !!(vueArbre.aDesRadios && vueArbre.aDesRadios());
    sub.textContent = !wifi ? t('ihm_radio_sub_sanswifi')
      : t(radios ? 'ihm_radio_sub_avec' : 'ihm_radio_sub_sans', { ssid: b.wifiMaison });
    btn.hidden = !wifi;
    if (!btn.disabled) btn.textContent = '＋ ' + t(radios ? 'ihm_radio_restaurer' : 'ihm_radio_ajouter');
  }

  let syncEnCours = false;
  let finSync = null; // Promise resolue a la fin de la synchro en cours (null hors synchro)
  // Envoi interrompu : ce qui est deja arrive ne se voit pas encore sur la boite,
  // ni dans la liste ; le dire, aussi apres un redemarrage de Merlinus.
  function majDejaEnvoye() {
    const b = box(), el = q('#syncDeja'); if (!el) return;
    const d = b && b.deja;
    el.hidden = syncEnCours || !d;
    el.textContent = el.hidden ? '' : t('ihm_sync_deja', { histoires: t('ihm_sync_deja_sur', { n: d.n, total: d.total }), reste: fmtOctets(d.reste) });
  }
  function majEtatBoutons() {
    const b = box();
    majDejaEnvoye();
    const c = !!(b && b.connected); // connectee = boite en mode point d'acces
    const trop = depasse(b);        // capacite depassee : synchro bloquee
    // Rien a publier (editions evaluees cote Go, cf. rafraichirEditions) : une
    // synchro republierait l'arbre a l'identique, sans effet.
    const rien = !!(b && b.editions === false);
    const sb = q('#syncBtn');
    if (sb) { sb.disabled = syncEnCours || !c || trop || rien; sb.title = rien && c ? t('ihm_sync_rien') : ''; }
    // Utile meme sans edition en attente : c'est la boite qui a change.
    const ra = q('#retablirBtn'); if (ra) ra.disabled = syncEnCours || !c || trop;
    for (const s of ['#sauvBtn', '#sauvAnnuler', '#libererBtn']) { const e = q(s); if (e) e.disabled = syncEnCours || !(b && b.mac); } // local : boite inutile
    const ow = q('#optWifi'); if (ow) ow.disabled = syncEnCours || !c; // Wi-Fi : boite en AP requise
    const oh = q('#optHoraires'); if (oh) oh.disabled = syncEnCours || !c; // Horaires : boite en AP requise
    // Restauration : boite en AP requise ; simple suppression : toujours possible.
    const rb = q('#restaurerBtn'); if (rb) rb.disabled = syncEnCours || (rb.dataset.mode === 'restaurer' && !c);
    const ej = boxCtl.querySelector('[data-eject]'); if (ej) ej.disabled = syncEnCours || !!(b && b.occupee);
  }

  function renderContext() {
    const b = box();
    // Accueil REEL : les series ayant des histoires en attente de synchro (_new),
    // adressees a l'enfant (b.name). Donnees locales (arbre de travail).
    const acc = b.accueil || [];
    const nbHist = acc.reduce((s, x) => s + x.nbNew, 0);
    const jamais = !b.derniereSync; // jamais synchronisee -> pas de "(derniere synchro ...)"
    // Premiere utilisation : boite fraichement ajoutee (jamais synchro) et aucune
    // serie suivie avec des nouveautes. On incite a parcourir le catalogue plutot
    // que d'afficher un trompeur "tout est a jour".
    const premiere = jamais && !acc.length;
    const tt = q('#accueilTitre');
    if (tt) tt.textContent = premiere ? t('ihm_home_bienvenue_titre')
      : t(nbHist > 0 ? 'ihm_accueil_titre' : (b.mod ? 'ihm_accueil_titre_mod' : 'ihm_accueil_titre_ajour'), { name: b.name });
    if (premiere) {
      q('#homeSummary').innerHTML = t('ihm_home_bienvenue_sum', { name: esc(b.name) });
    } else if (nbHist > 0) {
      q('#homeSummary').innerHTML = plur(nbHist, 'ihm_home_intro_un', 'ihm_home_intro_n');
    } else if (b.mod) {
      q('#homeSummary').innerHTML = plur(b.mod, 'ihm_home_mod_un', 'ihm_home_mod_n');
    } else {
      q('#homeSummary').innerHTML = jamais ? t('ihm_home_ajour_j') : t('ihm_home_ajour', { d: formatDepuis(b.derniereSync) });
    }
    const host = q('#homeContent');
    if (!acc.length) {
      if (premiere) {
        host.innerHTML = '<div class="empty"><div class="e-ico">🧭</div><h3>' + t('ihm_home_bienvenue_h') + '</h3>'
          + '<p>' + t('ihm_home_bienvenue_p') + '</p>'
          + '<button class="link-btn" data-aller-catalogue>' + t('ihm_home_bienvenue_cta') + ' →</button></div>';
        const bcat = host.querySelector('[data-aller-catalogue]');
        if (bcat) bcat.addEventListener('click', () => show('catalogue'));
      } else {
        host.innerHTML = '<div class="empty"><div class="e-ico">🎉</div><h3>' + t('ihm_home_empty_titre') + '</h3>'
          + '<p>' + t('ihm_home_empty_p', { name: esc(b.name) }) + '</p></div>';
      }
    } else {
      host.innerHTML = '<div class="grid home">' + acc.map((s, i) => {
        // Illustration haute resolution du web si connue ; sinon la version boite (128).
        const ill = s.img || urlImageBoite(b.mac, s.uuid);
        return '<article class="card mini-card" tabindex="0" data-acc="' + i + '">'
          + '<div class="thumb sq" style="background:' + GRADS[i % GRADS.length] + '"><img loading="lazy" decoding="async" src="' + escAttr(imgCat(ill)) + '" alt="" onerror="this.remove()"></div>'
          + '<div class="body"><h3>' + esc(s.title) + '</h3>'
          + '<div class="metarow"><span class="tag"><span class="n">' + s.nbNew + '</span> ' + t('ihm_card_tag_new') + '</span></div>'
          + (s.src ? '<div class="serie-tagrow"><span class="link-btn">' + t('ihm_card_voir', { src: srcLabel(s.src) }) + ' →</span></div>' : '')
          + '</div></article>';
      }).join('') + '</div>';
      host.querySelectorAll('[data-acc]').forEach((el) => {
        const s = acc[+el.getAttribute('data-acc')];
        el.addEventListener('click', () => ouvrirDepuisAccueil(s));
        el.addEventListener('keydown', (e) => { if (e.key === 'Enter') ouvrirDepuisAccueil(s); });
      });
    }
    q('#boitePageTitre').textContent = t('ihm_boite_titre', { name: b.name });
    // Barre : espace occupe (accent) + bloc vert des histoires a ajouter (taille
    // reelle). Le remplissage total = usage futur (usedMo + addMo).
    const d = deltas(b);
    const gbar = q('#gBar');
    if (gbar) gbar.innerHTML = barreStockage(Object.assign({ classe: 'big' }, barOptsNet(b)));
    q('#gTotal').textContent = b.totalMo;
    // Valeur courante, et valeur future (apres synchro) si des editions sont en
    // attente : "3454 -> 4000" et "93 % -> 107 %". Le futur passe en rouge s'il
    // depasse la capacite.
    const futur = futurMo(b);
    const futurPct = b.totalMo > 0 ? Math.round(futur / b.totalMo * 100) : 0;
    const aDelta = (d.addMo > 0 || d.remMo > 0);
    const clsFutur = futur > b.totalMo ? 'futur over' : 'futur';
    if (aDelta) {
      q('#gUsed').innerHTML = b.usedMo + ' <span class="' + clsFutur + '">&rarr; ' + futur + '</span>';
      q('#gPct').innerHTML = pct(b) + ' % <span class="' + clsFutur + '">&rarr; ' + futurPct + ' %</span>';
    } else {
      q('#gUsed').textContent = b.usedMo;
      q('#gPct').textContent = pct(b) + ' %';
    }
    const dispo = b.totalMo - futur; // espace restant APRES la prochaine synchro
    const cap = q('#gCap');
    if (cap) {
      if (dispo < 0) { cap.className = 'gauge-cap warn'; cap.textContent = t('ihm_boite_depasse', { n: -dispo }); }
      // La légende cite AJOUTS et RETRAITS : la barre et le "575 -> 544" sont
      // nets (ajouts - retraits) ; ne citer que l'ajout semblait contradictoire.
      else if (d.addMo > 0 && d.remMo > 0) { cap.className = 'gauge-cap'; cap.textContent = t('ihm_boite_gauge_mixte', { a: d.addMo, r: d.remMo, n: dispo }); }
      else if (d.addMo > 0) { cap.className = 'gauge-cap'; cap.textContent = t('ihm_boite_gauge_ajout', { a: d.addMo, n: dispo }); }
      else if (d.remMo > 0) { cap.className = 'gauge-cap'; cap.textContent = t('ihm_boite_gauge_retrait', { r: d.remMo, n: dispo }); }
      else { cap.className = 'gauge-cap'; cap.textContent = t('ihm_boite_gauge_cap', { n: dispo }); }
    }
    q('#cOn').textContent = b.onSpk;
    q('#cAdd').textContent = b.add;
    q('#cRem').textContent = b.rem;
    q('#cMod').textContent = b.mod;
    const hs = q('#hintSsid'); if (hs) hs.textContent = b.ssid;
    // Le contenu de #boxCats est géré par la vue arbre réelle (voir vueArbre).
  }

  // ---- Vue arbre de la boîte (Contenu par catégorie) ----
  let arbreMac = null; // MAC de la boîte dont l'arbre est actuellement affiché
  let chargementEnCours = false; // évite de persister pendant le chargement initial
  let ajoutEnCours = false; // un ajout catalogue ecrit le travail : la vue arbre
  //                           ne doit pas persister sa copie (potentiellement
  //                           perimee) par-dessus, sous peine de tronquer.
  // Pendant un ajout, l'arbre est aussi VERROUILLE visuellement (tree-lock) :
  // l'ajout recharge l'arbre depuis le disque a la fin, donc une edition faite
  // pendant ce temps serait perdue. Compteur pour gerer les ajouts imbriques.
  let ajoutProfondeur = 0;
  function debutAjout() {
    ajoutProfondeur++;
    ajoutEnCours = true;
    const bc = q('#boxCats'); if (bc) bc.classList.add('tree-lock');
  }
  function finAjout() {
    if (--ajoutProfondeur > 0) return;
    ajoutProfondeur = 0;
    ajoutEnCours = false;
    const bc = q('#boxCats'); if (bc) bc.classList.remove('tree-lock');
  }
  const vueArbre = creerVueArbre({ host: q('#boxCats'), onChange: majCompteursBoite, onErreur: (m) => afficheMsg(m, 'err') });

  let genArbre = 0; // chargements de la vue : seul le plus recent s'affiche
  async function chargerArbre(force) {
    const mac = box().mac;
    if (!force && arbreMac === mac) return;
    arbreMac = mac;
    const gen = ++genArbre;
    try {
      // Arbre de travail (editions en cours), sinon arbre de la boite.
      const nodes = await chargerTravailBoite(mac);
      if (gen !== genArbre) return; // un chargement plus recent l'emporte
      chargementEnCours = true;
      vueArbre.charger(nodes, mac);
      majCompteursBoite();
      chargementEnCours = false;
      rafraichirEditions();
      chargerEtats(); // favoris (etoiles) de la boite chargee
      // Tailles (inventaire boite + ajouts en bibliotheque) : chargees a part
      // (asynchrone) et injectees dans la vue, qui se re-rend.
      TaillesArbre(mac).then((m) => { if (arbreMac === mac) vueArbre.setTailles(m || {}); }).catch(() => {});
    } catch (e) {
      if (gen !== genArbre) return;
      if (String(e).includes('err_travail_illisible')) afficheMsg(msgErreur(e), 'err');
      arbreMac = null;  // échec (boîte non lue) : on retentera au prochain affichage
      chargementEnCours = false;
      vueArbre.vide();
    }
  }
  // majCompteursBoite : réinjecte les compteurs réels (histoires / à retirer) de
  // l'arbre dans la boîte active, puis rafraîchit panneau et bloc haut-droite.
  function majCompteursBoite() {
    const c = vueArbre.compteurs();
    const b = box();
    b.onSpk = c.surBoite; b.add = c.aAjouter || 0; b.rem = c.aRetirer; b.mod = c.aModifier;
    renderContext();
    renderBoxControl();
    majPanneauRadio();
    planifierEspaceAjouts(); // taille reelle des ajouts (asynchrone, debounce)
    // Persiste l'arbre de travail (hors chargement, hors ajout catalogue en
    // cours) pour survivre aux redémarrages. Pendant un ajout, l'ajout est le
    // seul ecrivain : la vue arbre ne doit pas ecraser avec une copie perimee.
    // Idem quand la vue a ete invalidee (arbreMac != boite active) : sa copie
    // ne reflete plus le travail sur disque, seul un rechargement la rafraichit.
    if (!chargementEnCours && !ajoutEnCours && b.mac && arbreMac === b.mac) {
      try {
        persisterTravail(b.mac, JSON.stringify(vueArbre.arbreActuel(), (k, v) => (k === '_editing' ? undefined : v)));
      } catch (_) { /* serialisation impossible : rien a ecrire */ }
    }
  }

  // File d'ecriture du travail depuis la vue arbre. Les appels Wails partent en
  // parallele et peuvent aboutir dans le desordre : un etat plus ancien
  // ecraserait le plus recent. On n'a donc qu'une ecriture en vol ; les etats
  // arrives entre-temps sont fusionnes (le dernier par boite gagne). Un echec est
  // affiche (sinon les editions seraient perdues au redemarrage sans un mot).
  const travailEnAttente = new Map(); // mac -> json
  let fileTravail = null;             // Promise de la file en cours, ou null
  function persisterTravail(mac, json) {
    travailEnAttente.set(mac, json);
    if (!fileTravail) fileTravail = viderFileTravail();
  }
  async function viderFileTravail() {
    let ecrit = false;
    while (travailEnAttente.size) {
      const [mac, json] = travailEnAttente.entries().next().value;
      travailEnAttente.delete(mac);
      try { await EnregistrerArbreTravail(mac, json); ecrit = true; }
      catch (e) { afficheMsg(t('ihm_travail_erreur', { e: msgErreur(e) }), 'err'); }
    }
    fileTravail = null;
    if (ecrit) rafraichirEtats(); // catalogue et Mes histoires suivent la vue arbre
  }

  // modifierTravail : point d'ecriture UNIQUE du travail hors de la vue arbre
  // (catalogue, histoires perso). Les modifications passent une a une (deux
  // ajouts concurrents relisant le meme travail s'ecraseraient) : relecture du
  // travail, mutation(a) en memoire (renvoyer false = rien a ecrire), ecriture,
  // puis rechargement de la vue arbre, meme onglet Boite masque. La vue reste
  // ainsi le miroir du fichier, et tout ce qui en derive (compteurs du bloc
  // haut-droite, espace des ajouts, panneau radio) est a jour. Resout a vrai si
  // le travail a ete modifie.
  let fileModifs = Promise.resolve();
  function modifierTravail(mac, mutation) {
    const tache = fileModifs.then(async () => {
      // Pendant une synchro, la publication a deja lu le travail et le soldera a
      // la fin : une modification en vol (telechargement lance juste avant)
      // attend la fin de la synchro pour s'appliquer au travail suivant.
      while (finSync) await finSync;
      debutAjout();
      let fait = false;
      try {
        const a = await chargerTravailBoite(mac);
        fait = (await mutation(a)) !== false;
        if (fait) await EnregistrerArbreTravail(mac, JSON.stringify(a));
      } finally {
        finAjout();
      }
      if (fait && box() && box().mac === mac) {
        await chargerArbre(true);
        await rafraichirEtats();
      }
      return fait;
    });
    fileModifs = tache.catch(() => {});
    return tache;
  }
  // remplacerTravail : le Go reecrit lui-meme le travail (retour a une
  // sauvegarde). Meme file d'attente que modifierTravail, puis rechargement.
  function remplacerTravail(mac, action) {
    const tache = fileModifs.then(async () => {
      while (finSync) await finSync;
      debutAjout();
      try {
        while (fileTravail) await fileTravail;
        await action();
      } finally { finAjout(); }
      if (box() && box().mac === mac) { await chargerArbre(true); await rafraichirEtats(); }
    });
    fileModifs = tache.catch(() => {});
    return tache;
  }
  // editer : modifierTravail pour une action de l'utilisateur sans message a
  // elle ; l'echec est annonce (rien n'a ete change).
  async function editer(mac, mutation) {
    try { return await modifierTravail(mac, mutation); } catch (e) { annonce(msgErreur(e), 'err'); return false; }
  }

  // ---- Catalogue (données réelles : iTunes + Radio France) ----
  let curSrc = 'itunes';
  let catInit = false;         // chargé au moins une fois ?
  const catCache = {};         // séries initiales, par source
  let searchTimer = null;
  const searchInput = q('#searchInput'), catListWrap = q('#catList'), catDetail = q('#catDetail');

  async function enLigne() { try { return await Internet(); } catch (_) { return true; } }

  function etatCarte(cls, ico, titre, texte, retry) {
    return '<div class="cat-state ' + cls + '">' + (ico ? '<div class="cs-ico">' + ico + '</div>' : '<div class="spin"></div>')
      + (titre ? '<h3>' + titre + '</h3>' : '') + (texte ? '<p>' + texte + '</p>' : '')
      + (retry ? '<button class="link-btn" data-retry>' + t('ihm_cat_retry') + '</button>' : '') + '</div>';
  }
  function afficheHorsLigne(hote) {
    hote.innerHTML = (hote === catDetail ? boutonRetour() : '') + etatCarte('offline', '📡', t('ihm_cat_offline_titre'), t('ihm_cat_offline_p'), true);
    if (hote === catDetail) lierRetour();
    const r = hote.querySelector('[data-retry]');
    if (r) r.addEventListener('click', rafraichirCatalogue);
  }

  // Ferme la vue detail (sans recharger) puis charge la liste du catalogue.
  // Appele par l'onglet catalogue et par le bouton retry.
  async function rafraichirCatalogue() {
    fermerVueDetail();
    await chargerCatalogue();
  }

  // Jetons de chargement (cf. genArbre) : une reponse lente, arrivee apres une
  // demande plus recente ou un retour a la liste, est jetee au lieu de s'afficher
  // par-dessus.
  let genListe = 0;
  let genDetail = 0;
  // Charge et affiche la liste des series. NE ferme PAS le detail et ne
  // s'appelle jamais lui-meme via fermerDetail : pas de recursion possible.
  async function chargerCatalogue() {
    catInit = true;
    const gen = ++genListe, src = curSrc;
    const perime = () => gen !== genListe;
    const connecte = await enLigne();
    if (perime()) return;
    if (!connecte) { afficheHorsLigne(catListWrap); return; }
    const terme = (searchInput.value || '').trim();
    catListWrap.innerHTML = etatCarte('', '', '', t('ihm_cat_loading'));
    try {
      let list;
      if (terme) list = await RechercheCatalogue(src, terme);
      else {
        if (!catCache[src]) catCache[src] = await CatalogueInitial(src);
        list = catCache[src];
      }
      // Liste vide : on revérifie la connexion (elle a pu tomber entre-temps,
      // ex. bascule sur l'AP de la boite) pour ne pas afficher "aucun résultat"
      // alors que c'est Internet qui manque.
      const coupe = !(list && list.length) && !(await enLigne());
      if (perime()) return;
      if (coupe) { afficheHorsLigne(catListWrap); return; }
      await chargerEtats();
      if (perime()) return;
      renderSeries(list || [], terme);
    } catch (e) {
      journaliser('catalogue ' + src + (terme ? ' recherche' : ' liste'), e);
      const connecte = await enLigne();
      if (perime()) return;
      if (!connecte) { afficheHorsLigne(catListWrap); return; }
      catListWrap.innerHTML = etatCarte('', '⚠️', t('ihm_cat_error'), detailErreurCatalogue(e), true);
      const r = catListWrap.querySelector('[data-retry]'); if (r) r.addEventListener('click', chargerCatalogue);
    }
  }

  // ---- Ajout catalogue -> boite : etats, insertion dans l'arbre de travail ----
  let etatsCat = { boite: new Set(), ajout: new Set(), suppr: new Set(), modif: new Set(), fav: new Set() };
  async function chargerEtats() {
    try {
      const e = await EtatsBoite(box().mac);
      etatsCat = { boite: new Set(e.surBoite || []), ajout: new Set(e.attenteAjout || []), suppr: new Set(e.attenteSuppr || []), modif: new Set(e.modifies || []), fav: new Set(e.favoris || []) };
    } catch (_) { etatsCat = { boite: new Set(), ajout: new Set(), suppr: new Set(), modif: new Set(), fav: new Set() }; }
    // Les etoiles de l'arbre suivent les memes favoris (favoris.json) : sans
    // ca, elles n'arrivaient qu'au passage connecte, rate apres un appairage.
    if (vueArbre.majFavoris) vueArbre.majFavoris(etatsCat.fav);
  }
  // rafraichirEditions : y a-t-il quelque chose a synchroniser ? Meme regle que
  // la publication (EditionsEnAttente) ; pilote l'activation du bouton.
  async function rafraichirEditions() {
    const b = box(); if (!b || !b.mac) return;
    try {
      const v = await EditionsEnAttente(b.mac);
      const retour = await RetourEnAttente(b.mac);
      if (b === box()) { b.editions = !!v; q('#sauvAttente').hidden = !retour; majEtatBoutons(); }
    } catch (_) { /* inconnu : bouton laisse actif */ }
  }
  // rafraichirEtats : relit les etats (EtatsBoite, fichiers locaux, sans reseau)
  // et re-rend EN PLACE tout ce qui les affiche : liste des series, cellules
  // d'episode et bouton Suivre/Suivie du detail ouvert, Mes histoires. Appele
  // apres CHAQUE ecriture du travail (vue arbre, modifierTravail) et apres une
  // synchro : ces vues ne doivent jamais deriver d'un etat perime. Les etats
  // transitoires ne gardent que ce qui est en cours (telechargement, attente,
  // erreur) ; "a synchroniser" / "a supprimer" viennent des etats relus.
  const ETATS_EN_COURS = new Set(['load', 'attente', 'err']);
  async function rafraichirEtats() {
    rafraichirEditions();
    for (const [u, e] of etatTransitoire) if (!ETATS_EN_COURS.has(e)) etatTransitoire.delete(u);
    try { await chargerEtats(); } catch (_) { /* local, best-effort */ }
    if (!catListWrap.hidden && derniereListe.length) renderSeries(derniereListe);
    if (!catDetail.hidden) {
      catDetail.querySelectorAll('.ep-card[data-ep-uuid]').forEach((c) => {
        const uuid = c.getAttribute('data-ep-uuid');
        const cur = c.querySelector('.ep-pied > .ep-ind');
        if (cur) cur.outerHTML = indicateurEp(etatTransitoire.get(uuid) || etatUUID(uuid), +c.dataset.i || 0, estModifiee(uuid));
      });
      if (majBoutonSerie) majBoutonSerie();
    }
    const vh = q('#histoires'); if (vh && vh.classList.contains('active')) chargerPerso();
  }
  function etatUUID(u) {
    if (!u) return '';
    if (etatsCat.suppr.has(u)) return 'suppr';
    if (etatsCat.ajout.has(u)) return 'ajout';
    if (etatsCat.boite.has(u)) return 'boite';
    return '';
  }
  // estModifiee : sur la boite, mais une image ou un titre reste a envoyer. Ce
  // n'est pas un etat de plus (les actions sont celles de 'boite'), seule
  // l'etiquette change.
  function estModifiee(u) { return etatUUID(u) === 'boite' && etatsCat.modif.has(u); }
  function badgeSurBoite(modif) {
    return modif ? '<span class="ep-badge modif" title="' + escAttr(t('ihm_etat_modif_titre')) + '">' + t('ihm_etat_ajout') + '</span>'
      : '<span class="ep-badge surboite">' + t('ihm_etat_boite') + '</span>';
  }
  function serieSuivie(u) { return !!u && (etatsCat.boite.has(u) || etatsCat.ajout.has(u)); }
  // Favori pose par l'enfant sur la boite (fav.bin, lecture seule).
  function estFavori(u) { return !!u && etatsCat.fav.has(u); }

  // Arbre de travail de la boite active (travail persiste, sinon arbre reel filtre).
  async function chargerTravailBoite(mac) {
    // Les autres ecrivains relisent ici : attendre la file de la vue arbre, pour
    // qu'aucune de ses ecritures n'arrive APRES la leur.
    while (fileTravail) await fileTravail;
    // Echec de lecture : l'erreur remonte. Repartir de l'arbre de la boite ferait
    // ecraser les modifications en attente a la premiere edition.
    const brut = await ArbreTravail(mac);
    if (brut) { const a = JSON.parse(brut); if (Array.isArray(a)) return a; }
    return (await ArbreBoite(mac)) || []; // sans les categories systeme
  }
  // Categories editables (hors systeme) de l'arbre de travail.
  async function categoriesBoite(mac) {
    const arbre = await chargerTravailBoite(mac);
    // _img : illustration locale (dataURL) d'une categorie creee/editee dans
    // l'IHM, pas encore poussee -> a utiliser avant l'image de la boite.
    return arbre.filter((c) => Array.isArray(c.child)).map((c) => ({ uuid: c.uuid, title: c._titre || c.title, img: c._img || '' }));
  }
  function trouverSerie(arbre, serieUUID) {
    for (const cat of arbre) if (Array.isArray(cat.child)) for (const sn of cat.child) if (sn.uuid === serieUUID) return sn;
    return null;
  }
  // Insere une feuille episode sous son noeud serie (cree si besoin sous categorie).
  function insererEpisode(arbre, serie, ep, categorieUUID) {
    let sn = trouverSerie(arbre, serie.uuid);
    if (!sn) {
      const cat = arbre.find((c) => c.uuid === categorieUUID);
      if (!cat) return false;
      if (!Array.isArray(cat.child)) cat.child = [];
      // _src / _srcId / _srcImg : identite catalogue (source, id, illustration
      // haute resolution), pour rouvrir la serie et l'afficher sur l'accueil.
      // Cles d'edition locales : jamais poussees a la boite.
      sn = { uuid: serie.uuid, title: serie.title, child: [], _new: true };
      cat.child.push(sn);
    }
    // Backfill de l'identite catalogue (utile pour une serie creee avant, ou
    // reconstruite depuis la boite, qui ne l'avait pas encore).
    if (!sn._src) sn._src = serie.src || curSrc;
    if (!sn._srcId && serie.id) sn._srcId = serie.id;
    if (!sn._srcImg && serie.image) sn._srcImg = serie.image;
    if (!Array.isArray(sn.child)) sn.child = [];
    if (!sn.child.some((x) => x.uuid === ep.uuid)) {
      sn.child.push({ uuid: ep.uuid, title: ep.title, add_time: Math.floor(Date.now() / 1000), _new: true });
    }
    return true;
  }

  // Selecteur de categorie (liste des categories existantes, sans "nouvelle").
  let catPop = null;
  function choisirCategorie(cats, anchorEl) {
    return new Promise((resolve) => {
      if (!catPop) {
        catPop = document.createElement('div');
        catPop.className = 'catpop'; catPop.hidden = true;
        (q('#boxCats').closest('.ihm-root') || document.body).appendChild(catPop);
      }
      const mac = box().mac;
      const items = cats.length ? cats.map((c) => {
        // Illustration locale (dataURL) en priorite, sinon l'image de la boite.
        const ill = c.img || urlImageBoite(mac, c.uuid);
        return '<button class="catpop-item" data-uuid="' + escAttr(c.uuid) + '">'
          + '<span class="catpop-ill" style="' + escAttr('background-image:url("' + imgCat(ill) + '")') + '"></span>'
          + '<span class="catpop-nom">' + esc(c.title) + '</span></button>';
      }).join('') : '<div class="catpop-vide">' + t('ihm_add_cat_vide') + '</div>';
      catPop.innerHTML = '<div class="catpop-t">' + t('ihm_add_cat_titre') + '</div>' + items;
      catPop.hidden = false;
      const r = anchorEl.getBoundingClientRect();
      catPop.style.left = Math.max(8, Math.min(r.left, window.innerWidth - catPop.offsetWidth - 8)) + 'px';
      catPop.style.top = Math.min(r.bottom + 6, window.innerHeight - catPop.offsetHeight - 8) + 'px';
      let fini = false;
      const touche = (e) => { if (e.key === 'Escape') { e.preventDefault(); fermer(null); } };
      const fermer = (uuid) => {
        if (fini) return; fini = true;
        catPop.hidden = true;
        document.removeEventListener('mousedown', horsClic, true); document.removeEventListener('keydown', touche, true);
        if (anchorEl.isConnected) anchorEl.focus();
        resolve(uuid);
      };
      document.addEventListener('keydown', touche, true);
      const horsClic = (e) => { if (!catPop.contains(e.target) && e.target !== anchorEl) fermer(null); };
      setTimeout(() => document.addEventListener('mousedown', horsClic, true), 0);
      const premier = catPop.querySelector('[data-uuid]'); if (premier) premier.focus();
      catPop.querySelectorAll('[data-uuid]').forEach((b) => b.addEventListener('click', () => fermer(b.getAttribute('data-uuid'))));
    });
  }

  // Indicateur d'etat d'un episode dans le detail. Enveloppe unique `.ep-ind`
  // (une seule cible pour majIndicateurEp). Etats "sur la boite"/"a synchroniser"
  // portent un bouton Supprimer ; "a supprimer" un bouton Annuler.
  function indicateurEp(etat, i, modif) {
    const del = '<button class="ep-del" data-del title="' + escAttr(t('ihm_ep_suppr')) + '" aria-label="' + escAttr(t('ihm_ep_suppr')) + '">' + icone('trash-2') + '</button>';
    const undo = '<button class="ep-undo" data-undo title="' + escAttr(t('ihm_ep_annuler')) + '" aria-label="' + escAttr(t('ihm_ep_annuler')) + '">' + icone('undo-2') + '</button>';
    const wrap = (inner) => '<span class="ep-ind">' + inner + '</span>';
    if (etat === 'boite') return wrap(badgeSurBoite(modif) + del);
    if (etat === 'attente') return wrap('<span class="ep-badge attente" title="' + t('ihm_etat_attente') + '">' + t('ihm_etat_attente') + '</span>');
    if (etat === 'ajout') return wrap('<span class="ep-badge ajout">' + t('ihm_etat_ajout') + '</span>' + del);
    if (etat === 'suppr') return wrap('<span class="ep-badge suppr">' + t('ihm_etat_suppr') + '</span>' + undo);
    if (etat === 'load') return wrap('<span class="ep-etat load"><span class="mini-spin"></span></span>');
    if (etat === 'err') return wrap('<span class="ep-etat err" title="' + t('ihm_etat_bloque') + '">⚠</span>');
    return wrap('<button class="ep-add" data-ep="' + i + '">' + t('ihm_add') + '</button>');
  }
  // urlAudio : URL de flux utilisable par l'element audio. new URL encode espaces
  // et accents mais garde les %XX deja presents ; encodeURI les re-encodait
  // (%3A -> %253A) et cassait les URL de suivi (Ausha : podcastUrl=https%3A...).
  function urlAudio(src) {
    try { return new URL(src).href; } catch (_) { return src; }
  }
  // Etat transitoire des indicateurs pendant un ajout (modele, pas DOM) : la
  // liste est virtualisee, une cellule non montee doit retrouver son etat au
  // remontage. Reinitialise a chaque ouverture de detail.
  let etatTransitoire = new Map();
  let vlActive = null; // liste virtuelle du detail courant (a detruire au changement)
  let nettoyageDetail = null; // coupe le lecteur et retire les ecouteurs du detail courant
  function detruireVL() {
    if (vlActive) { vlActive.detruire(); vlActive = null; }
    if (nettoyageDetail) { nettoyageDetail(); nettoyageDetail = null; }
  }

  // Met a jour l'indicateur d'un episode : dans le modele, et sur la cellule si
  // elle est montee dans le DOM.
  function majIndicateurEp(uuid, etat) {
    etatTransitoire.set(uuid, etat);
    const c = catDetail.querySelector('.ep-card[data-ep-uuid="' + (window.CSS && CSS.escape ? CSS.escape(uuid) : uuid) + '"]');
    if (!c) return;
    const cur = c.querySelector('.ep-pied > .ep-ind');
    if (cur) cur.outerHTML = indicateurEp(etat, +c.dataset.i || 0);
  }

  // Categorie cible : celle de la serie si deja placee, sinon demandee a l'utilisateur.
  async function categoriePourSerie(serie, anchorEl) {
    const arbre = await chargerTravailBoite(box().mac);
    const sn = trouverSerie(arbre, serie.uuid);
    if (sn) return true; // deja placee : insererEpisode la retrouvera
    const cats = arbre.filter((c) => Array.isArray(c.child)).map((c) => ({ uuid: c.uuid, title: c._titre || c.title }));
    return await choisirCategorie(cats, anchorEl); // uuid choisi, ou null si annule
  }

  // Telecharge + insere UN episode (sans demander de categorie).
  async function ajouterUnEpisode(serie, ep, categorieUUID) {
    const mac = box().mac;
    const r = await TelechargerEpisode(ep.uuid, ep.audioSrc, ep.image || serie.image);
    if (!r.ok) return { ok: false, message: r.message };
    await modifierTravail(mac, (a) => { insererEpisode(a, serie, ep, categorieUUID); });
    // Serie suivie : memorise son identite catalogue (survit aux synchros).
    if (serie && serie.uuid && serie.id) { try { EnregistrerSuivi(mac, serie.uuid, serie.src || curSrc, serie.id, serie.image || '', serie.title || ''); } catch (_) {} }
    return { ok: true };
  }

  // supprimerEpisode : si l'histoire est un ajout en attente (_new), retrait
  // IMMEDIAT du travail (et de la serie neuve devenue vide) ; si elle est deja
  // sur la boite, on la marque _rem (elle passera "a supprimer" a la synchro).
  function supprimerEpisode(uuid) {
    return modifierTravail(box().mac, (a) => {
      let fait = false;
      for (let ci = 0; ci < a.length && !fait; ci++) {
        const cat = a[ci];
        if (!Array.isArray(cat.child)) continue;
        for (let si = 0; si < cat.child.length && !fait; si++) {
          const sn = cat.child[si];
          if (!Array.isArray(sn.child)) continue;
          const ei = sn.child.findIndex((e) => e.uuid === uuid);
          if (ei < 0) continue;
          if (sn.child[ei]._new || sn._new || cat._new) {
            sn.child.splice(ei, 1);                                  // ajout en attente -> retrait
            if (sn._new && sn.child.length === 0) cat.child.splice(si, 1); // serie neuve vide
          } else {
            sn.child[ei]._rem = true;                               // sur la boite -> a supprimer
          }
          fait = true;
        }
      }
      return fait;
    });
  }

  // annulerSuppression : retire le drapeau _rem d'une histoire (repasse "sur la boite").
  function annulerSuppression(uuid) {
    return modifierTravail(box().mac, (a) => {
      let fait = false;
      const walk = (ns) => { for (const n of ns) { if (n.uuid === uuid && n._rem) { delete n._rem; fait = true; } if (Array.isArray(n.child)) walk(n.child); } };
      walk(a);
      return fait;
    });
  }

  // Ajout d'un seul episode (bouton par episode).
  async function ajouterEpisode(serie, ep, anchorEl) {
    const cat = await categoriePourSerie(serie, anchorEl);
    if (cat === null) return { ok: false, annule: true };
    if (serie.uuid) await TelechargerImageSerie(serie.uuid, serie.image);
    const r = await ajouterUnEpisode(serie, ep, cat === true ? null : cat);
    if (!r.ok) return r;
    await chargerEtats();
    return { ok: true };
  }

  let derniereListe = [];
  function renderSeries(list) {
    derniereListe = list || [];
    if (!list.length) {
      catListWrap.innerHTML = '<div class="empty"><div class="e-ico">🔍</div><p>' + t('ihm_cat_empty') + '</p></div>';
      return;
    }
    const cards = list.map((p, i) => {
      // Image en <img loading="lazy"> : les vignettes hors écran ne sont pas
      // décodées, ce qui allège fortement la mémoire de la webview.
      const vis = p.image
        ? '<div class="thumb sq"><img loading="lazy" decoding="async" src="' + escAttr(imgCat(p.image)) + '" alt=""></div>'
        : '<div class="thumb sq" style="background:' + GRADS[i % GRADS.length] + '"><span class="ico">🎧</span></div>';
      // Pas de nombre d'épisodes sur les cartes : Radio France ne le fournit pas
      // dans son listing, donc on ne l'affiche nulle part (cohérence iTunes/RF).
      const meta = esc(p.artist || '');
      const suivi = serieSuivie(p.uuid) ? '<div class="serie-tagrow"><span class="serie-tag suivie">' + t('ihm_serie_suivie') + '</span></div>' : '';
      return '<article class="card mini-card" tabindex="0" data-serie="' + i + '">' + vis
        + '<div class="body"><h3>' + esc(p.title) + '</h3>' + (meta ? '<div class="metarow">' + meta + '</div>' : '') + suivi + '</div></article>';
    }).join('');
    catListWrap.innerHTML = '<div class="grid catalog">' + cards + '</div>';
    catListWrap.querySelectorAll('[data-serie]').forEach((el) => {
      const p = list[+el.getAttribute('data-serie')];
      el.addEventListener('click', () => ouvrirSerie(p));
      el.addEventListener('keydown', (e) => { if (e.key === 'Enter') ouvrirSerie(p); });
    });
  }

  // Ferme uniquement la vue detail et revele la liste. Aucun rechargement.
  function fermerVueDetail() {
    genDetail++; // une serie encore en chargement ne doit plus s'afficher
    majBoutonSerie = null;
    detruireVL(); // libere les ecouteurs de scroll de la liste virtuelle
    catDetail.hidden = true; catListWrap.hidden = false;
  }

  // Bouton Retour : ferme le detail, puis reaffiche la liste connue, ou la
  // charge si elle est vide (serie ouverte depuis l'accueil). Appelle
  // chargerCatalogue (pas rafraichirCatalogue) pour eviter toute recursion.
  function fermerDetail() {
    fermerVueDetail();
    if (derniereListe.length) chargerEtats().then(() => renderSeries(derniereListe));
    else chargerCatalogue();
  }
  function boutonRetour() { return '<button class="back-btn" data-back>' + t('ihm_cat_back') + '</button>'; }
  function lierRetour() { const b = catDetail.querySelector('[data-back]'); if (b) b.addEventListener('click', fermerDetail); }

  function enteteSerie(p, feed) {
    const img = imgCat((feed && feed.image) || p.image);
    const vis = img
      ? escAttr('background-image:url("' + img + '");background-size:cover;background-position:center')
      : 'background:' + grad('#8CA0E6', '#63B9A2');
    const n = feed && feed.episodes ? feed.episodes.length : (p.nbEpisode || 0);
    const desc = feed && feed.description ? '<p class="serie-desc">' + esc(feed.description) + '</p>' : '';
    // Bouton "Ajouter toute la serie" a DROITE du titre, seulement une fois le flux
    // charge ET non vide. Son libelle est pose par majBoutonSerie.
    const avecEpisodes = !!(feed && feed.episodes && feed.episodes.length);
    const bouton = avecEpisodes
      ? '<div class="detail-suivre"><button class="serie-add" type="button" data-serie-add></button></div>'
      : '';
    // Illustration grand format a gauche (meme gabarit que les cartes de
    // l'accueil), titre + bouton puis description a droite.
    return '<div class="detail-head"><div class="detail-thumb" style="' + vis + '">' + (img ? '' : '🎧') + '</div>'
      + '<div class="detail-info"><div class="detail-titre"><div class="detail-titre-txt">'
      + '<p class="eyebrow" style="margin-bottom:2px">' + esc(srcLabel(p.src || curSrc)) + (p.artist ? ' · ' + esc(p.artist) : '') + '</p>'
      + '<h1 class="page-title" style="font-size:26px">' + esc(p.title) + '</h1>'
      + (n ? '<p class="lead" style="margin-top:6px">' + t('ihm_ep_count', { n }) + '</p>' : '') + '</div>'
      + bouton + '</div>' + desc + '</div></div>';
  }

  function datePub(s) {
    if (!s) return '';
    const d = new Date(s);
    // Radio France fournit une date deja lisible ("Mardi 10 mars 2026"), que Date
    // ne sait pas lire : on la garde, sans le jour de la semaine.
    if (isNaN(d.getTime())) return String(s).replace(/^\p{L}+\s+(?=\d)/u, '');
    try { return d.toLocaleDateString(lang === 'en' ? 'en-US' : 'fr-FR', { year: 'numeric', month: 'short', day: 'numeric' }); } catch (_) { return ''; }
  }
  function afficheMsgCat(txt, type) {
    let m = catDetail.querySelector('#catMsg');
    if (!m) { m = document.createElement('div'); m.id = 'catMsg'; m.className = 'cat-msg'; catDetail.insertBefore(m, catDetail.firstChild.nextSibling); }
    m.className = 'cat-msg' + (type ? ' ' + type : ' err'); m.textContent = txt || '';
    m.hidden = !txt;
  }

  async function ouvrirSerie(serie) {
    // La source est celle du moment de l'ouverture : en changer pendant le
    // chargement (ou un long ajout) ne doit pas etiqueter la serie de travers.
    const p = Object.assign({}, serie, { src: serie.src || curSrc });
    const gen = ++genDetail;
    const perime = () => gen !== genDetail;
    majBoutonSerie = null;
    detruireVL();
    catListWrap.hidden = true; catDetail.hidden = false;
    catDetail.innerHTML = boutonRetour() + enteteSerie(p) + etatCarte('', '', '', t('ihm_cat_loading'));
    lierRetour();
    window.scrollTo({ top: 0, behavior: 'auto' });
    const connecte = await enLigne();
    if (perime()) return;
    if (!connecte) { afficheHorsLigne(catDetail); return; }
    try {
      await chargerEtats();
      const feed = await EpisodesSerie(p.src, p.id);
      const eps = (feed && feed.episodes) || [];
      const coupe = !eps.length && !(await enLigne());
      if (perime()) return;
      if (coupe) { afficheHorsLigne(catDetail); return; }
      afficherDetailSerie(p, feed, eps);
    } catch (e) {
      journaliser('serie ' + p.src + ' ' + p.id, e);
      const connecte = await enLigne();
      if (perime()) return;
      if (!connecte) { afficheHorsLigne(catDetail); return; }
      catDetail.innerHTML = boutonRetour() + etatCarte('', '⚠️', t('ihm_cat_error'), detailErreurCatalogue(e), true);
      lierRetour();
      const r = catDetail.querySelector('[data-retry]'); if (r) r.addEventListener('click', () => ouvrirSerie(p));
    }
  }
  let majBoutonSerie = null; // rafraichit le bouton d'ajout de la serie affichee
  function afficherDetailSerie(p, feed, eps) {
    detruireVL();
    etatTransitoire = new Map();
    const deplies = new Set(); // cartes a description depliee : etat porte par le modele, pas la cellule
    catDetail.innerHTML = boutonRetour() + enteteSerie(p, feed)
      + (eps.length ? '<div class="ep-grille"></div>'
        : '<div class="empty"><div class="e-ico">🎧</div><p>' + t('ihm_ep_vide') + '</p></div>');
    lierRetour();
    const liste = catDetail.querySelector('.ep-grille');

    // Grille virtualisee PAR LIGNES : la liste virtuelle gere des lignes de
    // `cols` cartes. Le nombre de colonnes suit la largeur (re-montage au resize).
    const GAP = 20, MIN_CARTE = 280;
    let cols = 1;
    const colonnesPour = (w) => Math.max(1, Math.floor((w + GAP) / (MIN_CARTE + GAP)));
    const invaliderEp = (i) => { if (vlActive && i >= 0) vlActive.invalider(Math.floor(i / cols)); };
    const carteDe = (i) => (liste ? liste.querySelector('.ep-card[data-i="' + i + '"]') : null);
    // Lecteur unique de la serie (cle = index d'episode) : la lecture survit au
    // recyclage des cartes par la liste virtuelle.
    const lecteur = creerLecteur({
      carteDe, invalider: invaliderEp,
      onErreur: (i) => afficheMsgCat(eps[i].title + ' : ' + t('ihm_player_erreur')),
    });

    // Carte de l'episode i. Indicateur porte par `etatTransitoire` (ajout en
    // cours) sinon l'etat catalogue ; progression lue sur le lecteur unique.
    const carte = (i) => {
      const e = eps[i];
      const etat = etatTransitoire.get(e.uuid) || etatUUID(e.uuid);
      const actif = lecteur.actif(i);
      const ouvert = deplies.has(i);
      const src = e.image ? escAttr(imgCat(e.image)) : '';
      // Image entiere ("contain") sur un fond flou d'elle-meme : les vignettes
      // carrees (iTunes) ne sont pas rognees dans le cadre 16:9 (Radio France).
      const vis = e.image
        ? '<img class="fond" loading="lazy" decoding="async" src="' + src + '" alt="">'
          + '<img class="net" loading="lazy" decoding="async" src="' + src + '" alt="">'
        : '<span class="ph">🎧</span>';
      const fav = estFavori(e.uuid) ? '<span class="ep-fav" title="' + escAttr(t('ihm_fav_titre')) + '">♥</span>' : '';
      const duree = e.duration ? '<span class="ep-duree">' + fmtTemps(e.duration) + '</span>' : '';
      const play = lecteur.bouton(i, !!e.audioSrc);
      const progres = lecteur.progres(i, e.duration);
      const desc = e.description ? esc(e.description) : '<span class="muted">' + t('ihm_ep_nodesc') + '</span>';
      return '<article class="ep-card' + (actif ? ' joue' : '') + (ouvert ? ' ouvert' : '') + (e.audioSrc ? '' : ' sans-audio') + '"'
        + ' data-i="' + i + '" data-ep-uuid="' + escAttr(e.uuid) + '">'
        + '<div class="ep-vis-wrap"><div class="ep-vis">' + vis + fav + duree + '</div>' + play + '</div>'
        + '<button class="ep-txt" type="button" aria-expanded="' + ouvert + '"><b>' + esc(e.title) + '</b>'
        + '<span class="ep-date">' + esc(datePub(e.published)) + '</span><span class="ep-desc">' + desc + '</span></button>'
        + progres
        + '<div class="ep-pied">' + indicateurEp(etat, i, estModifiee(e.uuid)) + '</div></article>';
    };
    const rendreLigne = (el, r) => {
      el.classList.add('ep-ligne');
      el.style.gridTemplateColumns = 'repeat(' + cols + ',minmax(0,1fr))';
      let h = '';
      for (let i = r * cols; i < Math.min(eps.length, (r + 1) * cols); i++) h += carte(i);
      el.innerHTML = h;
    };

    const onEpAdd = async (btn) => {
      const ep = eps[+btn.getAttribute('data-ep')];
      btn.disabled = true; btn.classList.add('loading'); btn.innerHTML = '<span class="mini-spin" aria-label="' + t('ihm_add_encours') + '"></span>';
      try {
        const r = await ajouterEpisode(p, ep, btn);
        if (r && r.annule) { btn.disabled = false; btn.classList.remove('loading'); btn.textContent = t('ihm_add'); return; }
        if (r && !r.ok) { afficheMsgCat(ep.title + ' : ' + msgErreur(r.message || t('ihm_add_echec'))); btn.disabled = false; btn.classList.remove('loading'); btn.classList.add('err'); btn.textContent = t('ihm_add'); return; }
        await majCellule(ep.uuid); // rafraichit la seule cellule (garde les accordeons ouverts)
      } catch (e) {
        afficheMsgCat(ep.title + ' : ' + msgErreur(e));
        btn.disabled = false; btn.classList.remove('loading'); btn.classList.add('err'); btn.textContent = t('ihm_add');
      }
    };

    // Suppression / annulation : agit sur le travail puis re-rend la cellule.
    const idxDe = (el) => { const c = el.closest('.ep-card'); return c ? +c.dataset.i : -1; };
    const epDe = (btn) => { const i = idxDe(btn); return i >= 0 ? eps[i] : null; };
    const majCellule = async (uuid) => {
      await chargerEtats();
      etatTransitoire.delete(uuid);
      invaliderEp(eps.findIndex((e) => e.uuid === uuid));
    };
    const onEpSuppr = async (btn) => { const ep = epDe(btn); if (!ep) return; btn.disabled = true; try { await supprimerEpisode(ep.uuid); await majCellule(ep.uuid); } catch (e) { afficheMsgCat(msgErreur(e)); } };
    const onEpUndo = async (btn) => { const ep = epDe(btn); if (!ep) return; btn.disabled = true; try { await annulerSuppression(ep.uuid); await majCellule(ep.uuid); } catch (e) { afficheMsgCat(msgErreur(e)); } };

    // Delegation : un seul listener pour toute la liste (cellules recyclees).
    if (liste) liste.addEventListener('click', (ev) => {
      const add = ev.target.closest('.ep-add');
      if (add) { ev.stopPropagation(); onEpAdd(add); return; }
      const del = ev.target.closest('.ep-del');
      if (del) { ev.stopPropagation(); onEpSuppr(del); return; }
      const undo = ev.target.closest('.ep-undo');
      if (undo) { ev.stopPropagation(); onEpUndo(undo); return; }
      const pl = ev.target.closest('.ep-play');
      if (pl) { const i = idxDe(pl); if (i >= 0) lecteur.basculer(i, urlAudio(eps[i].audioSrc)); return; }
      const bar = ev.target.closest('.track-bar');
      if (bar) { lecteur.chercher(bar, ev.clientX); return; }
      const txt = ev.target.closest('.ep-txt');
      if (!txt) return;
      const i = idxDe(txt); if (i < 0) return;
      if (deplies.has(i)) deplies.delete(i); else deplies.add(i);
      invaliderEp(i); // re-rend + remesure la ligne
    });
    if (liste) liste.addEventListener('keydown', (ev) => lecteur.clavier(ev));

    // (Re)monte la grille pour la largeur courante. Hauteur d'une ligne au repos
    // (uniforme : titre, date et description ont une hauteur reservee) mesuree
    // sur un echantillon reel ; les lignes plus hautes (description depliee,
    // lecture en cours) sont mesurees au montage.
    const monterGrille = () => {
      if (vlActive) { vlActive.detruire(); vlActive = null; }
      cols = colonnesPour(liste.clientWidth);
      let hEstim = 420;
      const ech = document.createElement('div');
      ech.style.cssText = 'visibility:hidden;position:absolute;left:0;right:0';
      rendreLigne(ech, 0); liste.appendChild(ech);
      if (ech.offsetHeight > 0) hEstim = ech.offsetHeight;
      ech.remove();
      vlActive = creerListeVirtuelle({ hote: liste, nombre: Math.ceil(eps.length / cols), hauteurEstimee: hEstim, gap: GAP, rendre: rendreLigne });
    };
    let tResize = 0;
    const surResize = () => {
      clearTimeout(tResize);
      tResize = setTimeout(() => { if (liste && colonnesPour(liste.clientWidth) !== cols) monterGrille(); }, 120);
    };
    if (eps.length) {
      monterGrille();
      window.addEventListener('resize', surResize);
    }
    // Liberation a la fermeture du detail : lecteur coupe, ecouteur retire.
    nettoyageDetail = () => {
      window.removeEventListener('resize', surResize);
      clearTimeout(tResize);
      lecteur.detruire();
    };
    // Ajout de la serie entiere (avancement global + par episode), ou de ce qu'il
    // en manque : le bouton annonce combien d'histoires seront telechargees, et
    // permet d'arreter en cours de route.
    const bs = catDetail.querySelector('[data-serie-add]');
    const aAjouter = () => eps.filter((e) => e.audioSrc && !['boite', 'ajout', 'suppr'].includes(etatUUID(e.uuid)));
    let ajoutSerie = null; // { arret } pendant l'ajout
    majBoutonSerie = () => {
      if (!bs || ajoutSerie) return;
      const n = aAjouter().length;
      bs.classList.toggle('suivie', !n);
      bs.disabled = !n;
      bs.textContent = n ? t('ihm_serie_ajouter', { n }) : t('ihm_serie_complete');
    };
    majBoutonSerie();
    const gen = genDetail;
    if (bs) bs.addEventListener('click', async () => {
      if (ajoutSerie) { ajoutSerie.arret = true; bs.disabled = true; bs.textContent = t('ihm_serie_arret'); return; }
      const aFaire = aAjouter();
      if (!aFaire.length) return;
      ajoutSerie = { arret: false };
      bs.classList.add('loading');
      const finir = () => { ajoutSerie = null; bs.classList.remove('loading'); majBoutonSerie(); };
      let message = '';
      let ajoutCommence = false;
      try {
        const cat = await categoriePourSerie(p, bs);
        if (cat === null) { finir(); return; }
        const mac = box().mac;
        debutAjout(); // l'ajout est le seul ecrivain du travail (voir ajoutEnCours)
        ajoutCommence = true;
        if (p.uuid) await TelechargerImageSerie(p.uuid, p.image);
        const catUUID = cat === true ? null : cat;
        // Tout en attente de telechargement d'emblee.
        aFaire.forEach((ep) => majIndicateurEp(ep.uuid, 'attente'));
        // Insertion et persistance par lot, via modifierTravail (ecritures
        // serielles ; la vue et les compteurs suivent a chaque lot).
        const bloques = [];
        let faits = 0;
        const majBtn = () => { if (!ajoutSerie.arret) bs.textContent = t('ihm_serie_encours', { i: faits, n: aFaire.length }); };
        majBtn();
        for (let d = 0; d < aFaire.length && !ajoutSerie.arret; d += LOT_TELECHARGEMENT) {
          const lot = aFaire.slice(d, d + LOT_TELECHARGEMENT);
          const echecs = new Set(); // de CE lot : un nouvel essai repart de zero
          // Telechargements du lot en parallele (la partie lente : reseau). Chaque
          // echec est isole : il ne doit jamais interrompre l'ajout des autres.
          await Promise.all(lot.map(async (ep) => {
            majIndicateurEp(ep.uuid, 'load');
            let r;
            try { r = await TelechargerEpisode(ep.uuid, ep.audioSrc, ep.image || p.image); } catch (e) { r = { ok: false, message: e }; }
            if (!r.ok) { bloques.push({ titre: ep.title, message: msgErreur(r.message) }); majIndicateurEp(ep.uuid, 'err'); echecs.add(ep.uuid); }
            faits++; majBtn();
          }));
          // Insertion des episodes telecharges, puis persistance du lot.
          const ok = lot.filter((ep) => !echecs.has(ep.uuid));
          if (ok.length) await modifierTravail(mac, (a) => { ok.forEach((ep) => insererEpisode(a, p, ep, catUUID)); });
          ok.forEach((ep) => majIndicateurEp(ep.uuid, 'ajout'));
        }
        await chargerEtats();
        if (bloques.length) {
          const noms = bloques.slice(0, 5).map((b) => b.titre).join(', ') + (bloques.length > 5 ? '…' : '');
          message = t('ihm_serie_bloques', { n: bloques.length }) + ' : ' + noms + '. ' + bloques[0].message;
        }
      } catch (e) { message = msgErreur(e); }
      finally { if (ajoutCommence) finAjout(); }
      ajoutSerie = null;
      if (gen !== genDetail) { // l'utilisateur est ailleurs : ne pas lui imposer cette serie
        if (message) annonce(p.title + ' : ' + message, 'err');
        return;
      }
      afficherDetailSerie(p, feed, eps);
      if (message) afficheMsgCat(message); // APRES le rendu, qui efface la zone
    });
  }

  q('#srcSeg').addEventListener('click', function (e) {
    const b = e.target.closest('button'); if (!b) return;
    curSrc = b.getAttribute('data-src');
    this.querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', x === b));
    rafraichirCatalogue();
  });
  const searchClear = q('#searchClear');
  function majSearchClear() { if (searchClear) searchClear.hidden = !searchInput.value; }
  searchInput.addEventListener('input', () => { majSearchClear(); clearTimeout(searchTimer); searchTimer = setTimeout(rafraichirCatalogue, 400); });
  if (searchClear) searchClear.addEventListener('click', () => { searchInput.value = ''; majSearchClear(); searchInput.focus(); rafraichirCatalogue(); });

  function gotoSeries(s) {
    if (!s) return;
    curSrc = s.src;
    q('#srcSeg').querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', x.getAttribute('data-src') === curSrc));
    searchInput.value = s.t;   // le titre de démo devient le terme de recherche réel
    majSearchClear();
    show('catalogue');
    rafraichirCatalogue();
  }

  // ---- Navigation onglets ----
  const tabs = app.querySelectorAll('.tab');
  function show(view) {
    app.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === view));
    tabs.forEach((tb) => {
      const actif = tb.getAttribute('data-view') === view;
      tb.setAttribute('aria-selected', actif);
      tb.tabIndex = actif ? 0 : -1; // un seul onglet dans l'ordre de tabulation, fleches entre eux
    });
    window.scrollTo({ top: 0, behavior: 'auto' });
    // Chargement paresseux du catalogue (nécessite Internet) à la 1re ouverture.
    if (view === 'catalogue' && !catInit) rafraichirCatalogue();
    // Chargement paresseux de l'arbre de la boîte à la 1re ouverture.
    if (view === 'boite') { chargerArbre(); majEtatBoutons(); majPanneauRetrait(); }
    if (view === 'accueil') rafraichirEcoutes(); // lecture locale, sans reseau
    if (view !== 'histoires') lecteurPerso.arreter(); // pas de lecture "fantome" hors de la vue
    // Mes histoires : rechargement a chaque ouverture (liste courte, toujours fraiche).
    if (view === 'histoires') chargerPerso();
  }
  tabs.forEach((tb, i) => {
    const vue = tb.getAttribute('data-view');
    tb.id = 'onglet-' + vue; tb.setAttribute('aria-controls', vue); tb.tabIndex = i ? -1 : 0;
    q('#' + vue).setAttribute('aria-labelledby', tb.id);
    tb.addEventListener('click', () => show(vue));
    tb.addEventListener('keydown', (e) => {
      const n = tabs.length;
      const j = { ArrowRight: (i + 1) % n, ArrowLeft: (i - 1 + n) % n, Home: 0, End: n - 1 }[e.key];
      if (j === undefined) return;
      e.preventDefault(); show(tabs[j].getAttribute('data-view')); tabs[j].focus();
    });
  });

  // ---- Mes histoires (bibliotheque perso) ----
  let persoBusy = false;
  let persoProgres = ''; // avancement de l'import en cours
  let persoStop = ''; // bouton « Arrêter » de l'import : '' (cache), 'possible' ou 'demande'
  let persoBilan = ''; // resultat du dernier import, efface au changement de dossier
  let persoRelecture = false; // liste en cours de relecture pendant un import
  let persoDossiers = [];
  // Vue courante ; l'affichage et le tri sont retenus d'un lancement a l'autre.
  const memoire = (cle, permis, defaut) => { try { const v = localStorage.getItem(cle); return permis.includes(v) ? v : defaut; } catch (_) { return defaut; } };
  const retenir = (cle, v) => { try { localStorage.setItem(cle, v); } catch (_) { /* pour la session */ } };
  const CLE_VUE = 'merlinus.perso.vue', CLE_TRI = 'merlinus.perso.tri';
  const persoVue = {
    recherche: '', dossier: TOUTES, filtre: 'tout',
    tri: memoire(CLE_TRI, Object.keys(TRIS), 'recent'), mode: memoire(CLE_VUE, ['cartes', 'liste'], 'cartes'),
  };
  let persoTour = 0; // deux lectures peuvent se croiser : seule la derniere demandee s'affiche
  async function chargerPerso() {
    const tour = ++persoTour;
    let liste = [], dossiers = [];
    const erreurs = [];
    try { liste = (await ListerHistoiresPerso()) || []; } catch (e) { erreurs.push(msgErreur(e)); }
    try { dossiers = (await ListerDossiersPerso()) || []; } catch (e) { erreurs.push(msgErreur(e)); }
    try { await chargerEtats(); } catch (_) { /* etats de la boite active, best-effort */ }
    if (tour !== persoTour) return;
    persoListe = liste;
    persoDossiers = ordonner(dossiers);
    renderPerso();
    if (erreurs.length) msgPerso(erreurs.join('\n')); // registre illisible : le dire, plutot qu'une liste vide
  }
  // Message de la vue "Mes histoires", dans cette vue (#syncMsg est sur un autre onglet).
  function msgPerso(txt) { const m = q('#persoMsg'); m.hidden = !txt; m.textContent = txt || ''; }
  // Ligne d'etat vis-a-vis de l'arbre : badge d'etat + bouton d'action sur la
  // MEME ligne (meme motif que les episodes du catalogue, .ep-badge/.ep-del...).
  // Non dans l'arbre -> bouton "Ajouter". Sinon badge + retrait / annulation.
  function ligneArbrePerso(etat, modif) {
    const rem = '<button class="ep-del" data-act="arbre-rem" title="' + escAttr(t('ihm_perso_arbre_rem')) + '" aria-label="' + escAttr(t('ihm_perso_arbre_rem')) + '">' + icone('trash-2') + '</button>';
    const undo = '<button class="ep-undo" data-act="arbre-undo" title="' + escAttr(t('ihm_perso_arbre_undo')) + '" aria-label="' + escAttr(t('ihm_perso_arbre_undo')) + '">' + icone('undo-2') + '</button>';
    const ligne = (inner) => '<span class="ep-ind">' + inner + '</span>';
    if (etat === 'boite') return ligne(badgeSurBoite(modif) + rem);
    if (etat === 'ajout') return ligne('<span class="ep-badge ajout">' + t('ihm_etat_ajout') + '</span>' + rem);
    if (etat === 'suppr') return ligne('<span class="ep-badge suppr">' + t('ihm_etat_suppr') + '</span>' + undo);
    return ligne('<button class="ep-add" data-act="arbre-add">' + t('ihm_add') + '</button>');
  }
  // Une histoire est rendue en carte (.ep-card) ou en ligne de tableau, avec les
  // memes commandes reperees par data-act. Les elements sont gardes tant que leur
  // HTML ne change pas : chercher ou trier ne redecode pas toutes les images.
  let persoListe = [];
  const persoCache = new Map(); // uuid -> { html, el }
  const cartePersoDe = (u) => { const c = persoCache.get(u); return c && c.el.isConnected ? c.el : null; };
  const elementPerso = (h) => {
    const html = (persoVue.mode === 'liste' ? lignePerso : cartePerso)(h, persoListe.indexOf(h));
    const deja = persoCache.get(h.uuid);
    if (deja && deja.html === html) return deja.el;
    const tpl = document.createElement('template'); tpl.innerHTML = html;
    const el = tpl.content.firstElementChild;
    persoCache.set(h.uuid, { html, el });
    return el;
  };
  const invaliderPerso = (u) => {
    const avant = cartePersoDe(u); const h = persoListe.find((x) => x.uuid === u);
    if (!avant || !h) return;
    persoCache.delete(u);
    avant.replaceWith(elementPerso(h));
    majSelection();
  };
  // Lecteur unique de la vue (cle = uuid) ; audio servi par /biblioaudio.
  const lecteurPerso = creerLecteur({
    carteDe: cartePersoDe, invalider: invaliderPerso,
    onErreur: () => msgPerso(t('ihm_player_erreur')),
  });
  function jourAjout(s) {
    if (!s) return '';
    try { return new Date(s * 1000).toLocaleDateString(lang === 'en' ? 'en-GB' : 'fr-FR', { day: 'numeric', month: 'short', year: 'numeric' }); } catch (_) { return ''; }
  }
  const dateAjoutPerso = (s) => (s ? t('ihm_perso_ajoutee', { d: jourAjout(s) }) : '');
  const caseSel = (h) => '<label class="perso-case"><input type="checkbox" data-sel aria-label="' + escAttr(t('ihm_perso_sel_un', { nom: h.titre })) + '"></label>';
  const boutonMenu = (h) => '<button class="ep-del" type="button" data-act="menu" aria-haspopup="menu" aria-label="' + escAttr(t('ihm_perso_actions', { nom: h.titre })) + '">' + icone('ellipsis-vertical') + '</button>';
  const visuelPerso = (h, i) => (h.img
    ? '<div class="ep-vis"><img class="net" loading="lazy" decoding="async" src="' + escAttr(h.img) + '" alt="">'
    : '<div class="ep-vis" style="background:' + GRADS[i % GRADS.length] + '"><span class="ph">🎙️</span>');
  const favPerso = (h) => (estFavori(h.uuid) ? '<span class="ep-fav" title="' + escAttr(t('ihm_fav_titre')) + '">♥</span>' : '');
  const metaPerso = (h) => esc((h.ext || '').toUpperCase() + (h.taille ? ' · ' + fmtOctets(h.taille) : ''));
  function cartePerso(h, i) {
    return '<article class="ep-card perso' + (lecteurPerso.actif(h.uuid) ? ' joue' : '') + '" data-uuid="' + escAttr(h.uuid) + '">'
      + '<div class="ep-vis-wrap">' + visuelPerso(h, i) + favPerso(h) + (h.duree ? '<span class="ep-duree">' + fmtTemps(h.duree) + '</span>' : '') + '</div>'
      + caseSel(h) + lecteurPerso.bouton(h.uuid, true) + '</div>'
      + '<div class="ep-txt" title="' + escAttr(h.titre + '\n' + dateAjoutPerso(h.ajout)) + '"><b>' + esc(h.titre) + '</b></div>'
      + lecteurPerso.progres(h.uuid, h.duree)
      + '<div class="ep-pied">' + ligneArbrePerso(etatUUID(h.uuid), estModifiee(h.uuid)) + boutonMenu(h) + '</div></article>';
  }
  function lignePerso(h, i) {
    return '<tr class="perso-ligne' + (lecteurPerso.actif(h.uuid) ? ' joue' : '') + '" data-uuid="' + escAttr(h.uuid) + '"><td>' + caseSel(h) + '</td>'
      + '<td><div class="perso-nom">' + lecteurPerso.bouton(h.uuid, true) + visuelPerso(h, i) + '</div>'
        + '<div class="ep-txt"><b title="' + escAttr(h.titre) + '">' + esc(h.titre) + '</b>' + lecteurPerso.progres(h.uuid, h.duree) + '</div>' + favPerso(h) + '</div></td>'
      + '<td class="num">' + (h.duree ? fmtTemps(h.duree) : '') + '</td><td class="num att">' + metaPerso(h) + '</td>'
      + '<td class="att">' + esc(jourAjout(h.ajout)) + '</td>'
      + '<td><div class="ep-pied">' + ligneArbrePerso(etatUUID(h.uuid), estModifiee(h.uuid)) + boutonMenu(h) + '</div></td></tr>';
  }

  // Selection : toujours une partie de ce qui est affiche, pour qu'une action
  // groupee ne touche jamais une histoire que l'on ne voit pas.
  const persoSel = new Set();
  let persoVisibles = [];
  let dernierCoche = ''; // depart d'une selection avec Maj
  const choisies = () => persoVisibles.filter((h) => persoSel.has(h.uuid));
  function majSelection() {
    for (const h of persoVisibles) {
      const el = cartePersoDe(h.uuid); if (!el) continue;
      const oui = persoSel.has(h.uuid);
      el.classList.toggle('choisie', oui);
      el.querySelector('[data-sel]').checked = oui;
    }
    const n = choisies().length;
    const tout = q('#persoTout');
    if (tout) { tout.checked = n > 0 && n === persoVisibles.length; tout.indeterminate = n > 0 && n < persoVisibles.length; }
    const bar = q('#persoSel'); bar.hidden = !n;
    if (!n) { bar.innerHTML = ''; return; }
    const l = choisies();
    const btn = (act, ico, cle, actif) => '<button type="button" data-lot="' + act + '"' + (actif ? '' : ' disabled') + '>' + icone(ico) + t(cle) + '</button>';
    bar.innerHTML = '<b>' + plur(n, 'ihm_perso_sel_nb_un', 'ihm_perso_sel_nb_n') + '</b>'
      + btn('tout', 'list-checks', 'ihm_perso_sel_tout', n < persoVisibles.length)
      + btn('ranger', 'folder', 'ihm_perso_ranger', true)
      + btn('images', 'image-down', 'chimg_menu_n', true)
      + btn('ajouter', 'plus', 'ihm_perso_sel_ajouter', l.some((h) => etatUUID(h.uuid) === ''))
      + btn('retirer', 'undo-2', 'ihm_perso_sel_retirer', l.some((h) => ['boite', 'ajout'].includes(etatUUID(h.uuid))))
      + btn('suppr', 'trash-2', 'ihm_perso_suppr', l.some((h) => !h.referencee))
      + '<button type="button" class="rond" data-lot="vider" aria-label="' + escAttr(t('ihm_perso_sel_vider')) + '">' + icone('x') + '</button>';
  }

  // Dossiers (colonne de gauche). persoForm : champ de nom ouvert, ou null.
  let persoForm = null; // { id } renommer, { parent } creer
  const nomDossier = (d) => (d === TOUTES ? t('ihm_dossier_toutes') : d === A_RANGER ? t('ihm_dossier_aranger') : (persoDossiers.find((x) => x.id === d) || {}).nom || '');
  const nbDossier = (id) => persoListe.filter((h) => dansDossier(h, id, persoDossiers)).length;
  function renderDossiers() {
    const hote = q('#persoDossiers');
    if (persoForm && document.activeElement && document.activeElement.matches('.dos-form input')) { // saisie en cours : ne pas l'effacer, seulement recompter
      hote.querySelectorAll('[data-dos]').forEach((b) => { b.querySelector('.dos-nb').textContent = nbDossier(b.dataset.dos); });
      return;
    }
    const courant = persoDossiers.find((d) => d.id === persoVue.dossier);
    const ligne = (id, ico, sous) => '<button type="button" class="dos' + (sous ? ' sous' : '') + '" data-dos="' + escAttr(id) + '" aria-pressed="' + (!persoVue.recherche && persoVue.dossier === id) + '">'
      + icone(ico) + '<span class="dos-nom">' + esc(nomDossier(id)) + '</span><span class="dos-nb">' + nbDossier(id) + '</span></button>';
    let bas;
    if (persoForm) {
      const titre = persoForm.id ? t('ihm_dossier_renommer') : persoForm.parent ? t('ihm_dossier_nouveau_sous_de', { nom: nomDossier(persoForm.parent) }) : t('ihm_dossier_nouveau');
      bas = '<form class="dos-form"><label>' + esc(titre) + '<input type="text" maxlength="63" value="' + escAttr(persoForm.id ? nomDossier(persoForm.id) : '') + '"></label>'
        + '<div><button type="submit" class="ok">' + t(persoForm.id ? 'ihm_dossier_ok' : 'ihm_dossier_creer') + '</button><button type="button" data-annuler>' + t('ihm_cancel') + '</button></div></form>';
    } else {
      bas = '<button type="button" class="dos neuf" data-neuf="">' + icone('folder-plus') + t('ihm_dossier_nouveau') + '</button>'
        + (courant && !courant.parent ? '<button type="button" class="dos neuf" data-neuf="' + escAttr(courant.id) + '">' + icone('folder-plus') + t('ihm_dossier_nouveau_sous') + '</button>' : '');
    }
    hote.innerHTML = ligne(TOUTES, 'library') + persoDossiers.map((d) => ligne(d.id, 'folder', !!d.parent)).join('') + ligne(A_RANGER, 'inbox')
      + bas + '<p>' + t('ihm_dossier_note') + '</p>';
  }
  function ouvrirForm(f) {
    persoForm = f; renderDossiers();
    const inp = q('#persoDossiers input'); if (inp) { inp.focus(); inp.select(); }
  }
  const fermerForm = () => { persoForm = null; if (q('#persoDossiers').contains(document.activeElement)) document.activeElement.blur(); };
  async function validerForm(nom) {
    const f = persoForm; if (!f) return;
    msgPerso('');
    try {
      if (f.id) await RenommerDossierPerso(f.id, nom);
      else { const id = await CreerDossierPerso(nom, f.parent); allerDossier(id); }
    } catch (e) { msgPerso(msgErreur(e)); return; } // le champ reste ouvert, pour corriger
    fermerForm();
    await chargerPerso();
  }
  function allerDossier(id) {
    persoVue.dossier = id; persoVue.filtre = 'tout'; persoBilan = '';
    persoVue.recherche = ''; q('#persoCherche').value = '';
    persoSel.clear();
  }
  // choisirDossier : id du dossier choisi, ou null si annule.
  const choisirDossier = (ancre) => ouvrirMenu(racine, ancre, {
    titre: t('ihm_perso_ranger'),
    items: [...persoDossiers.map((d) => ({ id: d.id, nom: d.nom, icone: 'folder', retrait: !!d.parent })), { id: A_RANGER, nom: t('ihm_dossier_aucun'), icone: 'inbox' }],
  });
  async function rangerPerso(hs, ancre) {
    const id = await choisirDossier(ancre);
    if (id === null) return;
    try { await RangerHistoiresPerso(hs.map((h) => h.uuid), id); persoSel.clear(); } catch (e) { msgPerso(msgErreur(e)); return; }
    await chargerPerso();
  }
  async function supprimerDossier(id) {
    const ok = await confirmer(racine, { titre: t('ihm_dossier_suppr_titre', { nom: nomDossier(id) }), texte: t('ihm_dossier_suppr_texte'), valider: t('ihm_perso_suppr') });
    if (!ok) return;
    const parent = (persoDossiers.find((d) => d.id === id) || {}).parent;
    try { await SupprimerDossierPerso(id); } catch (e) { msgPerso(msgErreur(e)); return; }
    allerDossier(parent || TOUTES);
    await chargerPerso();
  }

  function renderPerso() {
    const wrap = q('#persoWrap');
    if (persoVue.dossier !== TOUTES && persoVue.dossier !== A_RANGER && !persoDossiers.some((d) => d.id === persoVue.dossier)) persoVue.dossier = TOUTES;
    const { visibles, nombres } = selectionner(persoListe, { ...persoVue, dossiers: persoDossiers }, (u) => (estModifiee(u) ? 'modif' : etatUUID(u)));
    persoVisibles = visibles;
    const vus = new Set(visibles.map((h) => h.uuid));
    for (const u of persoSel) if (!vus.has(u)) persoSel.delete(u);
    const connus = new Set(persoListe.map((h) => h.uuid));
    for (const u of persoCache.keys()) if (!connus.has(u)) persoCache.delete(u);

    renderDossiers();
    const courant = persoDossiers.some((d) => d.id === persoVue.dossier);
    q('#persoTitre').textContent = persoVue.recherche ? t('ihm_perso_resultats') : nomDossier(persoVue.dossier);
    q('#persoNb').textContent = plur(visibles.length, 'ihm_perso_nb_un', 'ihm_perso_nb_n');
    q('#persoDosMenu').hidden = !courant || !!persoVue.recherche;
    q('#persoChercheVide').hidden = !persoVue.recherche;
    q('#persoTri').value = persoVue.tri;
    q('#persoVue').querySelectorAll('[data-vue]').forEach((b) => b.setAttribute('aria-pressed', b.dataset.vue === persoVue.mode));
    q('#persoFiltres').innerHTML = Object.keys(FILTRES).map((f) => '<button type="button" class="puce" data-filtre="' + f + '" aria-pressed="' + (f === persoVue.filtre) + '">'
      + t('ihm_perso_filtre_' + f) + '<span>' + nombres[f] + '</span></button>').join('');
    q('#persoFiltres').hidden = q('#persoDepot').hidden = !persoListe.length; // bibliotheque vide : grande zone d'import a la place
    q('#persoDepot span').textContent = courant ? t('ihm_perso_depot_dans', { nom: nomDossier(persoVue.dossier) }) : t('ihm_perso_depot');
    q('#persoVoile').textContent = courant ? t('ihm_perso_deposer_dans', { nom: nomDossier(persoVue.dossier) }) : t('ihm_perso_deposer');
    majImport();

    if (!visibles.length) {
      wrap.innerHTML = !persoListe.length
        ? '<button class="dropzone" type="button" data-import' + (persoBusy ? ' disabled' : '') + '><span class="di">＋</span><span>' + t('ihm_perso_import') + '</span><small>' + t('ihm_perso_import_sub') + '</small></button>'
        : '<div class="empty"><h3>' + t(persoVue.recherche || persoVue.filtre !== 'tout' ? 'ihm_perso_rien' : 'ihm_dossier_vide') + '</h3><p>'
          + t(persoVue.recherche || persoVue.filtre !== 'tout' ? 'ihm_perso_rien_p' : 'ihm_dossier_vide_p') + '</p></div>';
    } else if (persoVue.mode === 'liste') {
      const th = (cle, cls) => '<th scope="col"' + (cls ? ' class="' + cls + '"' : '') + '>' + t(cle) + '</th>';
      wrap.innerHTML = '<table class="perso-table"><thead><tr><th scope="col"><label class="perso-case"><input type="checkbox" id="persoTout" aria-label="' + escAttr(t('ihm_perso_sel_tout')) + '"></label></th>'
        + th('ihm_perso_col_titre') + th('ihm_perso_col_duree', 'num') + th('ihm_perso_col_taille', 'num') + th('ihm_perso_col_ajout') + th('ihm_perso_col_boite') + '</tr></thead><tbody></tbody></table>';
      wrap.querySelector('tbody').replaceChildren(...visibles.map(elementPerso));
    } else {
      wrap.innerHTML = '<div class="perso-grille"></div>';
      wrap.firstElementChild.replaceChildren(...visibles.map(elementPerso));
    }
    majSelection();
  }

  // ---- Commandes de la vue (les elements fixes ne sont branches qu'une fois) ----
  {
    const wrap = q('#persoWrap'), champ = q('#persoCherche');
    const chercher = () => { persoVue.recherche = champ.value.trim(); renderPerso(); };
    champ.addEventListener('input', chercher);
    q('#persoChercheVide').addEventListener('click', () => { champ.value = ''; chercher(); champ.focus(); });
    q('#persoTri').addEventListener('change', (e) => { persoVue.tri = e.target.value; retenir(CLE_TRI, persoVue.tri); renderPerso(); });
    q('#persoVue').addEventListener('click', (e) => {
      const b = e.target.closest('[data-vue]'); if (!b || b.dataset.vue === persoVue.mode) return;
      persoVue.mode = b.dataset.vue; retenir(CLE_VUE, persoVue.mode); renderPerso();
    });
    q('#persoFiltres').addEventListener('click', (e) => {
      const b = e.target.closest('[data-filtre]'); if (!b) return;
      persoVue.filtre = b.dataset.filtre; renderPerso();
      q('#persoFiltres [data-filtre="' + persoVue.filtre + '"]').focus();
    });
    for (const id of ['#importBtn', '#persoDepot']) q(id).addEventListener('click', () => importerPerso());
    q('#persoStop').addEventListener('click', () => { persoStop = 'demande'; majImport(); ArreterImport(); });

    const col = q('#persoDossiers');
    col.addEventListener('click', (e) => {
      const neuf = e.target.closest('[data-neuf]'), dos = e.target.closest('[data-dos]');
      if (neuf) ouvrirForm({ parent: neuf.dataset.neuf });
      else if (e.target.closest('[data-annuler]')) { fermerForm(); renderDossiers(); }
      else if (dos) {
        fermerForm(); msgPerso(''); allerDossier(dos.dataset.dos); renderPerso();
        const actif = col.querySelector('[aria-pressed="true"]'); if (actif) actif.focus({ preventScroll: true });
      }
    });
    col.addEventListener('submit', (e) => { e.preventDefault(); validerForm(e.target.querySelector('input').value); });
    col.addEventListener('keydown', (e) => { if (e.key === 'Escape' && persoForm) { e.preventDefault(); fermerForm(); renderDossiers(); } });
    q('#persoDosMenu').addEventListener('click', async (e) => {
      const id = persoVue.dossier;
      const a = await ouvrirMenu(racine, e.currentTarget, { items: [
        { id: 'renom', nom: t('ihm_dossier_renommer'), icone: 'pencil' },
        { id: 'suppr', nom: t('ihm_dossier_suppr'), icone: 'trash-2', danger: true }] });
      if (a === 'renom') ouvrirForm({ id });
      else if (a === 'suppr') supprimerDossier(id);
    });

    // Maj : toute la plage depuis la derniere histoire cochee.
    const cocher = (h, oui, plage) => {
      const i = persoVisibles.indexOf(h), j = plage ? persoVisibles.findIndex((x) => x.uuid === dernierCoche) : -1;
      for (const x of j < 0 ? [h] : persoVisibles.slice(Math.min(i, j), Math.max(i, j) + 1)) { if (oui) persoSel.add(x.uuid); else persoSel.delete(x.uuid); }
      dernierCoche = h.uuid;
      majSelection();
    };
    // Ctrl (Cmd sur Mac) ou Maj + clic n'importe ou sur une histoire la
    // selectionne, boutons compris. La case garde son propre clic (sinon le
    // libelle compterait double), le champ de renommage aussi.
    const selDirecte = (ev) => (ev.ctrlKey || ev.metaKey || ev.shiftKey) && !!ev.target.closest('[data-uuid]') && !ev.target.closest('.perso-case, .perso-rename');
    wrap.addEventListener('mousedown', (ev) => { if (selDirecte(ev)) ev.preventDefault(); }); // pas de texte surligne
    wrap.addEventListener('click', async (ev) => {
      if (ev.target.closest('[data-import]')) { importerPerso(); return; }
      const c = ev.target.closest('[data-uuid]'); if (!c) return;
      const uuid = c.getAttribute('data-uuid');
      const h = persoListe.find((x) => x.uuid === uuid); if (!h) return;
      const coche = ev.target.closest('[data-sel]');
      if (coche) { cocher(h, coche.checked, ev.shiftKey); return; }
      if (selDirecte(ev)) { cocher(h, ev.shiftKey || !persoSel.has(uuid), ev.shiftKey); return; }
      const act = ev.target.closest('[data-act]');
      if (act && act.dataset.act !== 'menu') { ev.stopPropagation(); actionArbrePerso(h, act.dataset.act, act); return; }
      if (act) {
        const a = await ouvrirMenu(racine, act, { items: [
          { id: 'renom', nom: t('ihm_perso_renommer'), icone: 'pencil' },
          { id: 'illus', nom: t('ihm_perso_illustrer'), icone: 'image' },
          { id: 'images', nom: t('chimg_menu_un'), icone: 'image-down' },
          { id: 'ranger', nom: t('ihm_perso_ranger'), icone: 'folder' },
          { id: 'suppr', nom: t('ihm_perso_suppr'), icone: 'trash-2', danger: true, inactif: h.referencee, aide: h.referencee ? t('ihm_perso_suppr_ref') : '' }] });
        if (a === 'renom') renommerPerso(h, cartePersoDe(uuid));
        else if (a === 'illus') illustrerPerso(h);
        else if (a === 'images') chercherImagesPerso([h]);
        else if (a === 'ranger') rangerPerso([h], act);
        else if (a === 'suppr') supprimerPerso([h]);
        return;
      }
      if (ev.target.closest('.ep-play')) { lecteurPerso.basculer(uuid, 'biblioaudio/' + encodeURIComponent(uuid)); return; }
      const bar = ev.target.closest('.track-bar');
      if (bar) lecteurPerso.chercher(bar, ev.clientX);
    });
    wrap.addEventListener('keydown', (ev) => lecteurPerso.clavier(ev));
    wrap.addEventListener('change', (ev) => {
      if (ev.target.id !== 'persoTout') return;
      for (const h of persoVisibles) { if (ev.target.checked) persoSel.add(h.uuid); else persoSel.delete(h.uuid); }
      majSelection();
    });
    q('#persoSel').addEventListener('click', (ev) => {
      const b = ev.target.closest('[data-lot]'); if (!b) return;
      const l = choisies();
      if (b.dataset.lot === 'tout') { for (const h of persoVisibles) persoSel.add(h.uuid); majSelection(); }
      else if (b.dataset.lot === 'vider') { persoSel.clear(); majSelection(); }
      else if (b.dataset.lot === 'ranger') rangerPerso(l, b);
      else if (b.dataset.lot === 'images') chercherImagesPerso(l);
      else if (b.dataset.lot === 'ajouter') ajouterPersoArbre(l.filter((h) => etatUUID(h.uuid) === ''), b);
      else if (b.dataset.lot === 'retirer') retirerPersoArbre(l.map((h) => h.uuid)).then(finLot, (e) => msgPerso(msgErreur(e)));
      else if (b.dataset.lot === 'suppr') supprimerPerso(l);
    });
    // Barre de recherche collante, juste sous la barre du haut (hauteur variable).
    const haut = app.querySelector('.topbar');
    new ResizeObserver(() => racine.style.setProperty('--haut', haut.offsetHeight + 'px')).observe(haut);
    brancherFeedbackDrop(q('.perso-page'));
  }
  const finLot = () => { persoSel.clear(); return chargerPerso(); };
  // Renommage inline : le titre devient un champ, valide sur Entree / perte de focus.
  function renommerPerso(h, el) {
    if (!h || !el) return;
    const body = el.querySelector('.ep-txt'); const h3 = body && body.querySelector('b');
    if (!h3 || body.querySelector('.perso-rename')) return;
    persoCache.delete(h.uuid); // l'element est modifie a la main : ne pas le reprendre
    const inp = document.createElement('input');
    inp.className = 'perso-rename'; inp.type = 'text'; inp.value = h.titre || ''; inp.maxLength = 63;
    h3.replaceWith(inp); inp.focus(); inp.select();
    let fini = false;
    const valider = async (annuler) => {
      if (fini) return; fini = true;
      const val = (inp.value || '').trim();
      if (!annuler && val && val !== h.titre) { 
        try {
          await RenommerHistoirePerso(h.uuid, val);
          await propagerPerso(h.uuid, (n) => { if (n._new) n.title = val; else n._titre = val; });
        } catch (e) { msgPerso(msgErreur(e)); }
      }
      await chargerPerso();
    };
    inp.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') { e.preventDefault(); valider(false); }
      else if (e.key === 'Escape') { e.preventDefault(); valider(true); }
    });
    inp.addEventListener('blur', () => valider(false));
  }
  // Import de fichiers, par le selecteur (sans argument) ou par depot (chemins).
  // Chaque histoire apparait des qu'elle est importee, sans attendre la fin.
  const persoDepots = []; // lots deposes pendant un import : traites a la suite
  async function importerPerso(chemins, dossier = persoVue.dossier === TOUTES ? A_RANGER : persoVue.dossier) {
    if (persoBusy) { if (Array.isArray(chemins)) persoDepots.push([chemins, dossier]); return; }
    // Etat desactive affiche avec la liste deja en main : la relire ici
    // retardait l'ouverture du selecteur.
    msgPerso(''); persoBilan = '';
    persoBusy = true; majImport();
    let erreur = '', neuves = [], arrete = false;
    const connues = new Set(persoListe.map((h) => h.uuid));
    try {
      lecteurPerso.arreter(); // un re-import ecrit peut-etre le fichier en cours de lecture
      const r = Array.isArray(chemins) ? await ImporterFichiersDeposes(chemins, dossier) : await ImporterHistoirePerso(t('ihm_perso_import_dialogue'), dossier);
      neuves = (r && r.uuids) || [];
      arrete = !!(r && r.arrete);
      erreur = ((r && r.echecs) || []).map((x) => x.nom + ' : ' + msgErreur(x.erreur)).join('\n');
    } catch (e) {
      erreur = msgErreur(e);
    }
    persoBusy = false; persoProgres = ''; persoStop = '';
    if (arrete) persoDepots.length = 0; // « Arrêter » vaut aussi pour les lots en attente
    if (neuves.length && (persoVue.recherche || persoVue.filtre !== 'tout')) allerDossier(persoVue.dossier); // ils cacheraient les nouvelles
    await chargerPerso();
    if (neuves.length) montrerNeuves(new Set(neuves), connues);
    if (arrete) { persoBilan = (t('ihm_perso_import_arrete') + ' ' + persoBilan).trim(); majImport(); }
    if (erreur) msgPerso(t('ihm_perso_import_err') + '\n' + erreur);
    if (persoDepots.length) importerPerso(...persoDepots.shift());
  }
  // montrerNeuves : dit ou sont les histoires importees et les fait voir, meme
  // loin dans la liste (tri par titre).
  function montrerNeuves(uuids, connues) {
    const lots = new Map(); // une phrase par dossier, et a part celles qui etaient deja la
    for (const h of persoListe) {
      if (!uuids.has(h.uuid)) continue;
      const dos = persoDossiers.some((d) => d.id === h.dossier) ? h.dossier : A_RANGER;
      const cle = (connues.has(h.uuid) ? 'deja' : 'fait') + '|' + dos;
      lots.set(cle, (lots.get(cle) || 0) + 1);
    }
    persoBilan = [...lots].map(([cle, n]) => {
      const [quoi, dos] = cle.split('|');
      return t('ihm_perso_import_' + quoi + (n === 1 ? '_un' : '_n'), { n, nom: nomDossier(dos) });
    }).join(' ');
    majImport();
    const els = persoVisibles.filter((h) => uuids.has(h.uuid)).map((h) => cartePersoDe(h.uuid)).filter(Boolean);
    for (const el of els) { el.classList.add('neuve'); el.addEventListener('animationend', () => el.classList.remove('neuve'), { once: true }); }
    if (!els.length) return;
    const r = els[0].getBoundingClientRect();
    if (r.top < 0 || r.bottom > innerHeight) els[0].scrollIntoView({ block: 'center' });
  }
  // Avancement de l'import : bouton grise et ligne d'etat, mis a jour en place.
  function majImport() {
    q('#importBtn').disabled = q('#persoDepot').disabled = persoBusy;
    const p = q('#persoProg'); p.hidden = !persoBusy && !persoBilan;
    q('#persoProgTxt').textContent = persoBusy ? persoProgres || t('ihm_perso_import_attente') : persoBilan;
    const stop = q('#persoStop');
    stop.hidden = !persoBusy || !persoStop;
    stop.disabled = persoStop === 'demande';
    stop.textContent = t(stop.disabled ? 'ihm_perso_import_arret' : 'ihm_sync_arreter');
  }
  EventsOn('perso:progres', (p) => {
    if (!p || !persoBusy) return;
    const conversion = p.pct !== undefined; // FLAC : le meme fichier, a chaque pour cent
    persoProgres = t(conversion ? 'ihm_perso_conversion' : 'ihm_perso_import_progres', { rang: p.rang, total: p.total, nom: p.nom, pct: p.pct });
    if (!persoStop) persoStop = 'possible';
    majImport();
    if (conversion) return;
    // Le fichier precedent est termine : l'afficher (sauf renommage en cours).
    if (p.rang > 1 && !persoRelecture && !q('.perso-rename')) {
      persoRelecture = true;
      chargerPerso().finally(() => { persoRelecture = false; });
    }
  });
  // Une histoire dans l'arbre d'une boite n'est pas supprimable (garde-fou aussi
  // cote Go) : elle est laissee de cote, et la confirmation le dit.
  async function supprimerPerso(hs) {
    const l = hs.filter((h) => !h.referencee);
    if (!l.length) return;
    const gardees = hs.length - l.length;
    const ok = await confirmer(racine, {
      titre: l.length === 1 ? t('ihm_perso_suppr_titre', { nom: l[0].titre }) : t('ihm_perso_suppr_titre_n', { n: l.length }),
      texte: t(l.length === 1 ? 'ihm_perso_suppr_texte' : 'ihm_perso_suppr_texte_n') + (gardees ? ' ' + plur(gardees, 'ihm_perso_suppr_gardees_un', 'ihm_perso_suppr_gardees_n') : ''),
      valider: t('ihm_perso_suppr'),
    });
    if (!ok) return;
    msgPerso('');
    lecteurPerso.arreter(); // le fichier lu ne doit pas etre tenu ouvert (Windows)
    const erreurs = [];
    for (const h of l) {
      try { await SupprimerHistoirePerso(h.uuid); persoSel.delete(h.uuid); } catch (e) { erreurs.push(h.titre + ' : ' + msgErreur(e)); }
    }
    await chargerPerso();
    if (erreurs.length) msgPerso(erreurs.join('\n'));
  }
  async function illustrerPerso(h) {
    if (!h) return;
    const res = await ouvrirEditeurIllustration({ nom: h.titre, valeur: {}, hote: q('.ihm-root') || app });
    if (!res) return;
    try { await poserImagePerso(h.uuid, res.image); } catch (e) { msgPerso(msgErreur(e)); }
    await chargerPerso();
  }
  async function poserImagePerso(uuid, image) {
    await DefinirIllustrationPerso(uuid, image);
    // Pas encore envoyee (_new) et sans image choisie dans l'arbre : la
    // publication prendra celle de la bibliotheque.
    await propagerPerso(uuid, (n) => { if (n._new && !n._img) return false; n._img = image; delete n._gen; });
  }
  // Images trouvees sur internet, validees dans une fenetre (chercher-images.js).
  async function chercherImagesPerso(hs) {
    if (!hs.length) return;
    msgPerso('');
    const n = await ouvrirChercheImages(q('.ihm-root') || app, {
      histoires: hs,
      appliquer: async (h, url) => {
        const r = await fetch(imgCat(url, false));
        if (!r.ok) throw new Error(t('chimg_illisible'));
        await poserImagePerso(h.uuid, await reduireImage(await r.blob()));
      },
    });
    if (!n) return;
    persoSel.clear();
    await chargerPerso();
    annoncer(racine, plur(n, 'chimg_fait_un', 'chimg_fait_n'), 'ok');
  }
  // propagerPerso : reporte un changement (titre, illustration) dans l'arbre de
  // chaque boite qui a deja cette histoire ; sinon la boite gardait l'ancien.
  async function propagerPerso(uuid, appliquer) {
    for (const b of boites) {
      if (!b.mac) continue;
      await modifierTravail(b.mac, (a) => {
        let fait = false;
        const voir = (ns) => { for (const n of ns) { if (Array.isArray(n.child)) voir(n.child); else if (n.uuid === uuid && appliquer(n) !== false) fait = true; } };
        voir(a);
        return fait;
      });
    }
  }
  // Un audio pousse a la boite exige une illustration : si l'histoire n'en a pas
  // (ni cover ni picto), on en genere une par defaut avant l'ajout a l'arbre.
  async function assurerIllustrationPerso(h) {
    if (h.img) return;
    try {
      const url = await genererIllustration({ nom: h.titre, icone: ICONE_DEFAUT, couleur: COULEUR_DEFAUT });
      await DefinirIllustrationPerso(h.uuid, url);
    } catch (_) { /* le picto par defaut est un confort, pas un bloquant */ }
  }
  function actionArbrePerso(h, act, anchorEl) {
    if (act === 'arbre-add') return ajouterPersoArbre([h], anchorEl);
    if (act === 'arbre-rem') return retirerPersoArbre([h.uuid]).then(chargerPerso);
    if (act === 'arbre-undo') return annulerSuppression(h.uuid).then(chargerPerso, (e) => msgPerso(msgErreur(e)));
  }
  // Insere des histoires perso comme feuilles audio DIRECTEMENT sous une categorie
  // choisie (comme le catalogue demande sa categorie). Le media est deja en
  // bibliotheque : aucun telechargement.
  async function ajouterPersoArbre(hs, anchorEl) {
    const mac = box().mac; if (!mac || !hs.length) return;
    let cats;
    try { cats = await categoriesBoite(mac); } catch (e) { msgPerso(msgErreur(e)); return; }
    const catUUID = await choisirCategorie(cats, anchorEl);
    if (!catUUID) return; // annule
    for (const h of hs) await assurerIllustrationPerso(h);
    const fait = await editer(mac, (a) => {
      const cat = a.find((c) => c.uuid === catUUID);
      if (!cat) return false;
      if (!Array.isArray(cat.child)) cat.child = [];
      for (const h of hs) {
        if (!cat.child.some((x) => x.uuid === h.uuid)) {
          cat.child.push({ uuid: h.uuid, title: h.titre, add_time: Math.floor(Date.now() / 1000), _new: true });
        }
      }
    });
    if (!fait) return;
    await finLot();
  }
  // Retrait de feuilles perso (1 niveau : directement sous une categorie).
  // _new -> retrait immediat ; deja sur la boite -> marquee _rem (a supprimer).
  async function retirerPersoArbre(uuids) {
    const mac = box().mac; if (!mac) return false;
    return editer(mac, (a) => {
      let fait = false;
      for (const cat of a) {
        if (!Array.isArray(cat.child)) continue;
        for (let i = cat.child.length - 1; i >= 0; i--) {
          const n = cat.child[i];
          if (n._rem || Array.isArray(n.child) || !uuids.includes(n.uuid)) continue;
          if (n._new || cat._new) cat.child.splice(i, 1);
          else n._rem = true;
          fait = true;
        }
      }
      return fait;
    });
  }
  // Fichiers laches sur la zone perso. Sous Windows, seul ce OnFileDrop COTE
  // JAVASCRIPT installe les ecouteurs qui resolvent les chemins (celui du Go
  // n'etait donc jamais appele). Ne se declenche que sur un element marque
  // --wails-drop-target: drop (.perso-page, toute la vue).
  OnFileDrop((_x, _y, chemins) => { if (chemins && chemins.length) importerPerso(chemins); }, true);
  // Retour visuel du survol d'un fichier, sur la zone de depot reelle. Compteur
  // enter/leave pour ignorer le bouillonnement sur les enfants.
  function brancherFeedbackDrop(zone) {
    let n = 0;
    zone.addEventListener('dragenter', (e) => { if (!e.dataTransfer || !e.dataTransfer.types.includes('Files')) return; e.preventDefault(); n++; zone.classList.add('drop-actif'); });
    zone.addEventListener('dragover', (e) => { e.preventDefault(); });
    zone.addEventListener('dragleave', () => { n = Math.max(0, n - 1); if (!n) zone.classList.remove('drop-actif'); });
    zone.addEventListener('drop', (e) => { e.preventDefault(); n = 0; zone.classList.remove('drop-actif'); });
  }

  // ---- Synchro (retour visuel seulement, pas de metier) ----
  const syncMsg = q('#syncMsg');
  function afficheMsg(texte, type) {
    if (!syncMsg) return;
    if (!texte) { syncMsg.hidden = true; syncMsg.textContent = ''; return; }
    syncMsg.hidden = false; syncMsg.textContent = texte;
    syncMsg.className = 'sync-msg' + (type ? ' ' + type : '');
  }
  // Barre de progression de la synchro (avancement reel par octets).
  // m (optionnel) : evenement sync:progres complet (eta_secondes, faits, total,
  // octets_*) pour le detail et le temps restant estime.
  // racine : prefixe des identifiants du bloc de progression ("syncProg" dans le
  // panneau Boite, "retraitProg" dans la fenetre de restauration).
  function majProgres(libelle, pct, m, racine = 'syncProg') {
    const prog = q('#' + racine); if (!prog) return;
    prog.hidden = false;
    const p = Math.max(0, Math.min(100, Math.round(pct || 0)));
    const fill = q('#' + racine + 'Fill'); if (fill) fill.style.width = p + '%';
    const lab = q('#' + racine + 'Label'); if (lab) lab.textContent = libelle ? t(libelle) : ''; // cle i18n envoyee par le Go
    const pc = q('#' + racine + 'Pct'); if (pc) pc.textContent = p + '%';
    const det = q('#' + racine + 'Detail'), eta = q('#' + racine + 'Eta');
    if (det) det.textContent = (m && m.total > 0)
      ? t(m.histoires_total > 0 ? 'sync_prog' : 'sauv_prog', { histoires: t('ihm_sync_deja_sur', { n: m.histoires, total: m.histoires_total }), faits: m.faits || 0, total: m.total, vol: fmtOctets(m.octets_faits) + ' / ' + fmtOctets(m.octets_total) })
      : '';
    if (eta) eta.textContent = (m && m.eta_secondes >= 0 && p < 100) ? t('sauv_eta', { eta: fmtDuree(m.eta_secondes) }) : '';
  }
  function cacherProgres() { const prog = q('#syncProg'); if (prog) prog.hidden = true; }

  // Arret demande : pris en compte entre deux fichiers (cf. ArreterSynchro).
  const btnStop = q('#syncStop');
  btnStop.addEventListener('click', () => {
    btnStop.disabled = true; btnStop.textContent = t('ihm_sync_arret');
    ArreterSynchro();
  });

  // phraseBilan : ce que la fusion avec la boite a change (evenement sync:bilan).
  function phraseBilan(m) {
    return [['retablies', 'ihm_bilan_retab'], ['nouveautes', 'ihm_bilan_nouv'], ['retirees', 'ihm_bilan_retir']]
      .filter(([k]) => m && m[k] > 0)
      .map(([k, cle]) => plur(m[k], cle + '_un', cle + '_n')).join(' ');
  }
  // lancerSync : publication vers la boite active, par l'un des deux boutons.
  // retablir : remettre aussi les ajouts effaces par l'app officielle.
  async function lancerSync(retablir) {
    const btn = q('#syncBtn'); // porte l'etat de la synchro dans les deux cas
    const b = box();
    if (syncEnCours) return;
    syncEnCours = true; majEtatBoutons();
    btnStop.hidden = false; btnStop.disabled = false; btnStop.textContent = t('ihm_sync_arreter');
    let libererSync;
    finSync = new Promise((r) => { libererSync = r; });
    app.classList.add('sync-lock'); // ajouts / retraits du catalogue et de Mes histoires figes
    btn.textContent = t('ihm_boite_sync_ing');
    afficheMsg('', '');
    majProgres(t('ihm_sync_prepa'), 0);
    q('#boxCats').classList.add('tree-lock'); // pas d'edition de l'arbre pendant la synchro
    pausePoll(); // le ping recurrent doit s'arreter pendant la synchro (socket mono-usage)
    const off = EventsOn('sync:progres', (m) => {
      if (!m) return;
      majProgres(m.libelle, m.pct, m);
      // La nouvelle liste part : il n'y a plus rien a arreter.
      if (m.libelle === 'prog_finalisation' || m.libelle === 'prog_liberation') btnStop.hidden = true;
    });
    let bilan = null;
    const offBilan = EventsOn('sync:bilan', (m) => { bilan = m; });
    try {
      await (retablir ? RetablirAjouts : PublierEditions)(b.mac);
      renouvelerImagesBoite(); // celles qui viennent d'etre remplacees sur la boite
      majProgres(t('ihm_sync_done'), 100);
      btn.textContent = t('ihm_boite_sync_done');
      let reste = false;
      try { reste = await EffacementsEnAttente(b.mac); } catch (_) { /* simple information */ }
      const fait = retablir && !(bilan && bilan.retablies) ? 'ihm_retablir_rien' : 'ihm_sync_done';
      const suite = phraseBilan(bilan);
      const titre = t(reste ? 'ihm_sync_menage' : fait);
      afficheMsg(suite ? titre.replace(/\.?$/, '. ') + suite : titre, reste ? 'err' : 'ok');
      arbreMac = null; chargerArbre(true); // le travail est soldé : on recharge l'arbre publié
      rechargerStockageRegistre(b); // jauge : espace releve en fin de publication
      await rafraichirEtats(); // maj tags catalogue/perso ("A synchroniser" -> "Sur la boite")
    } catch (e) {
      cacherProgres();
      const arretee = String((e && e.message) || e).includes('err_sync_arretee');
      if (!arretee) btn.textContent = '✗ ' + t('ihm_boite_sync');
      afficheMsg(msgErreur(e), arretee ? '' : 'err');
      await rechargerStockageRegistre(b); // jauge : compte ce qui est deja arrive
      rafraichirEspaceAjouts();
    } finally {
      off(); offBilan();
      q('#boxCats').classList.remove('tree-lock');
      app.classList.remove('sync-lock');
      syncEnCours = false;
      finSync = null; libererSync();
      resumePoll();
      setTimeout(() => { cacherProgres(); btn.textContent = t('ihm_boite_sync'); majEtatBoutons(); }, 2500);
    }
  }
  let resumeOuvert = false; // un double clic n'ouvre pas deux resumes
  q('#syncBtn').addEventListener('click', async () => {
    const b = box();
    if (resumeOuvert || syncEnCours) return;
    resumeOuvert = true;
    try {
      let resume = null, erreur = null;
      try { resume = await ResumerSynchro(b.mac); } catch (e) { erreur = e; }
      if (!await ouvrirResume(racine, { nom: b.name, resume, erreur })) return;
    } finally { resumeOuvert = false; }
    lancerSync(false);
  });
  q('#retablirBtn').addEventListener('click', () => lancerSync(true));
  // Liberer de l'espace : marque des histoires a retirer, ne synchronise pas.
  q('#libererBtn').addEventListener('click', async () => {
    const b = box();
    if (syncEnCours || !b || !b.mac) return;
    const choix = await ouvrirLiberation(racine, {
      nom: b.name, libre: Math.max(0, b.totalMo - b.usedMo) * 1048576, estFavori,
      charger: async () => {
        const infos = await HistoiresSurBoite(b.mac);
        return histoiresPresentes(await chargerTravailBoite(b.mac), infos || []);
      },
    });
    if (!choix) return;
    if (await editer(b.mac, (a) => marquerRetraits(a, choix))) annonce(t('ihm_liberer_fait'), 'ok');
  });
  // Revenir a une sauvegarde : prepare les modifications, ne synchronise pas.
  q('#sauvBtn').addEventListener('click', async () => {
    const b = box();
    if (syncEnCours || !b || !b.mac) return;
    const choix = await ouvrirSauvegardes(racine, {
      nom: b.name, editions: b.editions !== false, lister: () => ListerSauvegardes(b.mac), apercevoir: (id) => ApercevoirRetour(b.mac, id),
    });
    if (!choix) return;
    try {
      const images = {};
      for (const n of choix.apercu.sansImage || []) images[n.uuid] = await genererIllustration({ nom: n.titre, icone: ICONE_DEFAUT, couleur: COULEUR_DEFAUT });
      await remplacerTravail(b.mac, () => RevenirSauvegarde(b.mac, choix.id, images));
      afficheMsg('', '');
    } catch (e) { afficheMsg(msgErreur(e), 'err'); }
  });
  q('#sauvAnnuler').addEventListener('click', async () => {
    const b = box();
    if (syncEnCours || !b || !b.mac) return;
    try {
      await remplacerTravail(b.mac, () => AnnulerRetour(b.mac));
      afficheMsg(t('ihm_sauv_annulee'), 'ok');
    } catch (e) { afficheMsg(msgErreur(e), 'err'); }
  });
  function resumePoll() { demarrerPoll(); }
  // Pendant la synchro, aucune edition du travail : la publication l'a lu au
  // debut et le soldera a la fin. Les boutons d'edition du catalogue et de Mes
  // histoires sont interceptes (capture) avec une explication.
  const SELECTEUR_EDITION = '.ep-add, .ep-del, .ep-undo, [data-serie-add]';
  app.addEventListener('click', (ev) => {
    if (!syncEnCours) return;
    const el = ev.target.closest(SELECTEUR_EDITION);
    if (!el) return;
    ev.preventDefault(); ev.stopPropagation();
    if (!catDetail.hidden && catDetail.contains(el)) afficheMsgCat(t('ihm_sync_verrou'));
    else annonce(t('ihm_sync_verrou'));
  }, true);

  // ---- Options de la boîte : Wi-Fi station (sta_wifi.json). ----
  const wifiModal = q('#wifiModal');
  const wifiMsgEl = q('#wifiMsg');
  function wifiMsg(txt, type) {
    if (!wifiMsgEl) return;
    wifiMsgEl.textContent = txt || '';
    wifiMsgEl.className = 'sync-msg' + (type ? ' ' + type : '');
    wifiMsgEl.hidden = !txt;
  }
  function ouvrirWifi() {
    const b = box(); if (!b || !b.mac) return;
    wifiMsg('', '');
    q('#wifiSsid').value = '';
    q('#wifiPwd').value = '';
    wifiModal.hidden = false;
    q('#wifiSsid').focus();
  }
  function fermerWifi() { wifiModal.hidden = true; }
  gererFenetre(wifiModal, () => { if (!q('#wifiCancel').disabled) fermerWifi(); });
  const radiosBtn = q('#radiosBtn');
  if (radiosBtn) radiosBtn.addEventListener('click', () => { if (vueArbre.ajouterRadios) vueArbre.ajouterRadios(radiosBtn); });
  const optWifiBtn = q('#optWifi');
  if (optWifiBtn) optWifiBtn.addEventListener('click', ouvrirWifi);
  q('#wifiCancel').addEventListener('click', fermerWifi);
  wifiModal.addEventListener('mousedown', (e) => { if (e.target === wifiModal && !q('#wifiCancel').disabled) fermerWifi(); });
  q('#wifiSave').addEventListener('click', async function () {
    const b = box(); if (!b || !b.mac) return;
    const ssid = q('#wifiSsid').value.trim();
    const pwd = q('#wifiPwd').value;
    if (!ssid) { wifiMsg(t('ihm_wifi_ssid'), 'err'); q('#wifiSsid').focus(); return; }
    const save = this, cancel = q('#wifiCancel');
    save.disabled = true; cancel.disabled = true;
    const txt = save.textContent; save.textContent = t('ihm_wifi_envoi');
    wifiMsg('', '');
    pausePoll();
    try {
      await DefinirWifi(b.mac, ssid, pwd);
      b.wifiMaison = ssid; majPanneauRadio(); // Wi-Fi domestique pose : radios possibles
      wifiMsg(t('ihm_wifi_titre') + ' ✓', 'ok');
      setTimeout(fermerWifi, 1200);
    } catch (e) {
      wifiMsg(msgErreur(e), 'err');
    } finally {
      save.disabled = false; cancel.disabled = false; save.textContent = txt;
      resumePoll();
    }
  });

  // ---- Options de la boîte : plages horaires (set_enabling_hours.cmd). ----
  // Ordre d'affichage lundi-first ; index firmware (lc6) : Dim=0 .. Sam=6.
  const HOR_JOURS = [[1, 'lun'], [2, 'mar'], [3, 'mer'], [4, 'jeu'], [5, 'ven'], [6, 'sam'], [0, 'dim']];
  const HOR_MAX = 23 * 60 + 59; // 23:59 en minutes
  const horModal = q('#horModal');
  const horBody = q('#horBody');
  const horMsgEl = q('#horMsg');
  const fmtHM = (m) => String((m / 60) | 0).padStart(2, '0') + ':' + String(m % 60).padStart(2, '0');
  function horMsg(txt, type) {
    if (!horMsgEl) return;
    horMsgEl.textContent = txt || '';
    horMsgEl.className = 'sync-msg' + (type ? ' ' + type : '');
    horMsgEl.hidden = !txt;
  }
  // Double slider pour une ligne jour. Renvoie une fonction lire() -> {debutMin, finMin}.
  // Le curseur va de 5 en 5 jusqu'a 24:00, lu 23:59. Les valeurs de la boite sont
  // gardees telles quelles tant qu'on ne deplace pas LEUR poignee : le pas de 5
  // changeait 23:59 en 23:55, et 7:03 en 7:05, a chaque enregistrement.
  function brancherDoubleSlider(row, p) {
    const lo = row.querySelector('.ds-lo');
    const hi = row.querySelector('.ds-hi');
    const fill = row.querySelector('.ds-fill');
    const val = row.querySelector('.hor-val');
    let a = p.debutMin | 0, b = p.finMin | 0;
    const maj = () => {
      lo.style.zIndex = a >= HOR_MAX - 1 ? 5 : 3; // rester attrapable au bord droit
      const pa = (a / HOR_MAX) * 100, pb = (b / HOR_MAX) * 100;
      fill.style.left = pa + '%';
      fill.style.width = (pb - pa) + '%';
      lo.setAttribute('aria-valuetext', fmtHM(a)); hi.setAttribute('aria-valuetext', fmtHM(b));
      val.textContent = (b <= a) ? t('ihm_hor_desactive') : (fmtHM(a) + ' - ' + fmtHM(b));
    };
    lo.addEventListener('input', () => { a = Math.min(+lo.value, HOR_MAX); if (a > b) { b = a; hi.value = lo.value; } maj(); });
    hi.addEventListener('input', () => { b = Math.min(+hi.value, HOR_MAX); if (a > b) { a = b; lo.value = hi.value; } maj(); });
    maj();
    return () => ({ debutMin: a, finMin: b });
  }
  let horLire = []; // lecteurs par ligne, dans l'ordre HOR_JOURS
  const CURSEUR_MAX = HOR_MAX + 1; // 24:00, multiple du pas
  const surCurseur = (m) => (m >= HOR_MAX ? CURSEUR_MAX : m | 0);
  function construireHoraires(hor) {
    const jours = hor.jours || [];
    horBody.innerHTML = HOR_JOURS.map(([idx, cle]) => {
      const p = jours[idx] || { debutMin: 0, finMin: 0 };
      const nom = (k) => ' aria-label="' + escAttr(t('ihm_hor_' + cle) + ', ' + t(k)) + '"';
      return '<div class="hor-row" data-idx="' + idx + '">'
        + '<span class="hor-nom">' + esc(t('ihm_hor_' + cle)) + '</span>'
        + '<div class="dslider">'
        + '<div class="ds-track"></div><div class="ds-fill"></div>'
        + '<input type="range" class="ds-lo"' + nom('ihm_hor_debut') + ' min="0" max="' + CURSEUR_MAX + '" step="5" value="' + surCurseur(p.debutMin) + '">'
        + '<input type="range" class="ds-hi"' + nom('ihm_hor_fin') + ' min="0" max="' + CURSEUR_MAX + '" step="5" value="' + surCurseur(p.finMin) + '">'
        + '</div><span class="hor-val"></span></div>';
    }).join('');
    horLire = HOR_JOURS.map(([idx], i) => {
      const row = horBody.querySelectorAll('.hor-row')[i];
      return { idx, lire: brancherDoubleSlider(row, jours[idx] || { debutMin: 0, finMin: 0 }) };
    });
  }
  function ouvrirHoraires() {
    const b = box(); if (!b || !b.mac) return;
    horModal.hidden = false;
    q('#horCancel').focus();
    lireHorairesFenetre(b);
  }
  function fermerHoraires() { genHoraires++; horModal.hidden = true; }
  // Les plages sont relues sur la boite a CHAQUE ouverture. Sans lecture reussie,
  // rien n'est affiche ni enregistrable : des valeurs inventees ecraseraient les
  // vraies.
  let genHoraires = 0;
  async function lireHorairesFenetre(b) {
    const gen = ++genHoraires;
    const save = q('#horSave'), coupe = q('#horNePasCouper');
    save.disabled = true; coupe.disabled = true;
    horBody.innerHTML = ''; horLire = [];
    horMsg(t('ihm_hor_lecture'), '');
    let h = null, err = '';
    pausePoll(); // la sonde tiendrait la connexion
    try { h = await LireHoraires(b.mac); } catch (e) { err = msgErreur(e); }
    resumePoll();
    if (gen !== genHoraires) return; // fenetre fermee ou rouverte
    if (!h || !h.jours) {
      horMsg(err || t('err_horaires_lecture'), 'err');
      horBody.innerHTML = '<button class="opt-btn" type="button" data-relire>' + esc(t('ihm_cat_retry')) + '</button>';
      horBody.querySelector('[data-relire]').addEventListener('click', () => lireHorairesFenetre(b));
      return;
    }
    b.horaires = h;
    horMsg('', '');
    construireHoraires(h);
    coupe.checked = !!h.nePasCouper;
    save.disabled = false; coupe.disabled = false;
  }
  gererFenetre(horModal, () => { if (!q('#horCancel').disabled) fermerHoraires(); });
  // Lecture des plages au passage deconnecte -> connecte (pas a chaque sonde).
  async function chargerHorairesBoite(b) {
    try { const h = await LireHoraires(b.mac); if (h) b.horaires = h; } catch (_) { /* reessaie au prochain passage */ }
  }
  // Stockage releve au passage deconnecte -> connecte (et persiste cote Go) :
  // la jauge suit ce qui a change sur la carte, y compris par l'app officielle.
  async function chargerStockageBoite(b) {
    try { appliquerStockage(b, await LireStockage(b.mac)); } catch (_) { /* reessaie au prochain passage */ }
  }
  function appliquerStockage(b, st) {
    if (!b || !st || !st.total) return;
    Object.assign(b, jaugeStockage(st.total, st.libre));
    if (b === box()) { renderBoxControl(); renderContext(); }
  }
  // Apres une publication : le registre porte le stockage releve juste avant
  // EndSync (la boite a quitte l'AP, on ne peut plus l'interroger).
  async function rechargerStockageRegistre(b) {
    try {
      const m = ((await Boites()) || []).find((x) => x.mac === b.mac);
      if (m) appliquerStockage(b, { total: m.stockage_total, libre: m.stockage_libre });
    } catch (_) { /* jauge inchangee */ }
  }
  // Lecture des favoris (fav.bin, lecture seule) au passage deconnecte -> connecte.
  // Met a jour l'etat ; les etoiles apparaissent au (re)rendu des episodes et de
  // l'arbre, qui suit le passage connecte. Le fichier favoris.json est persiste
  // cote Go, donc chargerEtats() le relira aussi au chargement du catalogue.
  async function chargerFavorisBoite(b) {
    // LireFavoris renvoie null si la connexion est occupee (sonde en cours) :
    // quelques nouvelles tentatives espacees avant d'attendre le prochain passage.
    for (let essai = 0; essai < 4; essai++) {
      try {
        const fav = await LireFavoris(b.mac);
        if (fav) {
          if (b === box()) { etatsCat.fav = new Set(fav); if (vueArbre.majFavoris) vueArbre.majFavoris(etatsCat.fav); }
          return;
        }
      } catch (_) { /* reessaie */ }
      await new Promise((r) => setTimeout(r, 1500));
    }
  }
  // Panneau "Retirer la boite" : conditionnel a l'existence d'une sauvegarde
  // complete. Sans sauvegarde, pas de bouton : renvoi vers l'app officielle.
  async function majPanneauRetrait() {
    const b = box(); const sub = q('#retirerSub'), btn = q('#restaurerBtn');
    if (!b || !sub || !btn) return;
    let e = null;
    try { e = await EtatSauvegarde(b.mac); } catch (_) { /* considere absente */ }
    if (b !== box()) return; // la boite active a change pendant l'appel
    if (e && e.disponible) {
      const vol = fmtOctets(e.octets);
      sub.textContent = e.date
        ? t('ihm_boite_retirer_ok', { date: dateLongue(e.date), n: e.fichiers, vol })
        : t('ihm_boite_retirer_ok_sansdate', { n: e.fichiers, vol });
      btn.dataset.mode = 'restaurer';
      btn.textContent = t('ihm_boite_restaurer');
    } else {
      sub.textContent = t('ihm_boite_retirer_non');
      btn.dataset.mode = 'supprimer';
      btn.textContent = t('ihm_boite_supprimer');
    }
    btn.hidden = false;
    majEtatBoutons();
    const m = q('#restaurerMsg'); if (m) m.hidden = true;
  }
  function dateLongue(ts) {
    try { return new Date(ts * 1000).toLocaleDateString(lang === 'en' ? 'en-GB' : 'fr-FR', { day: 'numeric', month: 'long', year: 'numeric' }); } catch (_) { return ''; }
  }
  // Retrait de la boite. Avec sauvegarde : "Supprimer et restaurer" (boite en AP
  // requise) remet la boite dans l'etat de sa sauvegarde puis la retire de
  // Merlinus en GARDANT la sauvegarde. Sans sauvegarde : "Supprimer" la retire
  // seulement. Confirmation forte (facon GitHub) : il faut taper le mot exact
  // ("RESTAURER" ou "SUPPRIMER") pour activer le bouton de validation.
  const restaurerBtn = q('#restaurerBtn');
  // Echap annule la confirmation ou ferme le resultat, jamais une restauration en cours.
  gererFenetre(q('#retraitModal'), () => {
    if (!q('#retraitActions').hidden) q('#retraitAnnuler').click();
    else if (!q('#retraitFin').hidden) q('#retraitFermer').click();
  });
  function msgRetrait(txt, type) {
    const m = q('#restaurerMsg'); if (!m) return;
    m.hidden = !txt; m.className = 'sync-msg' + (type ? ' ' + type : ''); m.textContent = txt || '';
  }
  // Ouvre la fenetre de confirmation ; resout true si le mot a ete tape et valide.
  // Fenetre de retrait, en trois temps : confirmation (mot a taper), avancement
  // (restauration), resultat. modeRetrait bascule l'affichage.
  function modeRetrait(mode) {
    const conf = mode === 'confirmation';
    q('#retraitConsigne').hidden = !conf;
    q('#retraitActions').hidden = !conf;
    q('#retraitProg').hidden = mode !== 'avancement' && mode !== 'fin';
    q('#retraitFin').hidden = mode !== 'fin';
    if (conf) { const m = q('#retraitMsg'); m.hidden = true; m.textContent = ''; }
  }
  function msgFenetreRetrait(txt, type) {
    const m = q('#retraitMsg'); m.hidden = !txt; m.className = 'sync-msg' + (type ? ' ' + type : ''); m.textContent = txt || '';
  }
  // Ouvre la fenetre ; resout true si le mot a ete tape et valide. La fenetre
  // reste OUVERTE apres validation (elle affiche ensuite l'avancement).
  function confirmerRetrait(restaurer, nomBoite) {
    const modal = q('#retraitModal'), saisie = q('#retraitSaisie'), ok = q('#retraitValider'), ann = q('#retraitAnnuler');
    const mot = t(restaurer ? 'ihm_retrait_mot_restaurer' : 'ihm_retrait_mot_supprimer');
    q('#retraitTitre').textContent = t(restaurer ? 'ihm_retrait_titre_restaurer' : 'ihm_retrait_titre_supprimer', { name: nomBoite });
    q('#retraitTexte').textContent = t(restaurer ? 'ihm_retrait_texte_restaurer' : 'ihm_retrait_texte_supprimer', { name: nomBoite });
    q('#retraitConsigne').firstChild.textContent = t('ihm_retrait_consigne', { mot });
    ok.textContent = t(restaurer ? 'ihm_boite_restaurer' : 'ihm_boite_supprimer');
    modeRetrait('confirmation');
    saisie.value = ''; ok.disabled = true; modal.hidden = false; saisie.focus();
    return new Promise((fin) => {
      const verifier = () => { ok.disabled = saisie.value.trim() !== mot; };
      const clore = (r) => {
        if (!r) modal.hidden = true;
        saisie.removeEventListener('input', verifier); saisie.removeEventListener('keydown', clavier);
        ok.removeEventListener('click', valider); ann.removeEventListener('click', annuler);
        fin(r);
      };
      const valider = () => { if (!ok.disabled) clore(true); };
      const annuler = () => clore(false);
      const clavier = (e) => { if (e.key === 'Enter') valider(); };
      saisie.addEventListener('input', verifier); saisie.addEventListener('keydown', clavier);
      ok.addEventListener('click', valider); ann.addEventListener('click', annuler);
    });
  }
  // Fin de restauration : bouton "Fermer" (rechargement si la boite a ete retiree).
  function attendreFermeture() {
    return new Promise((fin) => {
      const f = q('#retraitFermer');
      const clic = () => { f.removeEventListener('click', clic); q('#retraitModal').hidden = true; fin(); };
      f.addEventListener('click', clic); f.focus();
    });
  }
  if (restaurerBtn) restaurerBtn.addEventListener('click', async () => {
    const b = box(); if (!b || !b.mac) return;
    const restaurer = restaurerBtn.dataset.mode === 'restaurer';
    if (!(await confirmerRetrait(restaurer, b.name))) return;
    msgRetrait('', '');
    if (!restaurer) {
      try { await SupprimerBoite(b.mac); } catch (e) { q('#retraitModal').hidden = true; msgRetrait(msgErreur(e), 'err'); return; }
      location.reload(); // registre relu : boite suivante, ou ecran d'accueil
      return;
    }
    // Avancement dans la fenetre (comme la sauvegarde de l'association) : pas
    // d'annulation possible, la boite doit rester connectee jusqu'au bout.
    q('#retraitTitre').textContent = t('ihm_retrait_encours_titre', { name: b.name });
    q('#retraitTexte').textContent = t('ihm_retrait_encours_texte');
    modeRetrait('avancement');
    majProgres(t('ihm_sync_prepa'), 0, null, 'retraitProg');
    syncEnCours = true; majEtatBoutons();
    pausePoll(); // socket mono-usage : pas de sonde pendant la restauration
    const off = EventsOn('sync:progres', (m) => { if (m) majProgres(m.libelle, m.pct, m, 'retraitProg'); });
    let retiree = false;
    try {
      await RestaurerBoite(b.mac);
      await RetirerBoite(b.mac); // donnees de restauration conservees (dossier date)
      retiree = true;
      majProgres(t('ihm_retrait_fini_label'), 100, null, 'retraitProg');
      q('#retraitTitre').textContent = t('ihm_retrait_fini_titre', { name: b.name });
      q('#retraitTexte').textContent = t('ihm_retrait_fini_texte');
      msgFenetreRetrait(t('ihm_boite_restaurer_ok'), 'ok');
    } catch (e) {
      q('#retraitTitre').textContent = t('ihm_retrait_echec_titre');
      q('#retraitTexte').textContent = '';
      msgFenetreRetrait(msgErreur(e), 'err');
    } finally {
      off();
    }
    modeRetrait('fin');
    await attendreFermeture();
    if (retiree) { location.reload(); return; }
    syncEnCours = false; majEtatBoutons();
    resumePoll();
  });
  const optHorBtn = q('#optHoraires');
  if (optHorBtn) optHorBtn.addEventListener('click', ouvrirHoraires);
  q('#horCancel').addEventListener('click', fermerHoraires);
  horModal.addEventListener('mousedown', (e) => { if (e.target === horModal && !q('#horCancel').disabled) fermerHoraires(); });
  q('#horSave').addEventListener('click', async function () {
    const b = box(); if (!b || !b.mac || horLire.length !== 7) return;
    const jours = new Array(7).fill(null).map(() => ({ debutMin: 0, finMin: 0 }));
    horLire.forEach((r) => { jours[r.idx] = r.lire(); });
    const h = { jours, nePasCouper: q('#horNePasCouper').checked };
    const save = this, cancel = q('#horCancel');
    save.disabled = true; cancel.disabled = true;
    const txt = save.textContent; save.textContent = t('ihm_hor_envoi');
    horMsg('', '');
    pausePoll();
    try {
      await DefinirHoraires(b.mac, h);
      b.horaires = h;
      horMsg(t('ihm_hor_titre') + ' ✓', 'ok');
      setTimeout(fermerHoraires, 1000);
    } catch (e) {
      horMsg(msgErreur(e), 'err');
    } finally {
      save.disabled = false; cancel.disabled = false; save.textContent = txt;
      resumePoll();
    }
  });

  // ---- Modale d'ajout de boîte : rejoue le VRAI flux d'onboarding ----
  // Réutilise DemarrerVeille + les évènements boite:* du Welcome. La boîte lue
  // est persistée par MAC côté Go ; on la nomme puis on recharge le registre.
  const modal = q('#modal'), onbInner = q('#onbInner');
  let decModal = null;
  function openModal() {
    modal.hidden = false;
    // Le composant rend toute la carte (creerDecouverte) : l'hote n'est qu'un point d'accroche.
    onbInner.innerHTML = '<div id="decHostModal"></div>';
    decModal = creerDecouverte({
      host: q('#decHostModal'), mode: 'add', nomDefaut: t('ihm_nom_exemple'),
      onTermine: (p) => finaliserAjout(p),
    });
  }
  function closeModal() {
    if (decModal) { try { decModal.detruire(); } catch (_) {} decModal = null; }
    modal.hidden = true;
  }
  async function finaliserAjout(p) {
    const cle = p.mac || p.ssid || '';
    const nm = (p.__nom || '').trim() || t('ihm_add_default_name', { x: (p.ssid || '').slice(-4) });
    if (cle) { try { await NommerBoite(cle, nm); } catch (_) {} }
    // La boite a ete persistee par la veille : on recharge le registre Go.
    try { boites = (await Boites()).map(construireBoite); } catch (_) {}
    const i = boites.findIndex((b) => b.mac === cle);
    if (i >= 0) active = i;
    closeModal(); renderBoxControl(); renderContext(); rafraichirEspaceAjouts(); rafraichirAccueil(); majPanneauRetrait();
    arbreMac = null; show('boite');
  }

  // Fermeture (clic exterieur / Echap) permise seulement tant que la lecture de
  // la boite n'a pas commence ; une fois lancee, on force l'aller jusqu'au bout.
  const peutFermer = () => !decModal || decModal.estAnnulable();
  modal.addEventListener('click', (e) => { if (e.target === modal && peutFermer()) closeModal(); });
  gererFenetre(modal, () => { if (peutFermer()) closeModal(); });

  // Fermeture demandee pendant une ecriture sur la boite (retenue par le Go).
  let demandeFermeture = false;
  EventsOn('app:fermeture', async () => {
    if (demandeFermeture) return;
    demandeFermeture = true;
    const ok = await confirmer(racine, { titre: t('ihm_quitter_titre'), texte: t('ihm_quitter_texte'), valider: t('ihm_quitter_ok') });
    demandeFermeture = false;
    if (ok) Quitter();
  });

  // ---- Sonde de connexion (lecture seule) ----
  // Interroge périodiquement la boîte en AP ; met à jour l'indicateur de
  // connexion et le niveau de charge de la boîte reconnue (par MAC).
  async function pollConnexion() {
    let etat;
    try { etat = await EtatBoite(); } catch (_) { etat = { joignable: false }; }
    let changed = false;
    const macEq = (x, y) => x && y && String(x).toLowerCase() === String(y).toLowerCase();
    boites.forEach((b) => {
      const was = b.connected;
      const now = !!(etat && etat.joignable && macEq(etat.mac, b.mac));
      if (b.connected !== now) { b.connected = now; changed = true; }
      if (now && etat.batterie && b.batt !== etat.batterie.niveau) { b.batt = etat.batterie.niveau; changed = true; }
      // Transition deconnecte -> connecte : lectures SEQUENTIELLES. Lancees en
      // parallele, horaires et favoris se disputaient le verrou de connexion
      // (TryLock) et le perdant abandonnait : les favoris n'etaient jamais lus.
      if (now && !was) { (async () => { await reglerHeureBoite(b); await chargerHorairesBoite(b); await chargerStockageBoite(b); await chargerFavorisBoite(b); await chargerEcoutesBoite(b); })(); }
    });
    // Repli best-effort UNIQUEMENT si le MAC est indisponible (op30 muet) : on
    // marque l'active connectée. Si le MAC est present mais ne correspond a
    // aucune boite, c'est une AUTRE boite -> on ne deverrouille pas (le backend
    // refuserait de toute facon d'ecrire la mauvaise boite).
    if (etat && etat.joignable && !etat.mac && !boites.some((b) => b.connected)) {
      const b = box();
      if (!b.connected) { b.connected = true; changed = true; }
      if (etat.batterie) b.batt = etat.batterie.niveau;
    }
    // Boite occupee (une autre operation tient la connexion) : on le signale sur
    // la boite active, sans la marquer "connectee" (cf. N5).
    const occupe = !!(etat && etat.occupee);
    boites.forEach((b) => {
      const o = occupe && b === box() && !b.connected;
      if (b.occupee !== o) { b.occupee = o; changed = true; }
    });
    // On ne re-rend pas pendant l'édition du nom (ne pas casser la saisie).
    if (changed && !editing) {
      const pop = boxCtl.querySelector('.pop[data-popfor="c"]');
      renderBoxControl(pop && !pop.hasAttribute('hidden'));
    }
    // connected/batt sont volatils : non persistes (recalcules a chaque sonde).
    majEtatBoutons();
  }
  let pollTimer = null;
  function demarrerPoll() { if (!pollTimer) pollTimer = setInterval(pollConnexion, 4000); }
  function pausePoll() { if (pollTimer) { clearInterval(pollTimer); pollTimer = null; } }
  demarrerPoll();
  pollConnexion();

  // ---- Init ----
  renderBoxControl();
  renderContext();
  majEtatBoutons();
  rafraichirEspaceAjouts();
  rafraichirAccueil();
  // Arbre de la boite active charge des le demarrage : sans lui, le bloc
  // haut-droite affichait le compte de l'appairage (rapport du registre) et
  // 0 ajout / 0 retrait jusqu'a la 1re ouverture de l'onglet Boite.
  if (box() && box().mac) chargerArbre();
  majPanneauRadio();
  // Images en taille d'origine laissees par une version anterieure : reduites
  // une fois, par modifierTravail (seul ecrivain sur, jamais pendant une synchro).
  for (const b of boites) {
    if (!b.mac) continue;
    modifierTravail(b.mac, async (a) => (await allegerArbre(a, async (n) => {
      n._gen = { icone: ICONE_DEFAUT, couleur: COULEUR_DEFAUT };
      n._img = await genererIllustration({ nom: n._titre || n.title, icone: ICONE_DEFAUT, couleur: COULEUR_DEFAUT });
    })) > 0).catch((e) => journaliser('reduction des images', e));
  }
  // Le catalogue se charge à la 1re ouverture de son onglet (voir show()).
}
