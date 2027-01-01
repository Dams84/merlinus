// Fenetre "Revenir a une sauvegarde" : choix d'un etat passe de la boite, puis ce
// que cela changera. Rien n'est envoye ici : voir internal/app/retour.go.

import { t, plur, lang } from './i18n.js';
import { esc, msgErreur } from './composants.js';
import { gererFenetre } from './fenetre.js';
import { bloc, autres } from './resume-sync.js';

function dateLongue(s) {
  if (!s) return t('ihm_sauv_sansdate');
  return new Date(s * 1000).toLocaleString(lang === 'en' ? 'en' : 'fr', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit' });
}

function ligne(s, i, editions) {
  const ecart = [];
  if (s.ajouts) ecart.push(plur(s.ajouts, 'ihm_sauv_remettre_un', 'ihm_sauv_remettre_n'));
  if (s.retraits) ecart.push(plur(s.retraits, 'ihm_sauv_retirer_un', 'ihm_sauv_retirer_n'));
  const etat = s.actuelle ? t(editions ? 'ihm_sauv_actuelle_editions' : 'ihm_sauv_actuelle') : (ecart.join(', ') || t('ihm_sauv_autre'));
  return '<li><button type="button" data-i="' + i + '"' + (s.actuelle && !editions ? ' disabled' : '') + '>'
    + '<b>' + esc(dateLongue(s.date)) + '</b>' + (s.origine ? '<em>' + esc(t('ihm_sauv_origine')) + '</em>' : '')
    + '<span>' + esc(plur(s.histoires, 'ihm_arbre_hist_un', 'ihm_arbre_hist_n') + ' · ' + etat) + '</span></button></li>';
}

function apercu(a) {
  const corps = bloc('add', a.ajouts || [], a.octetsAjout, 'ihm_sauv_remettre_un', 'ihm_sauv_remettre_n')
    + bloc('rem', a.retraits || [], a.octetsRetrait, 'ihm_resume_retrait_un', 'ihm_resume_retrait_n')
    + bloc('', a.perdues || [], 0, 'ihm_sauv_perdue_un', 'ihm_sauv_perdue_n', t('ihm_sauv_perdue_aide'))
    + bloc('', a.gardees || [], 0, 'ihm_sauv_gardee_un', 'ihm_sauv_gardee_n', t('ihm_sauv_gardee_aide'))
    + autres(a);
  return '<div class="resume-corps">' + (corps || '<p class="sub">' + esc(t('ihm_sauv_rien')) + '</p>')
    + '<p class="sauv-note">' + esc(t('ihm_sauv_inchange')) + '</p></div>'
    + '<p class="sauv-suite">' + esc(t('ihm_sauv_suite') + (a.editions ? ' ' + t('ihm_sauv_editions') : '')) + '</p>';
}

// ouvrirSauvegardes : resout { id, apercu } si l'utilisateur valide, sinon null.
// lister() -> SauvegardeBoite[] ; apercevoir(id) -> ApercuRetour ; editions :
// des modifications sont en attente (revenir a l'etat actuel les abandonne).
export function ouvrirSauvegardes(hote, { nom, editions, lister, apercevoir }) {
  return new Promise((fin) => {
    const avant = document.activeElement;
    const fond = document.createElement('div');
    fond.className = 'modal-back confirmation resume sauvegardes';
    fond.innerHTML = '<div class="onb" role="dialog" aria-modal="true" aria-labelledby="sauvTitre"><div class="inner">'
      + '<h3 id="sauvTitre" tabindex="-1"></h3><div data-corps aria-live="polite"></div>'
      + '<div class="wifi-actions"><button class="opt-btn" type="button" data-non></button>'
      + '<button class="sync-btn" type="button" data-oui>' + esc(t('ihm_sauv_ok')) + '</button></div></div></div>';
    hote.appendChild(fond);
    const q = (s) => fond.querySelector(s);
    const titre = q('#sauvTitre'), corps = q('[data-corps]'), non = q('[data-non]'), oui = q('[data-oui]');
    let liste = null, choix = null, ouvert = true;
    const clore = (r) => { ouvert = false; liberer(); fond.remove(); if (avant && avant.isConnected) avant.focus(); fin(r); };
    const liberer = gererFenetre(fond, () => clore(null));
    const erreur = (e) => { corps.innerHTML = '<div class="sync-msg err">' + esc(msgErreur(e)) + '</div>'; };

    async function etapeListe() {
      const dernier = choix && choix.i; choix = null;
      titre.textContent = t('ihm_sauv_titre', { nom });
      non.textContent = t('ihm_cancel'); oui.hidden = true;
      if (!liste) {
        corps.innerHTML = '<p class="sub">' + esc(t('ihm_sauv_chargement')) + '</p>';
        try { liste = await lister(); } catch (e) { if (ouvert) erreur(e); return; }
        if (!ouvert) return;
      }
      corps.innerHTML = liste.length
        ? '<p class="sub">' + esc(t('ihm_sauv_intro')) + '</p><ul class="sauv-liste">' + liste.map((s, i) => ligne(s, i, editions)).join('') + '</ul>'
        : '<p class="sub">' + esc(t('ihm_sauv_vide')) + '</p>';
      const b = corps.querySelector('[data-i="' + dernier + '"]') || corps.querySelector('button:not(:disabled)') || non;
      b.focus();
    }
    async function etapeApercu(i) {
      const s = liste[i]; choix = { i, id: s.id };
      titre.textContent = t('ihm_sauv_apercu_titre', { date: dateLongue(s.date) });
      non.textContent = t('ihm_sauv_retour'); oui.hidden = true;
      corps.innerHTML = '<p class="sub">' + esc(t('ihm_sauv_chargement')) + '</p>';
      titre.focus();
      const encours = choix;
      try {
        const a = await apercevoir(s.id);
        if (!ouvert || choix !== encours) return; // revenu a la liste entre-temps
        choix.apercu = a;
        corps.innerHTML = apercu(a); oui.hidden = false; oui.focus();
      } catch (e) { if (ouvert && choix === encours) erreur(e); }
    }
    corps.addEventListener('click', (e) => { const b = e.target.closest('[data-i]'); if (b) etapeApercu(+b.dataset.i); });
    non.addEventListener('click', () => { if (choix) etapeListe(); else clore(null); });
    oui.addEventListener('click', () => clore(choix));
    fond.addEventListener('mousedown', (e) => { if (e.target === fond) clore(null); });
    etapeListe();
  });
}
