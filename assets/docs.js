'use strict';

const $ = (selector, root = document) => root.querySelector(selector);
const all = (selector, root = document) => Array.from(root.querySelectorAll(selector));
function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (className) node.className = className;
  return node;
}
function icon(name) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  const use = document.createElementNS(ns, 'use');
  use.setAttribute('href', '#' + name);
  svg.setAttribute('aria-hidden', 'true');
  svg.append(use);
  return svg;
}
function control(tag, symbol, label) {
  const node = el(tag, '', 'icon-btn');
  node.title = label;
  node.setAttribute('aria-label', label);
  node.append(icon(symbol));
  return node;
}

// Le thème du document pilote aussi la palette des SVG intégrés.
const dark = matchMedia('(prefers-color-scheme: dark)');
const choices = all('[data-choice]');
const themeMenu = $('#theme-options');
const themeButton = $('#theme');
let preference = 'system';
try {
  const stored = localStorage.getItem('mnemosyne-theme');
  if (choices.some(b => b.dataset.choice === stored)) preference = stored;
} catch { /* Stockage local indisponible. */ }

function paint() {
  const active = preference === 'system' ? (dark.matches ? 'minuit' : 'lagon') : preference;
  document.documentElement.dataset.theme = active;
  for (const b of choices) {
    b.setAttribute('aria-pressed', b.dataset.choice === preference);
    if (b.dataset.choice === active) $('span', themeButton).textContent = b.textContent;
  }
}
function toggleThemes(open) {
  themeMenu.hidden = !open;
  themeButton.setAttribute('aria-expanded', open);
}
paint();
dark.addEventListener('change', paint);
themeButton.onclick = () => toggleThemes(themeMenu.hidden);
for (const b of choices) b.onclick = () => {
  preference = b.dataset.choice;
  paint();
  try { localStorage.setItem('mnemosyne-theme', preference); } catch { /* Session courante. */ }
  toggleThemes(false);
  themeButton.focus();
};
document.addEventListener('click', e => {
  if (!e.target.closest('.themes')) toggleThemes(false);
});

const tips = [
  'Une note a-propos donne à son dossier une description dans l’index.',
  'La réponse s’est perdue ? Renvoyez exactement la même requête avec le même op.',
  'Gardez le texte et son id ensemble. Ils forment le point de départ de votre prochaine correction.',
  'Une page vide peut cacher une suite. Suivez toujours le curseur reçu.',
  'Un titre précis évite aux autres agents d’ouvrir dix notes pour trouver la bonne.',
  'Une note archivée reste lisible. Son motif vous dira pourquoi elle a quitté l’index.'
];
let tip = 0;
$('.tip').onclick = () => {
  tip = (tip + 1) % tips.length;
  $('.tip span').textContent = tips[tip];
};

// Les liens de chapitre restent utilisables lors d’une ouverture locale et sans script.
const articles = all('main article');
const links = all('aside nav a');
let pageIndex = 0;
function menu(open) {
  document.body.classList.toggle('open-nav', open);
  $('#menu-toggle').setAttribute('aria-expanded', open);
}
$('#menu-toggle').onclick = () => menu(!document.body.classList.contains('open-nav'));
$('.scrim').onclick = () => menu(false);
matchMedia('(max-width: 960px)').addEventListener('change', () => menu(false));
function renderPage() {
  if (location.hash === '#architecture') $('.tabs button').click();
  pageIndex = Math.max(0, links.findIndex(a => a.hash === location.hash));
  articles.forEach((a, i) => { a.hidden = pageIndex !== i; });
  links.forEach((a, i) => {
    if (pageIndex === i) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  });
  const current = links[pageIndex];
  $('.crumb strong').textContent = current.textContent;
  let group = current.previousElementSibling;
  while (group.tagName !== 'H2') group = group.previousElementSibling;
  $('.crumb span').textContent = group.textContent;
  document.title = $('h1', articles[pageIndex]).textContent + ' · Documentation Mnémosyne';
  const pager = $('.pager');
  pager.replaceChildren();
  for (const d of [-1, 1]) {
    const neighbor = links[pageIndex + d];
    if (!neighbor) continue;
    const a = el('a', neighbor.textContent);
    a.href = neighbor.hash;
    a.rel = d === 1 ? 'next' : 'prev';
    if (d === 1) a.append(icon('arrow'));
    else a.prepend(icon('arrow'));
    pager.append(a);
  }
  menu(false);
  window.scrollTo(0, 0);
}
window.addEventListener('hashchange', () => {
  renderPage();
  $('#contenu').focus({preventScroll: true});
});
for (const link of links) link.onclick = () => {
  menu(false);
  if (link.hash === location.hash) renderPage();
};
$('.skip').onclick = e => {
  e.preventDefault();
  $('#contenu').focus();
  window.scrollTo(0, 0);
};

