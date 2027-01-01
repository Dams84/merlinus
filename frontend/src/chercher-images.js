// Fenetre "Chercher une image" de Mes histoires : pour chaque histoire, l'image
// actuelle, les images trouvees sur internet et une recherche modifiable. Rien
// n'est remplace avant validation ; une image n'est choisie d'avance que si le Go
// la juge sure et que le fichier audio n'a pas deja la sienne.

import './chercher-images.css';
import { t, plur } from './i18n.js';
import { esc, escAttr, icone, imgCat, msgErreur } from './composants.js';
import { gererFenetre } from './fenetre.js';
import { ChercherImagesPerso } from '../wailsjs/go/app/App';

// ouvrirChercheImages : histoires = [{ uuid, titre, img }] ; appliquer(histoire,
// url) enregistre une image et rejette en cas d'echec. Resout avec le nombre
// d'images enregistrees.
export function ouvrirChercheImages(hote, { histoires, appliquer }) {
  return new Promise((fin) => {
    const avant = document.activeElement;
    const seule = histoires.length === 1;
    const lignes = new Map(histoires.map((h) => [h.uuid, { h, candidats: [], choix: -1, garder: false, tour: 0 }]));
    let clos = false, envoi = false, arret = false, cherchees = 0, faites = 0;

    const fond = document.createElement('div');
    fond.className = 'modal-back confirmation chimg';
    fond.innerHTML = '<div class="onb" role="dialog" aria-modal="true" aria-labelledby="chimgTitre"><div class="inner">'
      + '<h3 id="chimgTitre">' + esc(t(seule ? 'chimg_titre_un' : 'chimg_titre_n')) + '</h3>'
      + '<p class="sub">' + esc(t('chimg_aide')) + '</p>'
      + '<ul class="chimg-liste">' + histoires.map((h) => '<li data-h="' + escAttr(h.uuid) + '">'
        + (h.img ? '<img class="chimg-avant" src="' + escAttr(h.img) + '" alt="' + escAttr(t('chimg_actuelle')) + '" title="' + escAttr(t('chimg_actuelle')) + '">' : '<span class="chimg-avant" aria-hidden="true">' + icone('image') + '</span>')
        + '<div class="chimg-corps"><b>' + esc(h.titre) + '</b><div class="chimg-res" aria-live="' + (seule ? 'polite' : 'off') + '"><p>' + esc(t('chimg_attente')) + '</p></div>'
        + '<form><input type="search" maxlength="120" aria-label="' + escAttr(t('chimg_mots', { nom: h.titre })) + '" value="' + escAttr(h.titre) + '">'
        + '<button class="opt-btn" type="submit">' + esc(t('chimg_chercher')) + '</button></form></div></li>').join('') + '</ul>'
      + '<p class="chimg-etat" role="status"></p>'
      + '<div class="wifi-actions"><button class="opt-btn" type="button" data-non>' + esc(t('ihm_cancel')) + '</button>'
      + '<button class="sync-btn" type="button" data-oui disabled></button></div></div></div>';
    hote.appendChild(fond);
    const oui = fond.querySelector('[data-oui]'), non = fond.querySelector('[data-non]'), etat = fond.querySelector('.chimg-etat');
    const li = (u) => fond.querySelector('[data-h="' + CSS.escape(u) + '"]');
    const choisies = () => [...lignes.values()].filter((l) => l.choix >= 0);

    function clore() {
      if (clos) return;
      clos = true; liberer(); fond.remove();
      if (avant && avant.isConnected) avant.focus();
      fin(faites);
    }
    // Pendant l'enregistrement, fermer = arreter apres l'image en cours.
    const quitter = () => { if (envoi) { arret = true; non.disabled = true; } else clore(); };
    const liberer = gererFenetre(fond, quitter);

    function majPied() {
      const n = choisies().length;
      oui.disabled = envoi || !n;
      oui.textContent = n ? plur(n, 'chimg_ok_un', 'chimg_ok_n') : t('chimg_ok_rien');
      if (!envoi) etat.textContent = cherchees < histoires.length && !seule ? t('chimg_progres', { rang: cherchees + 1, total: histoires.length }) : '';
    }
    function rendre(l, message) {
      const res = li(l.h.uuid).querySelector('.chimg-res');
      if (message) { res.innerHTML = '<p>' + esc(message) + '</p>'; return; }
      res.innerHTML = (l.garder && l.choix < 0 ? '<p>' + esc(t('chimg_garder')) + '</p>' : '')
        + '<div class="chimg-choix">' + l.candidats.map((c, i) => {
          const nom = c.titre + (c.detail ? ', ' + c.detail : '') + ' (' + c.source + ')';
          return '<button type="button" data-i="' + i + '" aria-pressed="' + (i === l.choix) + '" aria-label="' + escAttr(nom) + '" title="' + escAttr(nom) + '">'
            + '<img loading="lazy" alt="" src="' + escAttr(imgCat(c.image, false)) + '">' + icone('check') + '</button>';
        }).join('') + '</div>';
    }
    async function chercher(l, terme, complet) {
      const tour = ++l.tour;
      l.candidats = []; l.choix = -1;
      rendre(l, t('chimg_encours')); majPied();
      try {
        const r = await ChercherImagesPerso(l.h.uuid, terme, complet);
        if (clos || tour !== l.tour) return;
        l.candidats = r.candidats || []; l.garder = !!r.garder;
        if (!l.garder && l.candidats.length && l.candidats[0].sur) l.choix = 0;
        if (!terme) li(l.h.uuid).querySelector('input').value = r.terme;
        l.incomplet = !!r.incomplet;
        rendre(l, l.candidats.length ? '' : t(l.incomplet ? 'chimg_incomplet' : 'chimg_rien'));
      } catch (e) {
        if (clos || tour !== l.tour) return;
        rendre(l, msgErreur(e));
      }
      majPied();
    }

    fond.addEventListener('click', (e) => {
      const b = e.target.closest('.chimg-choix button'); if (!b || envoi) return;
      const l = lignes.get(b.closest('[data-h]').dataset.h), i = Number(b.dataset.i);
      l.choix = l.choix === i ? -1 : i;
      b.parentElement.querySelectorAll('button').forEach((x, j) => x.setAttribute('aria-pressed', String(j === l.choix)));
      majPied();
    });
    fond.addEventListener('submit', (e) => {
      e.preventDefault();
      const u = e.target.closest('[data-h]').dataset.h, terme = e.target.querySelector('input').value.trim();
      if (terme && !envoi) chercher(lignes.get(u), terme, true);
    });
    // Image introuvable chez la source : on ne la propose pas.
    fond.addEventListener('error', (e) => {
      const b = e.target.closest && e.target.closest('.chimg-choix button'); if (!b) return;
      const l = lignes.get(b.closest('[data-h]').dataset.h);
      b.hidden = true;
      if (l.choix === Number(b.dataset.i)) { l.choix = -1; b.setAttribute('aria-pressed', 'false'); majPied(); }
    }, true);
    non.addEventListener('click', quitter);
    oui.addEventListener('click', async () => {
      const l = choisies();
      envoi = true; non.textContent = t('chimg_arreter'); majPied();
      fond.querySelectorAll('form button, form input').forEach((x) => { x.disabled = true; });
      const echecs = [];
      for (const [i, x] of l.entries()) {
        if (arret) break;
        etat.textContent = t('chimg_enregistre', { rang: i + 1, total: l.length });
        try { await appliquer(x.h, x.candidats[x.choix].image); faites++; x.choix = -1; }
        catch (e) { echecs.push(x.h.titre + ' : ' + msgErreur(e)); }
      }
      if (!echecs.length) { clore(); return; }
      // Ce qui a echoue reste choisi : la fenetre permet de reessayer.
      envoi = arret = false; non.disabled = false; non.textContent = t('chimg_fermer');
      fond.querySelectorAll('form button, form input').forEach((x) => { x.disabled = false; });
      for (const x of l) if (x.choix < 0) li(x.h.uuid).hidden = true;
      majPied();
      etat.textContent = t('chimg_echec') + ' ' + echecs.join(' ; ');
    });

    majPied(); non.focus();
    (async () => { // une a une : les sources limitent le nombre de recherches
      for (const l of lignes.values()) {
        if (clos || envoi) return;
        if (!l.tour) await chercher(l, '', seule); // sinon deja cherchee a la main
        cherchees++;
        if (!clos) majPied();
      }
    })();
  });
}