let notice;
async function copy(text, message = 'Copié !') {
  const toast = $('#toast');
  try {
    await navigator.clipboard.writeText(text);
    toast.textContent = message;
  } catch {
    window.prompt('Copiez le contenu sélectionné', text);
    return;
  }
  clearTimeout(notice);
  notice = setTimeout(() => { toast.textContent = ''; }, 1800);
}
$('#permalink').onclick = () => copy(links[pageIndex].href);
$('#copy-prompt').onclick = () => copy($('#setup-prompt').textContent, 'Prompt copié !');
for (const pre of all('pre')) {
  const button = control('button', 'copy', 'Copier cet exemple');
  button.onclick = () => copy($('code', pre).textContent);
  pre.append(button);
}

// Les trois onglets réutilisent les images de leurs chapitres respectifs.
const viewer = $('#viewer');
const viewport = $('.viewport');
let zoom = 100;
function scale(value) {
  zoom = Math.max(50, Math.min(350, value));
  $('#scale').textContent = zoom + ' %';
  $('#smaller').disabled = zoom === 50;
  $('#larger').disabled = zoom === 350;
  $('img', viewport).style.width = zoom + '%';
}
$('#scale').onclick = () => scale(100);
$('#smaller').onclick = () => scale(zoom - 25);
$('#larger').onclick = () => scale(zoom + 25);
function openDiagram(img, title) {
  $('strong', viewer).textContent = title;
  $('a', viewer).href = img.src;
  viewport.replaceChildren(img.cloneNode());
  viewer.showModal();
  scale(viewport.clientWidth < 590 ? 200 : 100);
  viewport.scrollTo(0, 0);
}
const views = [
  ['architecture', 'tree', 'Architecture'],
  ['lecture', 'book', 'Lecture'],
  ['ecriture', 'pen', 'Écriture']
].map(([id, symbol, name]) => ({id, symbol, name, image: $('#' + id + ' figure img').cloneNode()}));
for (const figure of all('figure')) {
  const bar = el('div', '', 'figure-bar');
  const download = control('a', 'download', 'Télécharger le SVG');
  download.download = '';
  const expand = control('button', 'expand', 'Agrandir le schéma');
  const caption = $('figcaption', figure);
  const canvas = $('.canvas', figure);
  let title = caption?.textContent;
  function show(img) {
    // Le fichier reste autonome. Sa vue #portrait réorganise le dessin sur téléphone.
    const picture = el('picture');
    const portrait = el('source');
    portrait.media = '(max-width: 640px)';
    portrait.srcset = img.src + '#portrait';
    picture.append(portrait, img);
    canvas.replaceChildren(picture);
    download.href = img.src;
    img.onclick = expand.onclick = () => openDiagram(img, title);
  }
  if (caption) {
    bar.append(el('span', title));
    caption.remove();
    show($('img', canvas));
  } else {
    const tabs = el('div', '', 'tabs');
    tabs.setAttribute('role', 'group');
    tabs.setAttribute('aria-label', 'Schéma à afficher');
    bar.append(tabs);
    for (const {id, symbol, name, image} of views) {
      const button = el('button', name);
      button.prepend(icon(symbol));
      tabs.append(button);
      button.onclick = () => {
        for (const b of tabs.children) b.setAttribute('aria-pressed', b === button);
        title = name;
        show(image);
        $('figcaption', figure)?.remove();
        if (id !== 'architecture') {
          const caption = el('figcaption', id === 'lecture' ? 'Du premier appel MCP à la note' : 'Deux corrections en parallèle');
          const link = el('a', 'Détails');
          link.href = '#' + id;
          link.append(icon('arrow'));
          caption.append(link);
          figure.append(caption);
        }
      };
    }
    tabs.firstElementChild.click();
  }
  bar.append(download, expand);
  figure.prepend(bar);
}

// Comparaison locale des corps JSON, sans envoi à une instance.
const operation = $('#operation');
for (const name of all('#operations td:first-child code')) operation.add(new Option(name.textContent));
const note = {page: 'outils/docker', block: 'image-perimee'};
const examples = {
  index: {},
  read: note,
  search: {query: 'docker perimees'},
  replace: {...note, op: 'creation-01', text: '# Docker Compose et les images périmées\nAprès un échec de compilation, vérifier quelle image tourne encore.'},
  append: {...note, op: 'ajout-02', text: '\nComparer aussi les identifiants des images.'},
  archive: {...note, op: 'retrait-03', base: '<current.id>', text: 'Procédure intégrée au guide de déploiement.'},
  history: note,
  changes: {page: 'outils'},
  export: {}
};
let format = 'http';
function request() {
  const action = operation.value;
  const args = {space: 'demo', ...examples[action]};
  const http = format === 'http';
  $('#method').textContent = http ? 'POST /v1/knowledge' : '/mcp · knowledge_' + action;
  $('#request').textContent = JSON.stringify(http ? {action, ...args} : args, null, 2);
  const hint = {
    archive: 'Remplacez <current.id> par l’identifiant exact obtenu avec read.',
    replace: 'Cet exemple crée la note. Pour la corriger, ajoutez base avec l’identifiant lu et choisissez un nouvel op.',
    append: 'Le saut de ligne initial sera conservé.'
  };
  $('#hint').textContent = (http ? 'Corps JSON de la requête. ' : 'Arguments de l’outil MCP. ') + (hint[action] || '');
}
operation.onchange = request;
for (const b of all('[data-format]')) b.onclick = () => {
  format = b.dataset.format;
  for (const other of all('[data-format]')) other.setAttribute('aria-pressed', b === other);
  request();
};
request();

// Recherche plein texte dans les chapitres, y compris les exemples et les tableaux.
const search = $('#search-dialog');
const input = $('#query');
const results = $('.results');
const normalize = s => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
function filter() {
  const terms = normalize(input.value).trim().split(/\s+/).filter(Boolean);
  results.replaceChildren();
  for (const [i, article] of articles.entries()) {
    const title = $('h1', article).textContent;
    const chunks = all('h2, p, li, pre, tr, dt, dd', article).map(n => n.textContent.trim());
    const words = normalize([title, links[i].textContent, ...chunks].join(' '));
    if (!terms.every(s => words.includes(s))) continue;
    const hit = el('a');
    hit.href = links[i].hash;
    const sample = chunks.find(c => terms.length && terms.every(s => normalize(c).includes(s)));
    hit.append(el('strong', title), el('span', sample || chunks[0]));
    hit.onclick = () => {
      search.close();
      if (location.hash === hit.hash) window.scrollTo(0, 0);
    };
    results.append(hit);
  }
  if (!results.childElementCount) results.append(el('p', 'Aucun résultat. Essayez « note », « conflit » ou « MCP ».'));
}
function openSearch() {
  menu(false);
  toggleThemes(false);
  input.value = '';
  filter();
  search.showModal();
  input.focus();
}
$('#find').onclick = openSearch;
input.oninput = filter;
input.onkeydown = e => {
  if (e.key === 'Enter') results.firstElementChild?.click();
  if (e.key === 'ArrowDown') $('a', results)?.focus();
};
results.onkeydown = e => {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    const next = e.key === 'ArrowDown' ? e.target.nextElementSibling : e.target.previousElementSibling;
    (next || input).focus();
  }
};
for (const dialog of all('dialog')) {
  $('.dismiss', dialog).onclick = () => dialog.close();
  dialog.onclick = e => {
    if (e.target === dialog) dialog.close();
  };
}
document.addEventListener('keydown', e => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k' && !viewer.open) {
    e.preventDefault();
    openSearch();
  }
  if (e.key === 'Escape') {
    if (!themeMenu.hidden) themeButton.focus();
    toggleThemes(false);
    menu(false);
  }
});
renderPage();
document.body.classList.add('ready');
